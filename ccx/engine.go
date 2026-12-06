// SPDX-License-Identifier: GPL-2.0-only

// Package ccx is the host-facing core of the CalculiX FEA add-in: it turns a host
// body into a finite-element stress-analysis study (surface mesh → volume mesh →
// CalculiX input deck → solve → stress/displacement render) using only the
// Apache-2.0 oblikovati.org/api client. The cgo c-shared shell (../export.go) owns
// the C ABI; this package owns the FEA pipeline and stays cgo-free so it unit-tests
// on every platform.
package ccx

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
	"oblikovati.org/calculix/ccx/femmodel"
)

// HostCaller is the transport the engine talks to the host through — exactly the
// api/client Caller contract, supplied by the cgo shell at Activate (or a fake in
// tests). Keeping it an interface here keeps this package cgo-free and testable.
type HostCaller interface {
	Call(method string, req []byte) ([]byte, error)
}

// Engine runs CalculiX FEA studies and manages the Tier 4 FEA workbench against a live host.
type Engine struct {
	host HostCaller
	api  *client.Client

	mu              sync.Mutex           // guards analysis, UI state, closed, and running flag
	ctx             context.Context      // cancelled on Shutdown to terminate active solver/mesher runs (#59)
	cancel          context.CancelFunc   // cancels ctx
	wg              sync.WaitGroup       // tracks background goroutines so Shutdown drains them (#59)
	closed          bool                 // true once Shutdown has been called
	analysis        *femmodel.Analysis   // tree-owned source of truth (Solver/Mesh/Material/Result/Constraints)
	builderKind     ConstraintKind       // constraint type the Study Inspector builder adds next
	scopedFaces     []string             // raw face keys scoped via PanelReferenceList
	treeState       studyTreeState       // live solve/mesh/dirty badges for BrowserPane and readouts
	monitorLogs     []wire.LogLineSpec   // buffered Solver Monitor console lines
	monitorProgress float64              // Solver Monitor progress fraction in [0, 1]
	monitorStatus   string               // Solver Monitor progress caption
	running         bool                 // coalesces overlapping study command triggers
	cachedMesh      *TetMesh             // last solved mesh for cached re-rendering (#66)
	cachedRes       *ResultField         // last solved static/coupled result (#66)
	cachedModes     []map[int][3]float64 // last solved eigenmodes (#66)
	cachedYieldMPa  float64              // yield stress for cached safety-factor field (#67)
}

// NewEngine binds the engine to the host transport with the default study parameters.
//
//	eng := NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		host:          host,
		api:           client.New(host),
		ctx:           ctx,
		cancel:        cancel,
		analysis:      femmodel.NewDefaultAnalysis(),
		treeState:     defaultTreeState(),
		monitorStatus: "Ready",
	}
}

// StartSetup launches Setup on a tracked background goroutine so Shutdown waits for it (#59).
func (e *Engine) StartSetup() {
	e.goRun(func() { _ = e.Setup() })
}

// Shutdown cancels in-flight solver/mesher subprocesses, removes host graphics overlays and
// legend while the host RPC channel is still open, and waits for tracked goroutines to finish (#59).
func (e *Engine) Shutdown() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	cancel := e.cancel
	hasHost := e.host != nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	e.wg.Wait()
	if hasHost {
		e.clearOverlays()
	}
}

func (e *Engine) clearOverlays() {
	for _, id := range []string{resultClientID, supportsClientID, loadsClientID, potentialClientID, meshPreviewClientID} {
		_ = e.api.Graphics().Delete(id)
	}
	_, _ = e.api.Graphics().DeleteLegend(ResultLegendID)
}

func (e *Engine) cacheResult(mesh *TetMesh, res *ResultField, yieldMPa float64) {
	e.mu.Lock()
	e.cachedMesh = mesh
	e.cachedRes = res
	e.cachedModes = nil
	e.cachedYieldMPa = yieldMPa
	e.mu.Unlock()
}

func (e *Engine) cacheModes(mesh *TetMesh, modes []map[int][3]float64) {
	e.mu.Lock()
	e.cachedMesh = mesh
	e.cachedModes = modes
	e.cachedRes = nil
	e.mu.Unlock()
}

func (e *Engine) context() context.Context {
	e.mu.Lock()
	ctx := e.ctx
	e.mu.Unlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// goRun spawns fn on a WaitGroup-tracked goroutine unless the engine has already shut down.
func (e *Engine) goRun(fn func()) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.wg.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.wg.Done()
		fn()
	}()
}

// studyStateEnvelope persists both the femmodel.Analysis aggregate and engine-level UI
// scoping so studies survive document save/reopen (#68).
type studyStateEnvelope struct {
	Analysis    json.RawMessage `json:"analysis"`
	ScopedFaces []string        `json:"scopedFaces,omitempty"`
	BuilderKind ConstraintKind  `json:"builderKind,omitempty"`
}

// SaveStudyJSON serializes the active FEA study state to JSON (#68).
func (e *Engine) SaveStudyJSON() ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	raw, err := e.analysis.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return json.Marshal(studyStateEnvelope{
		Analysis:    raw,
		ScopedFaces: append([]string(nil), e.scopedFaces...),
		BuilderKind: e.builderKind,
	})
}

// LoadStudyJSON restores a previously serialized FEA study state into the engine (#68).
func (e *Engine) LoadStudyJSON(data []byte) error {
	var env studyStateEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("load study: %w", err)
	}
	a, err := femmodel.UnmarshalAnalysis(env.Analysis)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.analysis = a
	e.scopedFaces = append([]string(nil), env.ScopedFaces...)
	e.builderKind = env.BuilderKind
	e.cachedMesh, e.cachedRes, e.cachedModes = nil, nil, nil
	e.markStudyDirtyLocked()
	e.mu.Unlock()
	return nil
}

// study snapshots the study model under lock and projects it to the flat StudySettings the
// pipeline consumes — the ONE seam the mesh/deck/solve/render path reads.
func (e *Engine) study() (StudySettings, []ConstraintSpec) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return projectAnalysis(e.analysis)
}

// Notify receives host event bytes and dispatches command, inspector, reference-list, and
// browser-tree events. Host RPC calls always run off the session goroutine to prevent deadlocks.
//
//	eng.Notify(eventJSON)
func (e *Engine) Notify(ev []byte) {
	var hdr struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(ev, &hdr) != nil {
		return
	}
	switch hdr.Type {
	case wire.EventCommandStarted:
		e.onCommandStarted(ev)
	case wire.EventPanelValueChanged:
		e.onPanelValueChanged(ev)
	case wire.EventPanelReferencesChanged:
		e.onPanelReferencesChanged(ev)
	case wire.EventBrowserNode:
		e.onBrowserNode(ev)
	}
}

// onCommandStarted dispatches our registered FEA ribbon commands off the session goroutine.
func (e *Engine) onCommandStarted(ev []byte) {
	var c struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(ev, &c) != nil {
		return
	}
	if e.dispatchStudyOrConstraintCmd(c.Command) {
		return
	}
	e.dispatchWindowOrExitCmd(c.Command)
}

func (e *Engine) dispatchStudyOrConstraintCmd(cmd string) bool {
	switch cmd {
	case RunStudyCommandID:
		e.launchStudy()
	case PreviewMeshCommandID:
		e.goRun(e.previewMeshAndReport)
	case AddConstraintCommandID:
		e.goRun(e.addConstraintFromSelection)
	case ClearConstraintsCommandID:
		e.goRun(e.clearConstraints)
	default:
		return false
	}
	return true
}

func (e *Engine) dispatchWindowOrExitCmd(cmd string) {
	switch cmd {
	case ShowPanelCommandID:
		e.goRun(func() { _, _ = e.ShowPanel() })
	case ShowTreeCommandID:
		e.goRun(func() { _, _ = e.ShowAnalysisTree() })
	case ShowMonitorCommandID:
		e.goRun(func() { _, _ = e.ShowSolverMonitor() })
	case FinishFEACommandID:
		e.goRun(func() { _, _ = e.ExitEnvironment() })
	}
}

// onPanelValueChanged mutates engine state synchronously and, when bound to a host, patches
// conditional inspector visibility and browser badges off the session goroutine.
func (e *Engine) onPanelValueChanged(ev []byte) {
	var p struct {
		WindowId  string `json:"windowId"`
		ControlId string `json:"controlId"`
		Value     string `json:"value"`
	}
	if json.Unmarshal(ev, &p) != nil || p.WindowId != PanelID {
		return
	}
	e.applyPanelEdit(p.ControlId, p.Value)
	if e.host != nil {
		e.goRun(e.syncAfterPanelEdit)
	}
}

func (e *Engine) syncAfterPanelEdit() {
	_, _ = e.PatchInspectorVisibility()
	_, _ = e.ShowAnalysisTree()
}

// onPanelReferencesChanged updates the face scoping list from the Study Inspector's PanelReferenceList.
func (e *Engine) onPanelReferencesChanged(ev []byte) {
	var p wire.PanelReferencesChangedEvent
	if json.Unmarshal(ev, &p) != nil || p.WindowId != PanelID || p.ControlId != ScopedFacesControlID {
		return
	}
	e.mu.Lock()
	e.scopedFaces = decodeSelectedFaces(p.Refs)
	e.markStudyDirtyLocked()
	e.mu.Unlock()
	if e.host != nil {
		e.goRun(func() { _, _ = e.ShowAnalysisTree() })
	}
}

// launchStudy starts one study goroutine, coalescing overlapping triggers.
func (e *Engine) launchStudy() {
	e.mu.Lock()
	if e.running || e.closed {
		e.mu.Unlock()
		return
	}
	e.running = true
	e.wg.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.wg.Done()
		e.runAndReport()
	}()
}

// runAndReport runs one study, updates the Solver Monitor and Analysis tree, and reports status.
func (e *Engine) runAndReport() {
	defer e.finishStudyRun()
	res, err := e.RunStudyOnHost()
	if err != nil {
		e.reportStatus("CalculiX study failed: " + err.Error())
		return
	}
	e.reportStatus(res.Summary())
}

func (e *Engine) finishStudyRun() {
	e.mu.Lock()
	e.running = false
	e.mu.Unlock()
	if r := recover(); r != nil {
		e.reportStatus(fmt.Sprintf("CalculiX study crashed: %v", r))
	}
}

// onBrowserNode dispatches a gesture on our Analysis pane (ignoring events for other panes).
func (e *Engine) onBrowserNode(ev []byte) {
	var b struct {
		Pane     string `json:"pane"`
		Node     string `json:"node"`
		Gesture  string `json:"gesture"`
		MenuItem string `json:"menuItem"`
	}
	if json.Unmarshal(ev, &b) == nil && b.Pane == AnalysisBrowserPaneID {
		e.handleAnalysisNode(b.Node, b.Gesture, b.MenuItem)
	}
}

// reportStatus surfaces a study's outcome on the host status bar.
func (e *Engine) reportStatus(msg string) { _, _ = e.api.Status().SetText(msg) }

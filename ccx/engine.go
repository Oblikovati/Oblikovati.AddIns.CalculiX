// SPDX-License-Identifier: GPL-2.0-only

// Package ccx is the host-facing core of the CalculiX FEA add-in: it turns a host
// body into a finite-element stress-analysis study (surface mesh → volume mesh →
// CalculiX input deck → solve → stress/displacement render) using only the
// Apache-2.0 oblikovati.org/api client. The cgo c-shared shell (../export.go) owns
// the C ABI; this package owns the FEA pipeline and stays cgo-free so it unit-tests
// on every platform.
package ccx

import (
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

	mu              sync.Mutex         // guards analysis, UI state, and running flag
	analysis        *femmodel.Analysis // tree-owned source of truth (Solver/Mesh/Material/Result/Constraints)
	builderKind     ConstraintKind     // constraint type the Study Inspector builder adds next
	scopedFaces     []string           // raw face keys scoped via PanelReferenceList
	treeState       studyTreeState     // live solve/mesh/dirty badges for BrowserPane and readouts
	monitorLogs     []wire.LogLineSpec // buffered Solver Monitor console lines
	monitorProgress float64            // Solver Monitor progress fraction in [0, 1]
	monitorStatus   string             // Solver Monitor progress caption
	running         bool               // coalesces overlapping study command triggers
}

// NewEngine binds the engine to the host transport with the default study parameters.
//
//	eng := NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	return &Engine{
		host:          host,
		api:           client.New(host),
		analysis:      femmodel.NewDefaultAnalysis(),
		treeState:     defaultTreeState(),
		monitorStatus: "Ready",
	}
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
		go e.previewMeshAndReport()
	case AddConstraintCommandID:
		go e.addConstraintFromSelection()
	case ClearConstraintsCommandID:
		go e.clearConstraints()
	default:
		return false
	}
	return true
}

func (e *Engine) dispatchWindowOrExitCmd(cmd string) {
	switch cmd {
	case ShowPanelCommandID:
		go func() { _, _ = e.ShowPanel() }()
	case ShowTreeCommandID:
		go func() { _, _ = e.ShowAnalysisTree() }()
	case ShowMonitorCommandID:
		go func() { _, _ = e.ShowSolverMonitor() }()
	case FinishFEACommandID:
		go func() { _, _ = e.ExitEnvironment() }()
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
		go e.syncAfterPanelEdit()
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
		go func() { _, _ = e.ShowAnalysisTree() }()
	}
}

// launchStudy starts one study goroutine, coalescing overlapping triggers.
func (e *Engine) launchStudy() {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return
	}
	e.running = true
	e.mu.Unlock()
	go e.runAndReport()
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

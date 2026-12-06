// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// workbenchFakeHost is a named fake HostCaller that records outbound UI, dockable-window,
// browser, and graphics wire payloads and serves canned facet/body responses for mesh preview.
type workbenchFakeHost struct {
	mu          sync.Mutex
	methods     []string
	envSpecs    []wire.EnvironmentSpec
	windows     map[string]wire.DockableWindowSpec
	patches     []wire.PatchDockableWindowControlsArgs
	logs        []wire.AppendDockableWindowLogArgs
	panes       map[string]wire.BrowserPaneSpec
	graphics    []wire.SetClientGraphicsArgs
	legends     []wire.ViewportLegendSpec
	bodies      []wire.BodyInfo
	facets      wire.FacetSetResult
	selectedRef []string
}

func newWorkbenchFakeHost() *workbenchFakeHost {
	return &workbenchFakeHost{
		windows: make(map[string]wire.DockableWindowSpec),
		panes:   make(map[string]wire.BrowserPaneSpec),
		bodies:  []wire.BodyInfo{{Index: 0, Name: "PartBody", Solid: true, Key: "b0"}},
		facets: wire.FacetSetResult{
			VertexCoordinates: []float64{0, 0, 0, 10, 0, 0, 0, 10, 0, 0, 0, 10},
			VertexIndices:     []int{0, 1, 2, 0, 1, 3},
		},
	}
}

func (f *workbenchFakeHost) Call(method string, req []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.methods = append(f.methods, method)
	switch method {
	case wire.MethodUIRegisterParallelEnvironment:
		var a wire.RegisterParallelEnvironmentArgs
		_ = json.Unmarshal(req, &a)
		f.envSpecs = append(f.envSpecs, a.Environment)
	case wire.MethodDockableWindowsSet:
		var a wire.SetDockableWindowArgs
		_ = json.Unmarshal(req, &a)
		f.windows[a.Window.ID] = a.Window
	case wire.MethodDockableWindowsPatchControls:
		var a wire.PatchDockableWindowControlsArgs
		_ = json.Unmarshal(req, &a)
		f.patches = append(f.patches, a)
	case wire.MethodDockableWindowsAppendLog:
		var a wire.AppendDockableWindowLogArgs
		_ = json.Unmarshal(req, &a)
		f.logs = append(f.logs, a)
	case wire.MethodBrowserSetPane:
		var a wire.SetBrowserPaneArgs
		_ = json.Unmarshal(req, &a)
		f.panes[a.Pane.ID] = a.Pane
	case wire.MethodClientGraphicsSet:
		var a wire.SetClientGraphicsArgs
		_ = json.Unmarshal(req, &a)
		f.graphics = append(f.graphics, a)
	case wire.MethodClientGraphicsSetLegend:
		var a wire.SetViewportLegendArgs
		_ = json.Unmarshal(req, &a)
		f.legends = append(f.legends, a.Legend)
	case wire.MethodBodyList:
		return json.Marshal(wire.BodyListResult{Bodies: f.bodies})
	case wire.MethodBodyCalculateFacets:
		return json.Marshal(f.facets)
	case wire.MethodModelSelection:
		return json.Marshal(wire.SelectionResult{Count: len(f.selectedRef), Refs: f.selectedRef})
	}
	return []byte(`{"ok":true}`), nil
}

func (f *workbenchFakeHost) sawMethod(want string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.methods {
		if m == want {
			return true
		}
	}
	return false
}

func (f *workbenchFakeHost) patchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.patches)
}

func (f *workbenchFakeHost) paneRootStatus(paneID string) types.BrowserNodeStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	pane, ok := f.panes[paneID]
	if !ok || len(pane.Nodes) == 0 {
		return ""
	}
	return pane.Nodes[0].Status
}

func TestManifestDeclaresWorkbenchUITierAndAPICompat(t *testing.T) {
	raw, err := os.ReadFile("../manifest.json")
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var m wire.AddInManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	if m.ID != "com.oblikovati.calculix" {
		t.Fatalf("manifest ID = %q, must stay com.oblikovati.calculix", m.ID)
	}
	if m.UITier != types.UITierWorkbench || m.APICompat != "0.168" || m.IconSVG != "icon.svg" {
		t.Fatalf("unexpected manifest UI metadata: %+v", m)
	}
}

func TestSetupRegistersParallelEnvironmentWindowsAndBrowser(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	if err := eng.Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(fake.envSpecs) != 1 || fake.envSpecs[0].ID != ParallelEnvironmentID {
		t.Fatalf("expected Parallel Environment registration, got %+v", fake.envSpecs)
	}
	inspector, ok := fake.windows[PanelID]
	if !ok || inspector.Placement == nil || inspector.Placement.PreferredWidth != 300 ||
		inspector.Placement.Startup != types.StartupWithEnvironment || inspector.Visible {
		t.Fatalf("unexpected cold-startup Study Inspector spec: %+v", inspector)
	}
	monitor, ok := fake.windows[MonitorWindowID]
	if !ok || monitor.Dock != types.DockBottom || monitor.Placement == nil ||
		monitor.Placement.Startup != types.StartupWithEnvironment || monitor.Visible {
		t.Fatalf("unexpected cold-startup Solver Monitor spec: %+v", monitor)
	}
	if _, ok := fake.panes[AnalysisBrowserPaneID]; !ok {
		t.Fatal("Setup did not register Analysis browser pane")
	}
}

func TestStudyInspectorAccordionsReferenceListUnitsAndFooter(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	if _, err := eng.ShowPanel(); err != nil {
		t.Fatalf("ShowPanel: %v", err)
	}
	win := fake.windows[PanelID]
	if !win.Visible || win.Footer == nil || win.Footer.PrimaryCommandID != RunStudyCommandID ||
		win.Footer.SecondaryCommandID != ClearConstraintsCommandID || win.Footer.ApplyNewCommandID != AddConstraintCommandID {
		t.Fatalf("Study Inspector footer/visibility wrong: %+v", win)
	}
	wantTitles := []string{"Regime & Material", "Boundary Condition", "Mesh & Results"}
	if len(win.Controls) != 3 {
		t.Fatalf("accordion count = %d, want 3", len(win.Controls))
	}
	for i, want := range wantTitles {
		if win.Controls[i].Kind != types.PanelAccordion || win.Controls[i].Title != want {
			t.Errorf("section[%d] = %v/%q, want accordion/%q", i, win.Controls[i].Kind, win.Controls[i].Title, want)
		}
	}
	byID := flattenControlsByID(win.Controls)
	refList, ok := byID[ScopedFacesControlID]
	if !ok || refList.Kind != types.PanelReferenceList || len(refList.Accepts) != 1 || refList.Accepts[0] != "face" {
		t.Fatalf("scoped_faces referenceList wrong: %+v", refList)
	}
	wantUnits := map[string]string{
		"young":            "GPa",
		"yield":            "MPa",
		"load":             "N",
		"delta_t":          "K",
		"first_mode_hz":    "Hz",
		"mesh_size":        "mm",
		"peak_readout":     "MPa",
		"displacement":     "mm",
		"cold_temp":        "K",
		"spring_stiffness": "N/mm",
	}
	for id, wantUnit := range wantUnits {
		if got := byID[id].Unit; got != wantUnit {
			t.Errorf("control %q Unit = %q, want %q", id, got, wantUnit)
		}
	}
}

func TestConditionalPatchControlsHidesIrrelevantInputs(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	initial := flattenControlsByID(panelControls(defaultSettings()))
	if !isVisible(initial["load"]) {
		t.Fatal("default Force study should show 'load' (N)")
	}
	for _, hiddenID := range []string{"delta_t", "cold_temp", "eigenmodes", "first_mode_hz", "pressure", "spring_stiffness", "voltage"} {
		if isVisible(initial[hiddenID]) {
			t.Errorf("default Force study must hide %q", hiddenID)
		}
	}

	// Selecting Fixed constraint hides Force, Temperature, and Frequency inputs via PatchControls.
	evFixed, _ := json.Marshal(map[string]string{
		"type": wire.EventPanelValueChanged, "windowId": PanelID, "controlId": "constraint_type", "value": string(KindFixed),
	})
	eng.Notify(evFixed)
	waitFor(t, func() bool { return fake.patchCount() >= 1 && fake.sawMethod(wire.MethodBrowserSetPane) })
	patchedFixed := latestPatchMap(fake)
	for _, hiddenID := range []string{"load", "delta_t", "cold_temp", "eigenmodes", "first_mode_hz"} {
		if isVisible(patchedFixed[hiddenID]) {
			t.Errorf("Fixed constraint must hide %q", hiddenID)
		}
	}

	// Switching regime to frequency reveals eigenmodes + first_mode_hz (Hz) and keeps thermal hidden.
	eng.applyPanelEdit("analysis", string(AnalysisFrequency))
	if _, err := eng.PatchInspectorVisibility(); err != nil {
		t.Fatalf("PatchInspectorVisibility: %v", err)
	}
	patchedFreq := latestPatchMap(fake)
	if !isVisible(patchedFreq["eigenmodes"]) || !isVisible(patchedFreq["first_mode_hz"]) || isVisible(patchedFreq["cold_temp"]) {
		t.Fatalf("frequency visibility wrong: eigenmodes=%v hz=%v cold=%v",
			isVisible(patchedFreq["eigenmodes"]), isVisible(patchedFreq["first_mode_hz"]), isVisible(patchedFreq["cold_temp"]))
	}

	// Switching regime to heat transfer reveals thermal controls and hides frequency/force.
	eng.applyPanelEdit("analysis", string(AnalysisHeatTransfer))
	_, _ = eng.PatchInspectorVisibility()
	patchedHeat := latestPatchMap(fake)
	if !isVisible(patchedHeat["cold_temp"]) || !isVisible(patchedHeat["heat_flux"]) || isVisible(patchedHeat["load"]) {
		t.Fatalf("heat transfer visibility wrong")
	}
}

func TestScopedFacesReferenceListDrivesConstraintBuilder(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	refEvent, _ := json.Marshal(wire.PanelReferencesChangedEvent{
		Type:      wire.EventPanelReferencesChanged,
		WindowId:  PanelID,
		ControlId: ScopedFacesControlID,
		Refs:      []string{encodeFaceRef("face_fixed_1"), encodeFaceRef("face_fixed_2")},
	})
	eng.Notify(refEvent)
	waitFor(t, func() bool { return fake.sawMethod(wire.MethodBrowserSetPane) })

	eng.addConstraintFromSelection()
	cons := eng.analysis.Constraints()
	if len(cons) != 1 || len(cons[0].Faces) != 2 {
		t.Fatalf("expected constraint built from scoped_faces referenceList, got %+v", cons)
	}
	_, _ = eng.ShowPanel()
	refCtrl := flattenControlsByID(fake.windows[PanelID].Controls)[ScopedFacesControlID]
	if len(refCtrl.Rows) != 2 {
		t.Fatalf("expected 2 reference rows on Study Inspector, got %+v", refCtrl.Rows)
	}
}

func TestSolverMonitorStreamsProgressAndClassifiedLogs(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	if _, err := eng.ShowSolverMonitor(); err != nil {
		t.Fatalf("ShowSolverMonitor: %v", err)
	}
	mon := fake.windows[MonitorWindowID]
	if !mon.Visible || len(mon.Controls) != 2 ||
		mon.Controls[0].Kind != types.PanelProgressBar || mon.Controls[1].Kind != types.PanelLogView {
		t.Fatalf("unexpected Solver Monitor controls: %+v", mon)
	}
	eng.updateMonitorProgress(0.6, "Iteration 3")
	eng.streamCcxOutput(" Using up to 4 cpu(s)\n *WARNING in calinput: small pivot\n *ERROR in gen3dnor: zero jacobian\n")

	if len(fake.logs) != 1 || len(fake.logs[0].Lines) != 3 {
		t.Fatalf("expected 3 streamed log lines, got %+v", fake.logs)
	}
	lines := fake.logs[0].Lines
	if lines[0].Severity != types.SeverityInfo || lines[1].Severity != types.SeverityWarning || lines[2].Severity != types.SeverityError {
		t.Fatalf("log line severities wrong: %+v", lines)
	}
}

func TestRenderResultModeAndScalarFieldUseViridisAnd2DLegend(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)
	mesh := &TetMesh{
		Nodes: []Node{
			{ID: 1, X: 0, Y: 0, Z: 0},
			{ID: 2, X: 10, Y: 0, Z: 0},
			{ID: 3, X: 0, Y: 10, Z: 0},
		},
		Surface: []BoundaryFacet{{Nodes: []int{1, 2, 3}, Corners: [3]int{1, 2, 3}, Face: 1}},
	}
	res := &ResultField{
		Stress: map[int][6]float64{
			1: {100, 0, 0, 0, 0, 0},
			2: {200, 0, 0, 0, 0, 0},
			3: {50, 0, 0, 0, 0, 0},
		},
		Disp: map[int][3]float64{1: {0, 0, 0}, 2: {0.1, 0, 0}, 3: {0, 0.2, 0}},
	}
	pk, label, unit, err := eng.renderResult(mesh, res, ResultVonMises, 0, 0)
	if err != nil || pk != 200 || label != "von Mises stress" || unit != "MPa" {
		t.Fatalf("renderResult = (%v, %q, %q, %v)", pk, label, unit, err)
	}
	if len(fake.graphics) != 1 || fake.graphics[0].Nodes[0].Primitives[0].MapperName != types.ColormapViridis {
		t.Fatalf("expected AddNamedFloodPlot with ColormapViridis, got %+v", fake.graphics)
	}
	if len(fake.legends) != 1 {
		t.Fatalf("expected 1 SetLegend call, got %d", len(fake.legends))
	}
	leg := fake.legends[0]
	if leg.Title != "Von Mises Stress" || leg.Unit != "MPa" || leg.MapperName != types.ColormapViridis ||
		leg.Placement != types.LegendLowerRight || !leg.ShowPeak || leg.PeakValue == nil || *leg.PeakValue != 200 {
		t.Fatalf("unexpected 2D ViewportLegendSpec: %+v", leg)
	}

	// Verify scalar field and mode-shape rendering also emit 2D ViewportLegend specs.
	if err := eng.renderScalarField(mesh, map[int]float64{1: 300, 2: 350, 3: 325}, "Temperature", "K"); err != nil {
		t.Fatalf("renderScalarField: %v", err)
	}
	frd := filepath.Join(t.TempDir(), "mode.frd")
	frdContent := "    1PSTEP                         1           1           1\n" +
		" -4  DISP        4    1\n" +
		" -1         1 0.00000E+00 0.00000E+00 1.00000E+00\n" +
		" -1         2 0.00000E+00 2.00000E+00 0.00000E+00\n" +
		" -1         3 0.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -3\n"
	if err := os.WriteFile(frd, []byte(frdContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := eng.renderModeShape(frd, mesh, 0); err != nil {
		t.Fatalf("renderModeShape: %v", err)
	}
	if len(fake.legends) != 3 {
		t.Fatalf("expected 3 SetLegend calls across stress/scalar/modal, got %d", len(fake.legends))
	}
}

func TestPreviewMeshMonitorAndFinishFEACommands(t *testing.T) {
	fake := newWorkbenchFakeHost()
	eng := NewEngine(fake)

	eng.Notify(commandStartedEvent(PreviewMeshCommandID))
	waitFor(t, func() bool {
		return fake.sawMethod(wire.MethodClientGraphicsSet) && fake.sawMethod(wire.MethodStatusSetText)
	})
	fake.mu.Lock()
	firstGfx := fake.graphics[0]
	fake.mu.Unlock()
	if firstGfx.ClientId != meshPreviewClientID || firstGfx.Nodes[0].Primitives[0].Kind != string(types.GraphicsLines) {
		t.Fatalf("expected wireframe line mesh preview, got %+v", firstGfx)
	}

	eng.Notify(commandStartedEvent(ShowMonitorCommandID))
	waitFor(t, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.windows[MonitorWindowID].Visible
	})

	eng.Notify(commandStartedEvent(FinishFEACommandID))
	waitFor(t, func() bool { return fake.sawMethod(wire.MethodUIExitParallelEnvironment) })
}

func flattenControlsByID(controls []wire.PanelControlSpec) map[string]wire.PanelControlSpec {
	out := make(map[string]wire.PanelControlSpec)
	var walk func([]wire.PanelControlSpec)
	walk = func(list []wire.PanelControlSpec) {
		for _, c := range list {
			if c.ID != "" {
				out[c.ID] = c
			}
			walk(c.Children)
		}
	}
	walk(controls)
	return out
}

func latestPatchMap(fake *workbenchFakeHost) map[string]wire.PanelControlSpec {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	last := fake.patches[len(fake.patches)-1]
	return flattenControlsByID(last.Controls)
}

func isVisible(c wire.PanelControlSpec) bool {
	return c.Visible == nil || *c.Visible
}

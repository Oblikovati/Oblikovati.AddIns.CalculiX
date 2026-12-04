// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// PanelID is the stable dockable-window ID of the right-hand CalculiX Study Inspector.
const PanelID = "com.oblikovati.calculix.panel"

// ScopedFacesControlID identifies the PanelReferenceList used to scope B-rep faces in the inspector.
const ScopedFacesControlID = "scoped_faces"

// inspectorState bundles StudySettings with live face-scoping and result readouts for the UI.
type inspectorState struct {
	Settings    StudySettings
	ScopedFaces []string
	PeakMPa     float64
	FirstModeHz float64
	Solved      bool
}

// ShowPanel opens and updates the right-hand CalculiX Study Inspector dockable window.
//
//	_, err := eng.ShowPanel()
func (e *Engine) ShowPanel() (wire.OKResult, error) {
	return e.setStudyInspector(true)
}

// setStudyInspector registers or updates the Study Inspector window with StartupWithEnvironment.
func (e *Engine) setStudyInspector(visible bool) (wire.OKResult, error) {
	st := e.snapshotInspectorState()
	return e.api.DockableWindows().Set(studyInspectorSpec(st, visible))
}

func (e *Engine) snapshotInspectorState() inspectorState {
	s, _ := e.study()
	e.mu.Lock()
	defer e.mu.Unlock()
	s.BuilderKind = e.builderKind
	return inspectorState{
		Settings:    s,
		ScopedFaces: append([]string(nil), e.scopedFaces...),
		PeakMPa:     e.treeState.peakMPa,
		FirstModeHz: e.treeState.firstModeHz,
		Solved:      e.treeState.solved,
	}
}

// studyInspectorSpec builds the Right Dock Study Inspector spec (PreferredWidth: 300, StartupWithEnvironment).
func studyInspectorSpec(st inspectorState, visible bool) wire.DockableWindowSpec {
	return wire.DockableWindowSpec{
		ID:          PanelID,
		Title:       "Study Inspector",
		IconSVG:     iconSVG("cmd-ccx-panel-16"),
		Dock:        types.DockRight,
		Visible:     visible,
		Placement:   studyInspectorPlacement(),
		Breadcrumbs: studyInspectorBreadcrumbs(st.Settings),
		Controls:    inspectorControls(st),
		Footer:      studyInspectorFooter(),
	}
}

func studyInspectorPlacement() *wire.DockPlacementSpec {
	return &wire.DockPlacementSpec{
		Slot:           types.DockRight,
		PreferredWidth: 300,
		MinWidth:       260,
		MaxWidth:       420,
		Startup:        types.StartupWithEnvironment,
		EnvironmentID:  ParallelEnvironmentID,
	}
}

func studyInspectorBreadcrumbs(s StudySettings) []wire.BreadcrumbItem {
	regime := string(s.Analysis)
	if regime == "" {
		regime = string(AnalysisStatic)
	}
	return []wire.BreadcrumbItem{
		{ID: "analysis", Label: "Analysis"},
		{ID: "regime", Label: regime},
	}
}

func studyInspectorFooter() *wire.PanelFooterSpec {
	return &wire.PanelFooterSpec{
		PrimaryLabel:       "Run Study",
		PrimaryCommandID:   RunStudyCommandID,
		SecondaryLabel:     "Clear BCs",
		SecondaryCommandID: ClearConstraintsCommandID,
		ApplyNewCommandID:  AddConstraintCommandID,
		HelpContextID:      "calculix.study.inspector",
	}
}

// panelControls builds the Study Inspector's accordion control tree from StudySettings.
func panelControls(s StudySettings) []wire.PanelControlSpec {
	return inspectorControls(inspectorState{Settings: s})
}

// PatchInspectorVisibility dynamically updates conditional control visibility and readouts in
// the Study Inspector via DockableWindows.PatchControls without resending the whole window.
//
//	_, err := eng.PatchInspectorVisibility()
func (e *Engine) PatchInspectorVisibility() (wire.OKResult, error) {
	st := e.snapshotInspectorState()
	return e.api.DockableWindows().PatchControls(PanelID, visibilityPatchControls(st))
}

func formatReadoutVal(solved bool, val float64) string {
	if !solved || val <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.4g", val)
}

// formatNum renders a parameter value compactly (no trailing zeros) for the panel.
func formatNum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// panelNum reads the leading number from a form value (e.g. "5 mm" → 5), keeping the fallback on error.
func panelNum(value string, fallback float64) float64 {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return fallback
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return fallback
	}
	return v
}

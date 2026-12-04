// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/calculix/ccx/femmodel"
)

// AnalysisBrowserPaneID is the add-in's left browser pane holding the FEM Analysis tree.
const AnalysisBrowserPaneID = "com.oblikovati.calculix.tree"

// studyTreeState tracks live solve, dirty, mesh, and readout state for BrowserPane badges.
type studyTreeState struct {
	solved        bool
	dirty         bool
	meshElements  int
	peakBadge     string
	peakMPa       float64
	firstModeHz   float64
	lastErr       string
	resultVisible bool
}

func defaultTreeState() studyTreeState {
	return studyTreeState{resultVisible: true}
}

func (e *Engine) markStudyDirtyLocked() {
	if e.treeState.solved || e.treeState.meshElements > 0 {
		e.treeState.dirty = true
	}
	e.treeState.lastErr = ""
}

func (e *Engine) recordMeshPreview(facets int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.treeState.meshElements = facets
	e.treeState.dirty = false
}

func (e *Engine) recordStudySuccess(res *StudyResult) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.treeState.solved = true
	e.treeState.dirty = false
	e.treeState.lastErr = ""
	e.treeState.meshElements = res.ElementCount
	e.treeState.peakBadge = studyResultBadge(res)
	if res.FieldUnit == "MPa" {
		e.treeState.peakMPa = res.FieldPeak
	}
	if len(res.Modes) > 0 && res.ModeUnit == "Hz" {
		e.treeState.firstModeHz = res.Modes[0]
	}
}

func (e *Engine) recordStudyFailure(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil {
		e.treeState.lastErr = err.Error()
	}
}

func studyResultBadge(res *StudyResult) string {
	switch {
	case res.Scalar != nil:
		return fmt.Sprintf("%.3g %s", res.Scalar.Max, res.Scalar.Unit)
	case len(res.Modes) > 0:
		return fmt.Sprintf("%.3g %s", res.Modes[0], res.ModeUnit)
	default:
		return fmt.Sprintf("%.3g %s", res.FieldPeak, res.FieldUnit)
	}
}

// ShowAnalysisTree declares or refreshes the Analysis browser pane from the current aggregate.
//
//	_, err := eng.ShowAnalysisTree()
func (e *Engine) ShowAnalysisTree() (wire.OKResult, error) {
	e.mu.Lock()
	nodes := analysisNodesWithState(e.analysis, e.treeState)
	e.mu.Unlock()
	return e.api.Browser().SetPane(wire.BrowserPaneSpec{
		ID: AnalysisBrowserPaneID, Title: "Analysis", Nodes: nodes,
	})
}

// analysisNodes projects the aggregate into the default BrowserNodeSpec tree.
//
//	nodes := analysisNodes(femmodel.NewDefaultAnalysis())
func analysisNodes(a *femmodel.Analysis) []wire.BrowserNodeSpec {
	return analysisNodesWithState(a, defaultTreeState())
}

// analysisNodesWithState enriches every study, solver, mesh, material, BC, and result node
// with Dual-Theme IconSVG, Status badges, BadgeText, Visible flags, and HighlightRefs.
func analysisNodesWithState(a *femmodel.Analysis, st studyTreeState) []wire.BrowserNodeSpec {
	vis := boolPtr(true)
	status, badge := studyRootStatusAndBadge(a, st)
	return []wire.BrowserNodeSpec{{
		ID: "analysis", Label: "Analysis", IconSVG: iconSVG("analysis"),
		Status: status, BadgeText: badge, Visible: vis, Expanded: true, Menu: analysisRootMenu(),
		Children: []wire.BrowserNodeSpec{
			solverTreeNode(a.Solver()),
			meshTreeNode(a.Mesh(), st),
			materialsNode(a.Materials()),
			constraintsNode(a.Constraints()),
			resultsNode(a.Results(), st),
		},
	}}
}

func studyRootStatusAndBadge(a *femmodel.Analysis, st studyTreeState) (types.BrowserNodeStatus, string) {
	switch {
	case st.lastErr != "":
		return types.BrowserStatusError, "Error"
	case st.solved && st.dirty:
		return types.BrowserStatusStale, "Stale"
	case st.solved:
		return types.BrowserStatusValid, "Solved"
	case len(a.Constraints()) == 0:
		return types.BrowserStatusWarning, a.Solver().AnalysisType
	default:
		return types.BrowserStatusActive, a.Solver().AnalysisType
	}
}

func solverTreeNode(sv femmodel.SolverObject) wire.BrowserNodeSpec {
	return wire.BrowserNodeSpec{
		ID: "solver", Label: "Solver: " + sv.AnalysisType, IconSVG: iconSVG("solver"),
		Status: types.BrowserStatusValid, BadgeText: sv.AnalysisType, Visible: boolPtr(true), Menu: editMenu(),
	}
}

func meshTreeNode(m femmodel.MeshObject, st studyTreeState) wire.BrowserNodeSpec {
	status := types.BrowserStatusValid
	if !m.Quadratic {
		status = types.BrowserStatusWarning
	}
	if st.meshElements > 0 && st.dirty {
		status = types.BrowserStatusStale
	}
	return wire.BrowserNodeSpec{
		ID: "mesh", Label: "Mesh", IconSVG: iconSVG("mesh"),
		Status: status, BadgeText: meshBadgeText(m, st), Visible: boolPtr(true), Menu: editMenu(),
	}
}

func meshBadgeText(m femmodel.MeshObject, st studyTreeState) string {
	if st.meshElements > 0 {
		return fmt.Sprintf("%d el", st.meshElements)
	}
	order := "C3D10"
	if !m.Quadratic {
		order = "C3D4"
	}
	if m.MaxSizeMM > 0 {
		return fmt.Sprintf("%s mm · %s", formatNum(m.MaxSizeMM), order)
	}
	return "auto · " + order
}

func materialsNode(mats []femmodel.MaterialObject) wire.BrowserNodeSpec {
	glyph := iconSVG("material")
	kids := make([]wire.BrowserNodeSpec, len(mats))
	for i, m := range mats {
		status := types.BrowserStatusValid
		if m.YoungGPa <= 0 {
			status = types.BrowserStatusWarning
		}
		kids[i] = wire.BrowserNodeSpec{
			ID: fmt.Sprintf("mat:%d", i), Label: m.Name(), IconSVG: glyph,
			Status: status, BadgeText: formatNum(m.YoungGPa) + " GPa", Visible: boolPtr(true), Menu: editMenu(),
		}
	}
	return wire.BrowserNodeSpec{
		ID: "materials", Label: "Materials", IconSVG: glyph,
		Status: types.BrowserStatusValid, BadgeText: strconv.Itoa(len(mats)),
		Visible: boolPtr(true), Expanded: true, Children: kids,
	}
}

func constraintsNode(cons []femmodel.ConstraintObject) wire.BrowserNodeSpec {
	glyph := iconSVG("constraint")
	kids := make([]wire.BrowserNodeSpec, len(cons))
	var allRefs []string
	for i, c := range cons {
		refs := encodeFaceSelectionRefs(c.Faces)
		allRefs = append(allRefs, refs...)
		kids[i] = constraintLeafNode(i, c, glyph, refs)
	}
	status := types.BrowserStatusValid
	if len(cons) == 0 {
		status = types.BrowserStatusWarning
	}
	return wire.BrowserNodeSpec{
		ID: "constraints", Label: "Constraints & Loads", IconSVG: glyph,
		Status: status, BadgeText: strconv.Itoa(len(cons)), Visible: boolPtr(true),
		HighlightRefs: allRefs, Expanded: true, Menu: constraintsMenu(), Children: kids,
	}
}

func constraintLeafNode(index int, c femmodel.ConstraintObject, glyph string, refs []string) wire.BrowserNodeSpec {
	status := types.BrowserStatusValid
	if len(c.Faces) == 0 {
		status = types.BrowserStatusWarning
	}
	return wire.BrowserNodeSpec{
		ID:            fmt.Sprintf("con:%d", index),
		Label:         fmt.Sprintf("Constraint %d (%s)", index+1, c.Kind),
		IconSVG:       glyph,
		Status:        status,
		BadgeText:     fmt.Sprintf("%d face(s)", len(c.Faces)),
		Visible:       boolPtr(true),
		HighlightRefs: refs,
	}
}

func resultsNode(results []femmodel.ResultObject, st studyTreeState) wire.BrowserNodeSpec {
	glyph := iconSVG("result")
	status, badge := resultTreeStatus(st)
	vis := boolPtr(st.resultVisible)
	kids := make([]wire.BrowserNodeSpec, len(results))
	for i, r := range results {
		kids[i] = wire.BrowserNodeSpec{
			ID: fmt.Sprintf("result:%d", i), Label: r.Field, IconSVG: glyph,
			Status: status, BadgeText: badge, Visible: vis, Menu: editMenu(),
		}
	}
	return wire.BrowserNodeSpec{
		ID: "results", Label: "Results", IconSVG: glyph,
		Status: status, BadgeText: badge, Visible: vis, Expanded: true, Children: kids,
	}
}

func resultTreeStatus(st studyTreeState) (types.BrowserNodeStatus, string) {
	switch {
	case st.lastErr != "":
		return types.BrowserStatusError, "failed"
	case st.solved && !st.dirty:
		return types.BrowserStatusValid, st.peakBadge
	default:
		return types.BrowserStatusStale, "stale"
	}
}

// encodeFaceSelectionRefs formats raw face reference keys into host "face/<url-base64>" refs.
func encodeFaceSelectionRefs(rawKeys []string) []string {
	if len(rawKeys) == 0 {
		return nil
	}
	out := make([]string, len(rawKeys))
	for i, key := range rawKeys {
		out[i] = encodeFaceSelectionRef(key)
	}
	return out
}

func encodeFaceSelectionRef(rawOrRef string) string {
	if strings.HasPrefix(rawOrRef, faceRefPrefix) {
		return rawOrRef
	}
	return faceRefPrefix + base64.RawURLEncoding.EncodeToString([]byte(rawOrRef))
}

func analysisRootMenu() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "run", Label: "Run Study"}}
}

func constraintsMenu() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{
		{ID: "add", Label: "Add From Selection"},
		{ID: "clear", Label: "Clear"},
	}
}

func editMenu() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "edit", Label: "Edit…"}}
}

func boolPtr(v bool) *bool { return &v }

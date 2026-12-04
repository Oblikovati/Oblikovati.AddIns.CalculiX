// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/calculix/ccx/femmodel"
)

func TestAnalysisNodesReflectAggregate(t *testing.T) {
	a := femmodel.NewDefaultAnalysis()
	nodes := analysisNodes(a)
	if len(nodes) != 1 || nodes[0].ID != "analysis" {
		t.Fatalf("want single 'analysis' root, got %+v", nodes)
	}
	kids := childIDs(nodes[0].Children)
	for _, want := range []string{"solver", "mesh", "materials", "constraints", "results"} {
		if !contains(kids, want) {
			t.Fatalf("root missing %q child; got %v", want, kids)
		}
	}
	mats := findChild(nodes[0].Children, "materials")
	if len(mats.Children) != 1 || mats.Children[0].ID != "mat:0" {
		t.Fatalf("want one mat:0 leaf, got %+v", mats.Children)
	}
}

func TestAnalysisNodesListConstraints(t *testing.T) {
	a := femmodel.NewDefaultAnalysis()
	a.AddConstraint("C0", femmodel.ConstraintObject{Kind: "fixed", Faces: []string{"face:k"}})
	a.AddConstraint("C1", femmodel.ConstraintObject{Kind: "force", Faces: []string{"face:m"}})
	nodes := analysisNodes(a)
	cn := findChild(nodes[0].Children, "constraints")
	if len(cn.Children) != 2 || cn.Children[1].ID != "con:1" {
		t.Fatalf("want two constraint leaves con:0/con:1, got %+v", cn.Children)
	}
	if cn.Status != types.BrowserStatusValid || len(cn.HighlightRefs) != 2 || len(cn.Children[0].HighlightRefs) != 1 {
		t.Fatalf("expected valid status and highlightRefs on constraints, got %+v", cn)
	}
}

func TestAnalysisNodesStatusesAndBadgesLifecycle(t *testing.T) {
	a := femmodel.NewDefaultAnalysis()
	initial := analysisNodes(a)[0]
	if initial.Status != types.BrowserStatusWarning || initial.Visible == nil || !*initial.Visible {
		t.Fatalf("unconstrained study root should warn and be visible, got %+v", initial)
	}
	a.AddConstraint("C0", femmodel.ConstraintObject{Kind: "fixed", Faces: []string{"f0"}})
	solved := analysisNodesWithState(a, studyTreeState{
		solved: true, meshElements: 420, peakBadge: "185 MPa", resultVisible: true,
	})[0]
	if solved.Status != types.BrowserStatusValid || solved.BadgeText != "Solved" {
		t.Fatalf("solved root = %s/%q, want valid/Solved", solved.Status, solved.BadgeText)
	}
	resNode := findChild(solved.Children, "results")
	if resNode.Status != types.BrowserStatusValid || resNode.BadgeText != "185 MPa" {
		t.Fatalf("solved results node = %+v", resNode)
	}
	dirty := analysisNodesWithState(a, studyTreeState{
		solved: true, dirty: true, meshElements: 420, resultVisible: true,
	})[0]
	if dirty.Status != types.BrowserStatusStale || findChild(dirty.Children, "mesh").Status != types.BrowserStatusStale {
		t.Fatalf("dirty study/mesh should be stale, got %+v", dirty)
	}
	errored := analysisNodesWithState(a, studyTreeState{lastErr: "singular matrix", resultVisible: true})[0]
	if errored.Status != types.BrowserStatusError {
		t.Fatalf("errored root = %s, want error", errored.Status)
	}
}

func TestAnalysisNodesCarryGlyphs(t *testing.T) {
	nodes := analysisNodes(femmodel.NewDefaultAnalysis())
	var count int
	forEachNode(nodes, func(n wire.BrowserNodeSpec) {
		count++
		if n.IconSVG == "" {
			t.Errorf("node %q (%q) has no glyph", n.ID, n.Label)
		}
		if !n.Status.Valid() {
			t.Errorf("node %q has invalid status %q", n.ID, n.Status)
		}
	})
	mats := findChild(nodes[0].Children, "materials")
	res := findChild(nodes[0].Children, "results")
	if len(mats.Children) == 0 || len(res.Children) == 0 || count < 7 {
		t.Fatalf("expected full default tree walk, count=%d", count)
	}
}

func forEachNode(ns []wire.BrowserNodeSpec, fn func(wire.BrowserNodeSpec)) {
	for _, n := range ns {
		fn(n)
		forEachNode(n.Children, fn)
	}
}

func childIDs(ns []wire.BrowserNodeSpec) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.ID
	}
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func findChild(ns []wire.BrowserNodeSpec, id string) wire.BrowserNodeSpec {
	for _, n := range ns {
		if n.ID == id {
			return n
		}
	}
	return wire.BrowserNodeSpec{}
}

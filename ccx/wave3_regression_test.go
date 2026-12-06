// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func TestWeldSurfaceNeighborCellsAndSTLPrecision(t *testing.T) {
	// Two vertices within eps straddling a 0.5*eps grid boundary must weld into one vertex.
	eps := 1e-6 * math.Sqrt(3) * 100
	base := 100.0
	coords := []float64{
		base, 0, 0,
		base + 100, 0, 0,
		base, 100, 0,
		base + eps*0.49, 0, 0, // straddles cell boundary relative to base
		base + 100, 0, 0,
		base, 0, 100,
	}
	indices := []int{0, 1, 2, 3, 4, 5}
	sm, err := weldSurface(coords, indices)
	if err != nil {
		t.Fatal(err)
	}
	if len(sm.Verts) != 4 {
		t.Errorf("welded verts = %d, want 4 (neighbor-cell welding failed)", len(sm.Verts))
	}

	// STL output must preserve >6 significant digits (%.15g).
	sm.Verts[0] = [3]float64{123456.7890123, 0, 0}
	var buf bytes.Buffer
	if err := sm.writeSTL(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "123456.7890123") {
		t.Errorf("STL output lost precision:\n%s", buf.String())
	}
}

func TestParseMSHRejectsMalformedRowsWithoutPanic(t *testing.T) {
	badTags := `$MeshFormat
2.2 0 8
$EndMeshFormat
$Nodes
1
1 0 0 0
$EndNodes
$Elements
1
1 4 99 1 2
$EndElements
`
	if _, err := parseMSH(strings.NewReader(badTags)); err == nil {
		t.Errorf("expected error for out-of-bounds ntags=99")
	}

	badCoord := `$MeshFormat
2.2 0 8
$EndMeshFormat
$Nodes
1
1 notanumber 0 0
$EndNodes
$Elements
1
1 4 0 1 2 3 4
$EndElements
`
	if _, err := parseMSH(strings.NewReader(badCoord)); err == nil {
		t.Errorf("expected error for non-numeric node coordinate")
	}
}

func TestMatchCurvedFaceAndSortedNodes(t *testing.T) {
	// Simulate a closed cylindrical face where opposite normals cancel to zero.
	g1 := &faceAgg{
		centroidSum: [3]float64{10, 0, 5},
		normalSum:   [3]float64{1, 0, 0},
		areaSum:     1,
		lo:          [3]float64{0, -10, 0},
		hi:          [3]float64{10, 10, 10},
		hasBounds:   true,
		count:       1,
		nodes:       map[int]bool{5: true, 2: true, 9: true},
		facets:      [][3]int{{2, 5, 9}},
	}
	g2 := &faceAgg{
		centroidSum: [3]float64{-10, 0, 5},
		normalSum:   [3]float64{-1, 0, 0},
		areaSum:     1,
		lo:          [3]float64{-10, -10, 0},
		hi:          [3]float64{0, 10, 10},
		hasBounds:   true,
		count:       1,
		nodes:       map[int]bool{1: true, 8: true},
		facets:      [][3]int{{1, 8, 2}},
	}
	groups := map[int]*faceAgg{10: g1, 20: g2}
	matched := matchFaceWithBounds(groups, [3]float64{0, 0, 5}, [3]float64{0, 0, 0}, [3]float64{-10, -10, 0}, [3]float64{10, 10, 10})
	if matched == nil {
		t.Fatal("curved face with cancelling normals failed to match")
	}
	nodes := matched.nodeList()
	want := []int{1, 2, 5, 8, 9}
	if len(nodes) != len(want) {
		t.Fatalf("merged curved nodes = %v, want %v", nodes, want)
	}
	for i := range want {
		if nodes[i] != want[i] {
			t.Errorf("node[%d] = %d, want %d (must be sorted ascending)", i, nodes[i], want[i])
		}
	}
}

func TestSurfaceRenderDataDeformed(t *testing.T) {
	mesh := &TetMesh{
		Nodes: []Node{
			{ID: 1, X: 0, Y: 0, Z: 0},
			{ID: 2, X: 10, Y: 0, Z: 0},
			{ID: 3, X: 0, Y: 10, Z: 0},
		},
		Surface: []BoundaryFacet{{Corners: [3]int{1, 2, 3}}},
	}
	disp := map[int][3]float64{
		1: {0, 0, 0},
		2: {1, 2, 3},
		3: {0, 0, 0},
	}
	coords, _, _ := surfaceRenderDataDeformed(mesh, map[int]float64{1: 0, 2: 10, 3: 0}, disp, 5.0)
	// Node 2 deformed: (10 + 5*1, 0 + 5*2, 0 + 5*3) / 10 = (1.5, 1.0, 1.5) model units.
	if math.Abs(coords[3]-1.5) > 1e-9 || math.Abs(coords[4]-1.0) > 1e-9 || math.Abs(coords[5]-1.5) > 1e-9 {
		t.Errorf("deformed node 2 coords = (%g,%g,%g), want (1.5, 1.0, 1.5)", coords[3], coords[4], coords[5])
	}
}

func TestDerivedResultFields(t *testing.T) {
	res := &ResultField{
		Disp:   map[int][3]float64{1: {1, -2, 3}},
		Stress: map[int][6]float64{1: {100, 40, 10, 0, 0, 0}},
		Strain: map[int][6]float64{1: {0.001, 0, 0, 0, 0, 0}},
		PEEQ:   map[int]float64{1: 0.02},
		Temp:   map[int]float64{1: 350},
		Flux:   map[int][3]float64{1: {3, 4, 0}},
	}
	mid, _, _ := computeResultField(res, ResultMidPrincipal)
	if math.Abs(mid[1]-40) > 1e-9 {
		t.Errorf("mid principal = %g, want 40", mid[1])
	}
	tresca, _, _ := computeResultField(res, ResultTresca)
	if math.Abs(tresca[1]-45) > 1e-9 {
		t.Errorf("Tresca = %g, want 45", tresca[1])
	}
	sf, _, _ := computeResultFieldWithYield(res, ResultSafetyFactor, 250)
	wantSF := 250.0 / vonMises(res.Stress[1])
	if math.Abs(sf[1]-wantSF) > 1e-6 {
		t.Errorf("SafetyFactor = %g, want %g", sf[1], wantSF)
	}
	flux, _, _ := computeResultField(res, ResultHeatFlux)
	if math.Abs(flux[1]-5) > 1e-9 {
		t.Errorf("HeatFlux = %g, want 5", flux[1])
	}
	dx, _, _ := computeResultField(res, ResultDispX)
	dy, _, _ := computeResultField(res, ResultDispY)
	dz, _, _ := computeResultField(res, ResultDispZ)
	if dx[1] != 1 || dy[1] != -2 || dz[1] != 3 {
		t.Errorf("Disp components = (%g,%g,%g), want (1,-2,3)", dx[1], dy[1], dz[1])
	}
	temp, _, _ := computeResultField(res, ResultTemperature)
	if temp[1] != 350 {
		t.Errorf("Temperature = %g, want 350", temp[1])
	}
	peeq, _, _ := computeResultField(res, ResultPEEQ)
	if peeq[1] != 0.02 {
		t.Errorf("PEEQ = %g, want 0.02", peeq[1])
	}
	lo, hi := 10.0, 50.0
	leg := buildViewportLegendWithCutoff("Test", "MPa", 0, 100, 80, &lo, &hi)
	if leg.Min != 10 || leg.Max != 50 {
		t.Errorf("legend cutoff = [%g, %g], want [10, 50]", leg.Min, leg.Max)
	}
}

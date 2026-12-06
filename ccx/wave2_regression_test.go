// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"math"
	"strings"
	"testing"
)

func TestC3D10FaceNodeWeightsCornersZeroMidsidesThird(t *testing.T) {
	// Single C3D10 tet with face P1 = corners (1,2,3) in XY plane (area = 0.5*10*10 = 50),
	// mid-edges (5,6,7) on P1.
	mesh := &TetMesh{
		Nodes: []Node{
			{ID: 1, X: 0, Y: 0, Z: 0},
			{ID: 2, X: 10, Y: 0, Z: 0},
			{ID: 3, X: 0, Y: 10, Z: 0},
			{ID: 4, X: 0, Y: 0, Z: 10},
			{ID: 5, X: 5, Y: 0, Z: 0},
			{ID: 6, X: 5, Y: 5, Z: 0},
			{ID: 7, X: 0, Y: 5, Z: 0},
			{ID: 8, X: 0, Y: 0, Z: 5},
			{ID: 9, X: 5, Y: 0, Z: 5},
			{ID: 10, X: 0, Y: 5, Z: 5},
		},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}},
	}
	w := faceNodeWeights(mesh, []ElemFace{{Elem: 1, Face: 1}})
	if len(w) != 3 {
		t.Fatalf("C3D10 face weights len = %d, want 3 mid-edge nodes only", len(w))
	}
	for _, corner := range []int{1, 2, 3} {
		if w[corner] != 0 {
			t.Errorf("C3D10 corner node %d got weight %g, want 0", corner, w[corner])
		}
	}
	sum := 0.0
	for _, mid := range []int{5, 6, 7} {
		if math.Abs(w[mid]-1.0/3.0) > 1e-12 {
			t.Errorf("C3D10 mid-edge node %d weight = %g, want 1/3", mid, w[mid])
		}
		sum += w[mid]
	}
	if math.Abs(sum-1.0) > 1e-12 {
		t.Errorf("weights sum = %g, want 1", sum)
	}
}

func TestMultipleElasticSupportsUniqueElementIDs(t *testing.T) {
	mesh := &TetMesh{
		Nodes:    []Node{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 3, 4}}},
	}
	groups := &FaceGroups{
		Nodes: map[string][]int{
			"f0": {1, 2},
			"f1": {3, 4},
		},
		ElemFaces: map[string][]ElemFace{},
	}
	model := &AnalysisModel{Analysis: AnalysisStatic, Mesh: mesh, Material: MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3}}
	rc := &ResolveContext{Model: model, Mesh: mesh, Groups: groups}
	resolveSpecs([]ConstraintSpec{
		ElasticSupportSpec{Name: "SP0", Faces: []string{"f0"}, StiffnessTotal: 100},
		ElasticSupportSpec{Name: "SP1", Faces: []string{"f1"}, StiffnessTotal: 200},
	}, rc)
	if len(model.Springs) != 2 {
		t.Fatalf("expected 2 spring supports, got %d", len(model.Springs))
	}
	if model.Springs[0].FirstElem == model.Springs[1].FirstElem {
		t.Errorf("duplicate SPRING1 FirstElem IDs: both %d", model.Springs[0].FirstElem)
	}
	if model.Springs[1].FirstElem < model.Springs[0].FirstElem+6 {
		t.Errorf("SPRING1 ranges overlap: %d and %d", model.Springs[0].FirstElem, model.Springs[1].FirstElem)
	}
}

func TestObliqueRollerEmitsTransform(t *testing.T) {
	mesh := &TetMesh{
		Nodes:    []Node{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 3, 4}}},
	}
	s2 := math.Sqrt2 / 2
	groups := &FaceGroups{
		Nodes:   map[string][]int{"tilt": {1, 2, 3}},
		Normals: map[string][3]float64{"tilt": {s2, s2, 0}},
	}
	model := &AnalysisModel{Analysis: AnalysisStatic, Mesh: mesh, Material: MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3}}
	resolveSpecs([]ConstraintSpec{RollerSpec{Name: "ROL", Faces: []string{"tilt"}}}, &ResolveContext{Model: model, Mesh: mesh, Groups: groups})

	if len(model.Fixed) != 1 || model.Fixed[0].Transform == nil {
		t.Fatalf("oblique roller did not attach *TRANSFORM: %+v", model.Fixed)
	}
	if model.Fixed[0].DOFLow != 1 || model.Fixed[0].DOFHigh != 1 {
		t.Errorf("oblique roller DOFs = (%d,%d), want (1,1)", model.Fixed[0].DOFLow, model.Fixed[0].DOFHigh)
	}
	deck := writeDeckString(t, model)
	if !strings.Contains(deck, "*TRANSFORM, NSET=ROL, TYPE=R") {
		t.Errorf("deck missing *TRANSFORM card:\n%s", deck)
	}
}

func TestContactPenaltyScalingAndOptions(t *testing.T) {
	mesh := &TetMesh{
		Nodes:    []Node{{ID: 1, X: 0, Y: 0, Z: 0}, {ID: 2, X: 100, Y: 100, Z: 100}},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 1, 2}}},
	}
	model := &AnalysisModel{Mesh: mesh, Material: MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3}}
	k := contactPenaltyStiffness(model, mesh)
	// diag = 100*sqrt(3) ≈ 173.2 mm -> charLen ≈ 17.32 mm -> K = 50 * 210000 / 17.32 ≈ 6.06e5 MPa/mm.
	if k <= 0 || k >= 50*210000 {
		t.Errorf("contactPenaltyStiffness = %g, expected length-scaled value < %g", k, 50*210000.0)
	}

	deck := writeDeckString(t, &AnalysisModel{
		Analysis: AnalysisStatic,
		Mesh:     unitTet(),
		Material: MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3},
		Contacts: []ContactPair{{
			Name:           "C0",
			Slave:          []ElemFace{{Elem: 1, Face: 1}},
			Master:         []ElemFace{{Elem: 1, Face: 2}},
			Stiffness:      100000,
			StickSlope:     5000,
			FrictionMu:     0.2,
			Adjust:         0.01,
			GapConductance: 10,
		}},
	})
	for _, want := range []string{"ADJUST=0.01", "0.2, 5000", "*GAP CONDUCTANCE"} {
		if !strings.Contains(deck, want) {
			t.Errorf("contact deck missing %q:\n%s", want, deck)
		}
	}
}

func TestExplicitConstraintFacesAndBodyLoadsCompose(t *testing.T) {
	specs := []ConstraintSpec{
		FixedSpec{Name: "C0", Faces: []string{"faceA"}},
		GravitySpec{Accel: 9810, Dir: [3]float64{0, 0, -1}},
	}
	got := constraintFaces(specs)
	if len(got) != 1 || got[0] != "faceA" {
		t.Errorf("constraintFaces = %v, want [faceA]", got)
	}

	// Verify Gravity and Centrifugal round-trip through objectForKind -> constraintSpecFor.
	s := defaultSettings()
	s.GravityG = 2
	gravObj := objectForKind(KindGravity, nil, s)
	if sp, ok := constraintSpecFor(gravObj).(GravitySpec); !ok || math.Abs(sp.Accel-2*standardGravityMMs2) > 1e-6 {
		t.Errorf("gravity round-trip failed: %+v", constraintSpecFor(gravObj))
	}
	s.RotationRadS = 50
	centObj := objectForKind(KindCentrifugal, nil, s)
	if sp, ok := constraintSpecFor(centObj).(CentrifugalSpec); !ok || sp.Omega2 != 2500 {
		t.Errorf("centrifugal round-trip failed: %+v", constraintSpecFor(centObj))
	}
}

func TestPrereqChecksDensityModalOrthoDisplacementAndCoupledFlux(t *testing.T) {
	// Frequency without density must fail; free-free modal with density must pass.
	modalNoDens := &AnalysisModel{
		Analysis:       AnalysisFrequency,
		Mesh:           unitTet(),
		Material:       MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3},
		EigenmodeCount: 3,
	}
	if err := checkPrerequisites(modalNoDens); err == nil || !strings.Contains(err.Error(), "density") {
		t.Errorf("expected density error for frequency analysis, got %v", err)
	}
	modalNoDens.Material.DensityTonneMM3 = 7.85e-9
	if err := checkPrerequisites(modalNoDens); err != nil {
		t.Errorf("free-free modal with density rejected: %v", err)
	}

	// DisplacementBC counts as a support.
	dispOnly := &AnalysisModel{
		Analysis:      AnalysisStatic,
		Mesh:          unitTet(),
		Material:      MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3},
		Displacements: []DisplacementBC{{Name: "D", Nodes: []int{1}, DOF: 3, Value: 1.0}},
	}
	if err := checkPrerequisites(dispOnly); err != nil {
		t.Errorf("DisplacementBC model rejected: %v", err)
	}

	// Orthotropic material validates E1..E3 / G12..G23 without requiring scalar YoungMPa.
	orthoModel := validModel()
	orthoModel.Material = MaterialProps{
		Name:  "CFRP",
		Ortho: &OrthoElastic{E1MPa: 140000, E2MPa: 10000, E3MPa: 10000, G12MPa: 5000, G13MPa: 5000, G23MPa: 3500},
	}
	if err := checkPrerequisites(orthoModel); err != nil {
		t.Errorf("valid orthotropic model rejected: %v", err)
	}

	// Coupled thermal driven by 1 TemperatureBC + HeatFlux must pass.
	coupledFlux := &AnalysisModel{
		Analysis:     AnalysisCoupledThermal,
		Mesh:         unitTet(),
		Material:     MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3, ExpansionPerK: 1.2e-5, Conductivity: 50},
		Fixed:        []FixedConstraint{{Name: "FIX", Nodes: []int{1}, DOFLow: 1, DOFHigh: 3}},
		Temperatures: []TemperatureBC{{Name: "TCOLD", Nodes: []int{1}, TempK: 300}},
		HeatFluxes:   []HeatFlux{{Name: "Q", Faces: []ElemFace{{Elem: 1, Face: 2}}, Flux: 10}},
	}
	if err := checkPrerequisites(coupledFlux); err != nil {
		t.Errorf("flux-driven coupled model rejected: %v", err)
	}
}

func TestTieMatchesPartialOverlapAndOptions(t *testing.T) {
	// Large plate face [0..100, 0..100] at Z=0 (normal +Z) partially overlapped by smaller
	// block face [0..20, 0..20] at Z=0 (normal -Z): centroids differ by 40 mm, yet boxes overlap.
	a := tieGroup{
		body:     0,
		centroid: [3]float64{50, 50, 0},
		normal:   [3]float64{0, 0, 1},
		lo:       [3]float64{0, 0, 0},
		hi:       [3]float64{100, 100, 0},
	}
	b := tieGroup{
		body:     1,
		centroid: [3]float64{10, 10, 0},
		normal:   [3]float64{0, 0, -1},
		lo:       [3]float64{0, 0, 0},
		hi:       [3]float64{20, 20, 0},
	}
	if !coincidentFaces(a, b, 1.0) {
		t.Errorf("partial-overlap coplanar faces failed to match")
	}
	// Verify *TIE options emit cleanly.
	deck := writeDeckString(t, &AnalysisModel{
		Analysis: AnalysisStatic,
		Mesh:     unitTet(),
		Material: MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3},
		Ties: []TieConstraint{{
			Name:              "TIE0",
			Slave:             []ElemFace{{Elem: 1, Face: 1}},
			Master:            []ElemFace{{Elem: 1, Face: 2}},
			PositionTolerance: 0.5,
			NoAdjust:          true,
		}},
	})
	if !strings.Contains(deck, "*TIE, NAME=TIE0, POSITION TOLERANCE=0.5, ADJUST=NO") {
		t.Errorf("tie options missing:\n%s", deck)
	}
}

// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"math"
	"strings"
	"testing"
)

func TestStudyJSONPersistenceRoundTrip(t *testing.T) {
	eng := NewEngine(nil)
	eng.applyPanelEdit("analysis", string(AnalysisCoupledThermal))
	eng.applyPanelEdit("mesh_size", "4.5")
	eng.applyPanelEdit("transient_time", "12.5")
	eng.applyPanelEdit("result_field", string(ResultTresca))
	eng.applyPanelEdit("deform_scale", "10")
	eng.mu.Lock()
	eng.scopedFaces = []string{"faceA", "faceB"}
	eng.builderKind = KindPressure
	eng.analysis.AddConstraint("C0", objectForKind(KindPressure, []string{"faceB"}, defaultSettings()))
	eng.mu.Unlock()

	raw, err := eng.SaveStudyJSON()
	if err != nil {
		t.Fatalf("SaveStudyJSON: %v", err)
	}

	eng2 := NewEngine(nil)
	if err := eng2.LoadStudyJSON(raw); err != nil {
		t.Fatalf("LoadStudyJSON: %v", err)
	}
	s, specs := eng2.study()
	if s.Analysis != AnalysisCoupledThermal || s.MeshSizeMM != 4.5 || s.TransientTimeS != 12.5 {
		t.Errorf("restored solver/mesh = (%q, %g, %g)", s.Analysis, s.MeshSizeMM, s.TransientTimeS)
	}
	if s.ResultField != ResultTresca || s.DeformScale != 10 {
		t.Errorf("restored result = (%q, %g)", s.ResultField, s.DeformScale)
	}
	if len(specs) != 1 || specs[0].Kind() != KindPressure {
		t.Errorf("restored constraints = %+v, want 1 pressure", specs)
	}
	if got := eng2.scopedFaceCopy(); len(got) != 2 || got[0] != "faceA" {
		t.Errorf("restored scopedFaces = %v, want [faceA faceB]", got)
	}
	// RemoveConstraint deletes individual constraint by index.
	if !eng2.analysis.RemoveConstraint(0) || len(eng2.analysis.Constraints()) != 0 {
		t.Errorf("RemoveConstraint(0) failed")
	}
}

func TestInspectorVisibilityDoesNotLockOutGravity(t *testing.T) {
	eng := NewEngine(nil)
	eng.applyPanelEdit("constraint_type", string(KindForce))
	// Selecting load_type=gravity must clear builderKind and reveal gravity input.
	eng.applyPanelEdit("load_type", string(LoadGravity))
	s, _ := eng.study()
	eng.mu.Lock()
	s.BuilderKind = eng.builderKind
	eng.mu.Unlock()
	if !showGravityInput(s) {
		t.Errorf("showGravityInput = false after switching load_type to gravity (builderKind=%q)", s.BuilderKind)
	}
	// Selecting constraint_type=centrifugal must reveal rotation input directly.
	eng.applyPanelEdit("constraint_type", string(KindCentrifugal))
	eng.mu.Lock()
	s.BuilderKind = eng.builderKind
	eng.mu.Unlock()
	if !showRotationInput(s) {
		t.Errorf("showRotationInput = false when builderKind=centrifugal")
	}
}

func TestElectrostaticsModePermittivityAndCFLUX(t *testing.T) {
	model := &AnalysisModel{
		Analysis:      AnalysisElectromagnetic,
		Electrostatic: true,
		Mesh:          unitTet(),
		Material:      MaterialProps{Name: "GLASS", RelativePermittivity: 4.0},
		Temperatures:  []TemperatureBC{{Name: "VGND", Nodes: []int{1}, TempK: 0}},
		ConcentratedFlux: []ConcentratedFlux{
			{Name: "Q", Nodes: []int{2, 3}, Total: 2e-9, Amplitude: "RAMP"},
		},
		Amplitudes: []AmplitudeCurve{
			{Name: "RAMP", Points: [][2]float64{{0, 0}, {1, 1}}},
		},
	}
	if err := checkPrerequisites(model); err != nil {
		t.Fatalf("electrostatic prereqs failed: %v", err)
	}
	deck := writeDeckString(t, model)
	wantCond := 4.0 * vacuumPermittivityConsistent
	if !strings.Contains(deck, "*AMPLITUDE, NAME=RAMP") || !strings.Contains(deck, "*CFLUX, AMPLITUDE=RAMP") {
		t.Errorf("electrostatic deck missing *AMPLITUDE or *CFLUX:\n%s", deck)
	}
	if math.Abs(wantCond-3.54167512512e-14) > 1e-22 {
		t.Errorf("unexpected permittivity constant: %g", wantCond)
	}
	if !strings.Contains(deck, "3.54167512512e-14") {
		t.Errorf("electrostatic deck missing ε₀·εᵣ conductivity:\n%s", deck)
	}
}

func TestExtendedDeckCardsRigidBodyCavityRadiationPlasticCurveAndStepControls(t *testing.T) {
	model := &AnalysisModel{
		Analysis:         AnalysisCoupledThermal,
		UncoupledThermal: true,
		SolverName:       "PASTIX",
		DirectStep:       true,
		Transient:        &TransientStep{IncrementS: 0.5, TotalS: 5.0},
		Mesh:             unitTet(),
		Sections: []MaterialSection{{
			ElsetName:  "Eb0",
			ElementIDs: []int{1},
			Material: MaterialProps{
				Name:            "STEEL",
				YoungMPa:        210000,
				Poisson:         0.3,
				DensityTonneMM3: 7.85e-9,
				ExpansionPerK:   1.2e-5,
				Conductivity:    50,
				SpecificHeat:    5e8,
				PlasticCurve:    [][2]float64{{250, 0}, {400, 0.1}},
			},
			Orientation: &MaterialOrientation{Name: "ORI1", AxisA: [3]float64{1, 0, 0}, AxisB: [3]float64{0, 1, 0}},
		}},
		RigidBodies: []RigidBodyConstraint{{
			Name: "RB1", Nodes: []int{1, 2}, RefNode: 100, RotNode: 101,
			Moment: [3]float64{0, 0, 5000},
		}},
		Radiations: []RadiationBC{{
			Name: "CAV", Faces: []ElemFace{{Elem: 1, Face: 2}},
			Emissivity: 0.9, AmbientK: -1.0, CavityName: "CAV1",
		}},
		SectionPrints: []SectionPrint{{Name: "SEC1", Faces: []ElemFace{{Elem: 1, Face: 1}}}},
	}
	deck := writeDeckString(t, model)
	for _, want := range []string{
		"*PLASTIC\n250, 0\n400, 0.1",
		"*ORIENTATION, NAME=ORI1",
		"*SOLID SECTION, ELSET=Eb0, MATERIAL=STEEL, ORIENTATION=ORI1",
		"*RIGID BODY, NSET=RB1, REF NODE=100, ROT NODE=101",
		"*UNCOUPLED TEMPERATURE-DISPLACEMENT, SOLVER=PASTIX, DIRECT",
		"*RADIATE, CAVITY=CAV1",
		"1, R2CR, -1, 0.9",
		"*SECTION PRINT, SURFACE=SEC1_SURF, NAME=SEC1",
		"SOF, SOM, SOAREA",
		"101, 3, 5000",
	} {
		if !strings.Contains(deck, want) {
			t.Errorf("extended deck missing %q:\n%s", want, deck)
		}
	}
}

func TestTransientHeatTransferAndZeroPressureSkip(t *testing.T) {
	model := &AnalysisModel{
		Analysis:  AnalysisHeatTransfer,
		Transient: &TransientStep{IncrementS: 1, TotalS: 10},
		Mesh:      unitTet(),
		Material:  MaterialProps{Name: "S", Conductivity: 50, DensityTonneMM3: 7.85e-9, SpecificHeat: 5e8},
		Pressures: []PressureLoad{{
			Name:       "HYDRO",
			Faces:      []ElemFace{{Elem: 1, Face: 1}, {Elem: 1, Face: 2}},
			PerFaceMPa: []float64{0, 0.5},
		}},
	}
	deck := writeDeckString(t, model)
	if !strings.Contains(deck, "*HEAT TRANSFER\n1, 10") {
		t.Errorf("transient heat transfer missing time line:\n%s", deck)
	}
	if strings.Contains(deck, "1, P1, 0") {
		t.Errorf("zero-pressure facet above free surface should be skipped:\n%s", deck)
	}
	if !strings.Contains(deck, "1, P2, 0.5") {
		t.Errorf("non-zero hydrostatic facet missing:\n%s", deck)
	}
}

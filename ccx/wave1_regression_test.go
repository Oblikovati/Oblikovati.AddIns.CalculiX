// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func TestMaterialPropsFromInfoComplete(t *testing.T) {
	info := wire.MaterialInfo{
		ID:          "cu",
		DisplayName: "Copper",
		Density:     8.96,
		Mechanical:  types.Mechanical{YoungsModulus: 117, PoissonsRatio: 0.34, YieldStrength: 70},
		Thermal:     types.Thermal{Conductivity: 385, ExpansionCoeff: 1.65e-5, SpecificHeat: 385},
		Electrical:  types.Electrical{Resistivity: 1.68e-8},
	}
	m := materialPropsFromInfo(info)
	wantSigma := (1 / 1.68e-8) * 1e-3 // S/mm
	if math.Abs(m.ElectricalSigma-wantSigma)/wantSigma > 1e-9 {
		t.Errorf("ElectricalSigma = %g, want %g S/mm", m.ElectricalSigma, wantSigma)
	}
	if math.Abs(m.SpecificHeat-385e6) > 1e-3 {
		t.Errorf("SpecificHeat = %g, want %g mJ/(t·K)", m.SpecificHeat, 385e6)
	}
	if m.YieldMPa != 70 {
		t.Errorf("YieldMPa = %g, want 70", m.YieldMPa)
	}

	// Fallback fills unset zero properties on a sparse host material.
	sparse := mergeMaterialFallback(materialPropsFromInfo(wire.MaterialInfo{ID: "x"}), defaultSettings().material())
	if sparse.SpecificHeat <= 0 || sparse.DensityTonneMM3 <= 0 {
		t.Errorf("fallback did not populate unset fields: %+v", sparse)
	}
}

func TestDeckGuardInvalidPlasticAndNLGEOM(t *testing.T) {
	mesh := &TetMesh{
		Nodes:    []Node{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 3, 4}}},
	}
	// Hyperelastic + YieldMPa must NOT emit *PLASTIC, and *FREQUENCY must NOT emit NLGEOM.
	deck := writeDeckString(t, &AnalysisModel{
		Analysis: AnalysisFrequency,
		Mesh:     mesh,
		Material: MaterialProps{
			Name:            "RUBBER",
			DensityTonneMM3: 1e-9,
			YieldMPa:        50,
			Hyper:           &NeoHooke{C10: 1.0, D1: 0.1},
		},
		EigenmodeCount: 3,
		MaxIncrements:  500,
	})
	if strings.Contains(deck, "*PLASTIC") {
		t.Errorf("*PLASTIC must not follow *HYPERELASTIC:\n%s", deck)
	}
	if strings.Contains(deck, "NLGEOM") {
		t.Errorf("*FREQUENCY must not emit NLGEOM:\n%s", deck)
	}
	if !strings.Contains(deck, "*STEP, INC=500") {
		t.Errorf("expected INC=500 on *STEP:\n%s", deck)
	}
}

func TestDeckDisambiguatesCollidingMaterialNames(t *testing.T) {
	mesh := &TetMesh{
		Nodes: []Node{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}, {ID: 6}, {ID: 7}, {ID: 8}},
		Elements: []TetElement{
			{ID: 1, Nodes: []int{1, 2, 3, 4}, Body: 0},
			{ID: 2, Nodes: []int{5, 6, 7, 8}, Body: 1},
		},
	}
	deck := writeDeckString(t, &AnalysisModel{
		Analysis: AnalysisStatic,
		Mesh:     mesh,
		Sections: []MaterialSection{
			{ElsetName: "Eb0", ElementIDs: []int{1}, Material: MaterialProps{Name: "Steel_304", YoungMPa: 200000, Poisson: 0.3}},
			{ElsetName: "Eb1", ElementIDs: []int{2}, Material: MaterialProps{Name: "Steel_304", YoungMPa: 193000, Poisson: 0.29}},
		},
	})
	if !strings.Contains(deck, "*MATERIAL, NAME=Steel_304\n") || !strings.Contains(deck, "*MATERIAL, NAME=Steel_304_2\n") {
		t.Errorf("colliding material names were not disambiguated:\n%s", deck)
	}
	if !strings.Contains(deck, "*SOLID SECTION, ELSET=Eb1, MATERIAL=Steel_304_2") {
		t.Errorf("second section did not bind to disambiguated material:\n%s", deck)
	}
}

func TestElasticTableUsesColdTempKAndNoDuplicateInitTemp(t *testing.T) {
	s := defaultSettings()
	s.ColdTempK = 300
	s.HotTempK = 500
	s.YoungHotGPa = 150
	tbl := s.elasticTable()
	if len(tbl) != 2 || tbl[0].TempK != 300 || tbl[1].TempK != 500 {
		t.Fatalf("elasticTable = %+v, want TempK [300, 500]", tbl)
	}

	mesh := &TetMesh{
		Nodes:    []Node{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		Elements: []TetElement{{ID: 1, Nodes: []int{1, 2, 3, 4}}},
	}
	deck := writeDeckString(t, &AnalysisModel{
		Analysis:     AnalysisThermomech,
		Mesh:         mesh,
		Material:     MaterialProps{Name: "S", YoungMPa: 210000, Poisson: 0.3, ExpansionPerK: 1.2e-5},
		Thermal:      &ThermalLoad{DeltaK: 100},
		InitialTempK: 300,
	})
	if count := strings.Count(deck, "*INITIAL CONDITIONS, TYPE=TEMPERATURE"); count != 1 {
		t.Errorf("expected 1 *INITIAL CONDITIONS card, got %d:\n%s", count, deck)
	}

	// Radiation with ColdTempK=0 must still emit a positive initial temperature seed.
	radDeck := writeDeckString(t, &AnalysisModel{
		Analysis:     AnalysisHeatTransfer,
		Mesh:         mesh,
		Material:     MaterialProps{Name: "S", Conductivity: 50},
		Radiations:   []RadiationBC{{Name: "RAD", Faces: []ElemFace{{Elem: 1, Face: 1}}, Emissivity: 0.8, AmbientK: 300}},
		InitialTempK: 0,
	})
	if !strings.Contains(radDeck, "*INITIAL CONDITIONS, TYPE=TEMPERATURE\nNall, 300") {
		t.Errorf("radiation deck missing positive initial temperature seed:\n%s", radDeck)
	}
}

func TestMaxYoungMPaHandlesNonScalarMaterials(t *testing.T) {
	m := &AnalysisModel{
		Mesh: &TetMesh{Elements: []TetElement{{ID: 1}}},
		Material: MaterialProps{
			Name:  "RUBBER",
			Hyper: &NeoHooke{C10: 2.0, D1: 0.05},
		},
	}
	if got := m.maxYoungMPa(); got != 12.0 {
		t.Errorf("hyperelastic maxYoungMPa = %g, want 12", got)
	}
	m.Material = MaterialProps{
		Name:  "ORTHO",
		Ortho: &OrthoElastic{E1MPa: 10000, E2MPa: 50000, E3MPa: 20000},
	}
	if got := m.maxYoungMPa(); got != 50000 {
		t.Errorf("ortho maxYoungMPa = %g, want 50000", got)
	}
}

func TestParseTotalReactionLastIncrementAndMultiSet(t *testing.T) {
	dat := `
 total force (fx,fy,fz) for set FIX1 and time  0.1000000E+00
   1.0000000E+01  0.0000000E+00  0.0000000E+00

 total force (fx,fy,fz) for set FIX1 and time  0.1000000E+01
   1.0000000E+02  0.0000000E+00  0.0000000E+00

 total force (fx,fy,fz) for set FIX2 and time  0.1000000E+01
   5.0000000E+01  0.0000000E+00  0.0000000E+00
`
	v, err := parseTotalReaction(strings.NewReader(dat))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(v[0]-150) > 1e-6 {
		t.Errorf("reaction fx = %g, want 150 (final increment summed over FIX1+FIX2)", v[0])
	}
}

func TestParseFRDExactBlockNamesAndMultiStep(t *testing.T) {
	frd := "" +
		"  100CL  101 0.500000000         1\n" +
		" -4  DISP        4    1\n" +
		" -1         1 1.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -1         2 2.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -3\n" +
		" -4  DISPI       4    1\n" +
		" -1         1 9.99999E+02 0.00000E+00 0.00000E+00\n" +
		" -3\n" +
		"  100CL  101 1.000000000         2\n" +
		" -4  DISP        4    1\n" +
		" -1         1 5.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -3\n" +
		" -4  STRESS      6    1\n" +
		" -1         1-1.00000E+01 0.00000E+00 0.00000E+00 0.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -3\n" +
		" -4  STRESSI     6    1\n" +
		" -1         1 9.99999E+02 0.00000E+00 0.00000E+00 0.00000E+00 0.00000E+00 0.00000E+00\n" +
		" -3\n" +
		" -4  NDTEMP      1    1\n" +
		" -1         1 3.50000E+02\n" +
		" -3\n" +
		" -4  PE          1    1\n" +
		" -1         1 1.25000E-02\n" +
		" -3\n"
	res, err := parseFRD(strings.NewReader(frd))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Steps) != 2 {
		t.Errorf("Steps = %d, want 2", len(res.Steps))
	}
	if res.Disp[1][0] != 5.0 {
		t.Errorf("Disp[1].X = %g, want 5.0 (DISPI must not overwrite DISP)", res.Disp[1][0])
	}
	if _, stale := res.Disp[2]; stale {
		t.Errorf("node 2 from earlier step leaked into later partial DISP block")
	}
	if res.Stress[1][0] != -10.0 {
		t.Errorf("Stress[1].Sxx = %g, want -10.0 (STRESSI must not overwrite STRESS)", res.Stress[1][0])
	}
	if res.Temp[1] != 350.0 {
		t.Errorf("Temp[1] = %g, want 350.0", res.Temp[1])
	}
	if res.PEEQ[1] != 0.0125 {
		t.Errorf("PEEQ[1] = %g, want 0.0125", res.PEEQ[1])
	}
}

func TestPeakNegativeFieldAndSubnormalPrincipal(t *testing.T) {
	neg := map[int]float64{1: -50, 2: -10, 3: -25}
	if got := peak(neg); got != -10 {
		t.Errorf("peak(negative) = %g, want -10", got)
	}
	if got := peak(nil); got != 0 {
		t.Errorf("peak(empty) = %g, want 0", got)
	}
	s1, s2, s3 := principalStresses([6]float64{10, 20, 30, 1e-320, 0, 0})
	if math.IsNaN(s1) || math.IsNaN(s2) || math.IsNaN(s3) {
		t.Errorf("subnormal off-diagonal produced NaN: (%g, %g, %g)", s1, s2, s3)
	}
}

func TestCheckCcxConvergence(t *testing.T) {
	dir := t.TempDir()
	stem := filepath.Join(dir, "study")
	model := &AnalysisModel{
		Analysis: AnalysisStatic,
		Material: MaterialProps{YieldMPa: 250},
	}
	// Incomplete .sta (stopped at 0.3 of 1.0, last attempt unconverged) must fail.
	badSta := "" +
		"SUMMARY OF JOB INFORMATION\n" +
		"  STEP      INC  ATT  IR  TOTAL TIME    STEP TIME     INC TIME\n" +
		"     1        1    1   0  1  2  0.100000E+00  0.100000E+00  0.100000E+00\n" +
		"     1        2    1   0  1  2  0.300000E+00  0.300000E+00  0.200000E+00\n" +
		"     1        3    1U  0  1  2  0.300000E+00  0.300000E+00  0.100000E+00\n"
	if err := os.WriteFile(stem+".sta", []byte(badSta), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkCcxConvergence(stem, model); err == nil {
		t.Errorf("expected convergence error for incomplete .sta")
	}

	goodSta := "" +
		"     1        1    1   0  1  2  0.500000E+00  0.500000E+00  0.500000E+00\n" +
		"     1        2    1   0  1  2  0.100000E+01  0.100000E+01  0.500000E+00\n"
	if err := os.WriteFile(stem+".sta", []byte(goodSta), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkCcxConvergence(stem, model); err != nil {
		t.Errorf("unexpected error for converged .sta: %v", err)
	}
}

func TestEngineShutdownIdempotent(t *testing.T) {
	eng := NewEngine(nil)
	eng.Shutdown()
	eng.Shutdown() // idempotent
	select {
	case <-eng.context().Done():
	default:
		t.Errorf("engine context not cancelled after Shutdown")
	}
}

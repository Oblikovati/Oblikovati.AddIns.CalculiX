// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const fakeSolversEnv = "CCX_TEST_FAKE_SOLVERS"

// TestMain intercepts subprocess invocations when CCX_TEST_FAKE_SOLVERS=1 so unit tests
// exercise the complete gmsh + ccx host study pipeline deterministically with CGO_ENABLED=0
// and without external C++/Fortran binaries.
func TestMain(m *testing.M) {
	if os.Getenv(fakeSolversEnv) == "1" {
		runFakeSolverSubprocess(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

func runFakeSolverSubprocess(args []string) {
	for i, a := range args {
		if a == "-o" && i+1 < len(args) {
			if err := os.WriteFile(args[i+1], []byte(fakeKuhnBoxMSH()), 0o600); err != nil {
				os.Exit(2)
			}
			os.Exit(0)
		}
		if a == "-i" && i+1 < len(args) {
			stem := args[i+1]
			fmt.Println(" Using up to 2 cpu(s) for the stress calculation.")
			fmt.Println(" Job finished")
			_ = os.WriteFile(stem+".frd", []byte(fakeConvergedFRD()), 0o600)
			_ = os.WriteFile(stem+".dat", []byte(fakeConvergedDAT()), 0o600)
			os.Exit(0)
		}
	}
	os.Exit(1)
}

func fakeKuhnBoxMSH() string {
	return strings.Join([]string{
		"$MeshFormat",
		"2.2 0 8",
		"$EndMeshFormat",
		"$Nodes",
		"8",
		"1 0 0 0",
		"2 200 0 0",
		"3 200 10 0",
		"4 0 10 0",
		"5 0 0 10",
		"6 200 0 10",
		"7 200 10 10",
		"8 0 10 10",
		"$EndNodes",
		"$Elements",
		"10",
		"1 2 2 1 1 1 4 8",
		"2 2 2 1 1 1 8 5",
		"3 2 2 1 2 2 3 7",
		"4 2 2 1 2 2 7 6",
		"5 4 2 1 1 1 2 3 7",
		"6 4 2 1 1 1 2 6 7",
		"7 4 2 1 1 1 4 3 7",
		"8 4 2 1 1 1 4 8 7",
		"9 4 2 1 1 1 5 6 7",
		"10 4 2 1 1 1 5 8 7",
		"$EndElements",
		"",
	}, "\n")
}

func fakeConvergedFRD() string {
	var b strings.Builder
	b.WriteString("    1PSTEP                         1           1           1\n")
	b.WriteString(" -4  DISP        4    1\n")
	for id := 1; id <= 8; id++ {
		fmt.Fprintf(&b, " -1%10d%12.5E%12.5E%12.5E\n", id, 0.0, 0.0, -0.05*float64(id))
	}
	b.WriteString(" -3\n")
	b.WriteString(" -4  STRESS      4    1\n")
	for id := 1; id <= 8; id++ {
		fmt.Fprintf(&b, " -1%10d%12.5E%12.5E%12.5E%12.5E%12.5E%12.5E\n",
			id, 25.0*float64(id), 0.0, 0.0, 0.0, 0.0, 0.0)
	}
	b.WriteString(" -3\n")
	b.WriteString(" -4  NDTEMP      1    1\n")
	for id := 1; id <= 8; id++ {
		fmt.Fprintf(&b, " -1%10d%12.5E\n", id, 300.0+10.0*float64(id))
	}
	b.WriteString(" -3\n")
	return b.String()
}

func fakeConvergedDAT() string {
	return strings.Join([]string{
		" E I G E N V A L U E   O U T P U T",
		" MODE NO   EIGENVALUE   FREQUENCY(RAD/TIME)   FREQUENCY(CYCLES/TIME)",
		" 1  1.5791E+05  3.9738E+02  6.3245E+01  0.0000E+00",
		" 2  6.3165E+05  7.9476E+02  1.2649E+02  0.0000E+00",
		"",
		" B U C K L I N G   F A C T O R   O U T P U T",
		" MODE NO   BUCKLING FACTOR",
		" 1  4.2500E+00",
		"",
		" total force (fx,fy,fz) for set NFIX and time 0.1000000E+01",
		"  0.0000E+00  0.0000E+00  1.0000E+02",
		"",
	}, "\n")
}

func useFakeSolverBinaries(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	t.Setenv(fakeSolversEnv, "1")
	t.Setenv("OBK_GMSH_BIN", exe)
	t.Setenv("OBK_CCX_BIN", exe)
}

func TestFullPipelineRegimesWithFakeSolvers(t *testing.T) {
	useFakeSolverBinaries(t)

	cases := []struct {
		name  string
		edits map[string]string
	}{
		{"static_force_default", map[string]string{"element_order": "linear (C3D4)", "mesh_size": "8"}},
		{"static_pressure_elastic", map[string]string{"load_type": "pressure", "support_type": "elastic (spring)", "result_field": string(ResultMaxPrincipal)}},
		{"static_gravity_neohooke", map[string]string{"load_type": "gravity", "material_model": string(MaterialNeoHooke), "result_field": string(ResultDisplacement)}},
		{"static_centrifugal_temp_e", map[string]string{"load_type": "centrifugal", "young_hot": "170", "hot_temp": "450", "result_field": string(ResultMinPrincipal)}},
		{"static_displacement_contact", map[string]string{"load_type": "displacement", "contact_mode": "contact", "friction": "0.25"}},
		{"static_hydrostatic", map[string]string{"load_type": "hydrostatic", "hydro_gradient": "1e-5", "hydro_surface": "12"}},
		{"frequency_modal", map[string]string{"analysis": string(AnalysisFrequency), "eigenmodes": "4"}},
		{"buckling_factors", map[string]string{"analysis": string(AnalysisBuckling), "eigenmodes": "2"}},
		{"thermomech", map[string]string{"analysis": string(AnalysisThermomech), "delta_t": "80"}},
		{"coupled_transient", map[string]string{"analysis": string(AnalysisCoupledThermal), "transient_time": "5"}},
		{"heat_flux", map[string]string{"analysis": string(AnalysisHeatTransfer), "heat_drive": string(HeatDriveFlux)}},
		{"heat_convection", map[string]string{"analysis": string(AnalysisHeatTransfer), "heat_drive": string(HeatDriveFilm)}},
		{"heat_body", map[string]string{"analysis": string(AnalysisHeatTransfer), "heat_drive": string(HeatDriveBody)}},
		{"heat_radiation", map[string]string{"analysis": string(AnalysisHeatTransfer), "heat_drive": string(HeatDriveRadiation), "cold_temp": "350"}},
		{"em_voltage", map[string]string{"analysis": string(AnalysisElectromagnetic), "em_drive": string(EMVoltage)}},
		{"em_current", map[string]string{"analysis": string(AnalysisElectromagnetic), "em_drive": string(EMCurrent)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newBoxHost()
			e := NewEngine(h)
			for k, v := range tc.edits {
				e.applyPanelEdit(k, v)
			}
			res, err := e.RunStudyOnHost()
			if err != nil {
				t.Fatalf("RunStudyOnHost(%s): %v", tc.name, err)
			}
			if res.Summary() == "" || res.ElementCount != 6 {
				t.Fatalf("unexpected StudyResult: %+v", res)
			}
			if !h.saw(wire.MethodClientGraphicsSet) || !h.saw(wire.MethodClientGraphicsSetLegend) || !h.saw(wire.MethodBrowserSetPane) {
				t.Fatalf("expected flood plot, 2D legend, and browser refresh on %s", tc.name)
			}
		})
	}
}

func TestAnalysisTreeMenuAddAndClearConstraints(t *testing.T) {
	fake := newWorkbenchFakeHost()
	fake.selectedRef = []string{encodeFaceRef("fA")}
	eng := NewEngine(fake)

	eng.handleAnalysisNode("constraints", "menu", "add")
	waitFor(t, func() bool {
		return fake.paneRootStatus(AnalysisBrowserPaneID) == types.BrowserStatusActive
	})

	eng.handleAnalysisNode("constraints", "menu", "clear")
	waitFor(t, func() bool {
		return fake.paneRootStatus(AnalysisBrowserPaneID) == types.BrowserStatusWarning
	})
	_ = filepath.Clean("ok")
}

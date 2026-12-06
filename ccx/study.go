// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// StudyResult summarizes one FEA run. Static studies report stress/displacement; modal
// and buckling studies report their eigenvalues (Modes) with a kind and unit.
type StudyResult struct {
	FrdPath          string
	NodeCount        int
	ElementCount     int
	FieldLabel       string
	FieldPeak        float64
	FieldUnit        string
	MaxDisplacement  float64
	Modes            []float64
	ModeKind         string
	ModeUnit         string
	Scalar           *ScalarFieldResult
	ReactionN        float64
	GraphicsClientID string
}

// ScalarFieldResult is the range of a nodal DOF-11 field (temperature or electric potential).
type ScalarFieldResult struct {
	Label string
	Min   float64
	Max   float64
	Unit  string
}

// Summary renders the one-line status message for the run, formatted for the analysis type.
//
//	msg := res.Summary()
func (r *StudyResult) Summary() string {
	switch {
	case r.Scalar != nil:
		return fmt.Sprintf("CalculiX: %d elements, %s %.4g..%.4g %s",
			r.ElementCount, r.Scalar.Label, r.Scalar.Min, r.Scalar.Max, r.Scalar.Unit)
	case len(r.Modes) > 0:
		return fmt.Sprintf("CalculiX: %d elements, %s: %s", r.ElementCount, r.ModeKind, formatModes(r.Modes, r.ModeUnit))
	default:
		return fmt.Sprintf("CalculiX: %d elements, peak %s %.3g %s, max displacement %.3g mm%s.",
			r.ElementCount, r.FieldLabel, r.FieldPeak, r.FieldUnit, r.MaxDisplacement, r.reactionSuffix())
	}
}

func (r *StudyResult) reactionSuffix() string {
	if r.ReactionN <= 0 {
		return ""
	}
	return fmt.Sprintf(", support reaction %.3g N", r.ReactionN)
}

func formatModes(modes []float64, unit string) string {
	const maxShown = 4
	parts := make([]string, 0, maxShown)
	for i, v := range modes {
		if i >= maxShown {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, fmt.Sprintf("%.4g %s", v, unit))
	}
	return strings.Join(parts, ", ")
}

// RunStudyOnHost runs the end-to-end FEA workflow for the active document: read scoped/selected
// faces, volume-mesh with gmsh, write the CalculiX deck, solve while streaming progress and logs
// to the Solver Monitor, render the Viridis flood plot + 2D ViewportLegend, and refresh badges.
//
//	res, err := eng.RunStudyOnHost()
func (e *Engine) RunStudyOnHost() (*StudyResult, error) {
	e.appendMonitorLog(true, wire.LogLineSpec{Text: "Starting CalculiX study...", Severity: types.SeverityInfo})
	e.updateMonitorProgress(0.1, "Locating solver & selection...")
	res, err := e.executeStudyPipeline()
	if err != nil {
		e.recordStudyFailure(err)
		e.appendMonitorLog(false, wire.LogLineSpec{Text: err.Error(), Severity: types.SeverityError})
		e.updateMonitorProgress(0, "Failed")
		_, _ = e.ShowAnalysisTree()
		return nil, err
	}
	e.finalizeStudySuccess(res)
	return res, nil
}

func (e *Engine) executeStudyPipeline() (*StudyResult, error) {
	bins, err := findSolverBinaries()
	if err != nil {
		return nil, err
	}
	settings, _ := e.study()
	faces, err := e.selectedFaces(settings)
	if err != nil {
		return nil, err
	}
	return e.runStudy(bins, settings, faces)
}

func (e *Engine) finalizeStudySuccess(res *StudyResult) {
	e.recordStudySuccess(res)
	e.updateMonitorProgress(1.0, "Converged")
	e.appendMonitorLog(false, wire.LogLineSpec{Text: res.Summary(), Severity: types.SeverityInfo})
	_, _ = e.PatchInspectorVisibility()
	_, _ = e.ShowAnalysisTree()
}

// runStudy executes the mesh -> bind -> deck -> solve -> render pipeline in a temp directory.
func (e *Engine) runStudy(bins solverBinaries, settings StudySettings, faces []string) (*StudyResult, error) {
	dir, err := os.MkdirTemp("", "ccx-study")
	if err != nil {
		return nil, fmt.Errorf("study workdir: %w", err)
	}
	defer os.RemoveAll(dir)
	e.updateMonitorProgress(0.25, "Meshing solid geometry...")
	mesh, groups, model, err := e.prepareStudy(bins, settings, faces, dir)
	if err != nil {
		return nil, err
	}
	e.appendMonitorLog(false, wire.LogLineSpec{
		Text:     fmt.Sprintf("Generated mesh: %d nodes, %d elements.", len(mesh.Nodes), len(mesh.Elements)),
		Severity: types.SeverityInfo,
	})
	e.updateMonitorProgress(0.55, "Running CalculiX solver...")
	stem, err := e.runDeckWithMonitor(bins, model, dir)
	if err != nil {
		return nil, err
	}
	e.updateMonitorProgress(0.85, "Rendering viewport field & legend...")
	return e.collectResults(stem, settings, mesh, groups, faces, model)
}

func (e *Engine) prepareStudy(bins solverBinaries, settings StudySettings, faces []string, dir string) (*TetMesh, *FaceGroups, *AnalysisModel, error) {
	solids, err := e.scopedSolidBodies(settings, faces)
	if err != nil {
		return nil, nil, nil, err
	}
	mesh, err := e.meshSolidBodies(bins, settings, solids, dir)
	if err != nil {
		return nil, nil, nil, err
	}
	groups, err := e.buildFaceGroups(faces, mesh, solids)
	if err != nil {
		return nil, nil, nil, err
	}
	materials, err := e.resolveBodyMaterials(settings, solids)
	if err != nil {
		return nil, nil, nil, err
	}
	model := buildModel(settings, mesh, groups, faces, materials)
	if err := checkPrerequisites(model); err != nil {
		return nil, nil, nil, err
	}
	return mesh, groups, model, nil
}

func (e *Engine) scopedSolidBodies(settings StudySettings, faces []string) ([]wire.BodyInfo, error) {
	solids, err := e.solidBodies()
	if err != nil {
		return nil, err
	}
	return e.scopeBodies(settings, solids, faces)
}

func (e *Engine) collectResults(stem string, settings StudySettings, mesh *TetMesh, groups *FaceGroups, faces []string, model *AnalysisModel) (*StudyResult, error) {
	switch model.Analysis {
	case AnalysisFrequency, AnalysisBuckling:
		return e.collectModal(stem, settings.DeformScale, mesh, groups, faces, model)
	case AnalysisHeatTransfer:
		return e.collectScalarField(stem, mesh, groups, faces, model, "temperature", "Temperature", "K")
	case AnalysisElectromagnetic:
		return e.collectScalarField(stem, mesh, groups, faces, model, "electric potential", "Electric Potential", "V")
	default:
		return e.collectStatic(stem, settings.DeformScale, mesh, groups, faces, model)
	}
}

func (e *Engine) selectedFaces(settings StudySettings) ([]string, error) {
	sel, err := e.api.Model().Selection()
	if err != nil {
		return nil, fmt.Errorf("read selection: %w", err)
	}
	faces := decodeSelectedFaces(sel.Refs)
	if len(faces) == 0 {
		faces = e.scopedFaceCopy()
	}
	// Merge face reference keys from explicit ConstraintSpecs so FaceGroups binds every
	// constraint's faces even when the user cleared live viewport selection (#62).
	if explicit := constraintFaces(settings.Constraints); len(explicit) > 0 {
		return mergeUniqueStrings(faces, explicit), nil
	}
	if len(settings.Constraints) > 0 {
		return faces, nil
	}
	if min := facesNeeded(settings); len(faces) < min {
		return nil, fmt.Errorf("select at least %d face(s) — the first is fixed%s (selected %d faces of %d entities)",
			min, loadHint(settings.LoadType), len(faces), len(sel.Refs))
	}
	return faces, nil
}

func mergeUniqueStrings(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func facesNeeded(s StudySettings) int {
	switch s.Analysis {
	case AnalysisFrequency, AnalysisThermomech:
		return 1
	case AnalysisHeatTransfer, AnalysisElectromagnetic, AnalysisCoupledThermal:
		return 2
	default:
		return minFaces(s.LoadType)
	}
}

func (e *Engine) resolveBodyMaterials(settings StudySettings, solids []wire.BodyInfo) ([]MaterialProps, error) {
	fallback := settings.material()
	out := make([]MaterialProps, len(solids))
	for i, b := range solids {
		mat, err := e.bodyMaterial(b, fallback)
		if err != nil {
			return nil, err
		}
		out[i] = mat
	}
	return out, nil
}

func (e *Engine) collectStatic(stem string, deformScale float64, mesh *TetMesh, groups *FaceGroups, faces []string, model *AnalysisModel) (*StudyResult, error) {
	res, err := parseFRDFile(stem + ".frd")
	if err != nil {
		return nil, err
	}
	e.cacheResult(mesh, res, model.Material.YieldMPa)
	fieldPeak, label, unit, err := e.renderResult(mesh, res, model.ResultField, deformScale, model.Material.YieldMPa)
	if err != nil {
		return nil, fmt.Errorf("render result: %w", err)
	}
	if err := e.renderConstraints(mesh, groups, faces, model); err != nil {
		return nil, fmt.Errorf("render constraints: %w", err)
	}
	var tempScalar *ScalarFieldResult
	if model.Analysis == AnalysisCoupledThermal && len(res.Temp) > 0 {
		lo, hi := minMaxField(res.Temp)
		tempScalar = &ScalarFieldResult{Label: "temperature", Min: lo, Max: hi, Unit: "K"}
	}
	return &StudyResult{
		FrdPath:          stem + ".frd",
		NodeCount:        len(mesh.Nodes),
		ElementCount:     len(mesh.Elements),
		FieldLabel:       label,
		FieldPeak:        fieldPeak,
		FieldUnit:        unit,
		MaxDisplacement:  peak(dispMagnitude(res)),
		Scalar:           tempScalar,
		ReactionN:        readReaction(stem + ".dat"),
		GraphicsClientID: resultClientID,
	}, nil
}

func readReaction(datPath string) float64 {
	f, err := os.Open(datPath)
	if err != nil {
		return 0
	}
	defer f.Close()
	v, err := parseTotalReaction(f)
	if err != nil {
		return 0
	}
	return reactionMagnitude(v)
}

func (e *Engine) collectModal(stem string, deformScale float64, mesh *TetMesh, groups *FaceGroups, faces []string, model *AnalysisModel) (*StudyResult, error) {
	modes, kind, unit, err := readEigenvalues(stem+".dat", model.Analysis)
	if err != nil {
		return nil, err
	}
	if err := e.renderModeShape(stem+".frd", mesh, deformScale); err != nil {
		return nil, fmt.Errorf("render mode shape: %w", err)
	}
	if err := e.renderConstraints(mesh, groups, faces, model); err != nil {
		return nil, fmt.Errorf("render constraints: %w", err)
	}
	return &StudyResult{
		FrdPath:          stem + ".frd",
		NodeCount:        len(mesh.Nodes),
		ElementCount:     len(mesh.Elements),
		Modes:            modes,
		ModeKind:         kind,
		ModeUnit:         unit,
		GraphicsClientID: resultClientID,
	}, nil
}

func (e *Engine) collectScalarField(stem string, mesh *TetMesh, groups *FaceGroups, faces []string, model *AnalysisModel, label, legendTitle, unit string) (*StudyResult, error) {
	values, err := readScalarFRD(stem + ".frd")
	if err != nil {
		return nil, err
	}
	if err := e.renderScalarField(mesh, values, legendTitle, unit); err != nil {
		return nil, fmt.Errorf("render %s: %w", label, err)
	}
	if err := e.renderConstraints(mesh, groups, faces, model); err != nil {
		return nil, fmt.Errorf("render constraints: %w", err)
	}
	lo, hi := minMaxField(values)
	return &StudyResult{
		FrdPath:          stem + ".frd",
		NodeCount:        len(mesh.Nodes),
		ElementCount:     len(mesh.Elements),
		Scalar:           &ScalarFieldResult{Label: label, Min: lo, Max: hi, Unit: unit},
		GraphicsClientID: resultClientID,
	}, nil
}

func readScalarFRD(frdPath string) (map[int]float64, error) {
	f, err := os.Open(frdPath)
	if err != nil {
		return nil, fmt.Errorf("open frd: %w", err)
	}
	defer f.Close()
	return parseNodalTemperatures(f)
}

func readEigenvalues(datPath string, a AnalysisType) ([]float64, string, string, error) {
	f, err := os.Open(datPath)
	if err != nil {
		return nil, "", "", fmt.Errorf("open dat: %w", err)
	}
	defer f.Close()
	if a == AnalysisBuckling {
		factors, err := parseBucklingFactors(f)
		return factors, "buckling factors", "x load", err
	}
	freqs, err := parseEigenFrequencies(f)
	return freqs, "natural frequencies", "Hz", err
}

func (e *Engine) runDeckWithMonitor(bins solverBinaries, model *AnalysisModel, dir string) (string, error) {
	return runDeckCapturingOutputCtx(e.context(), bins, model, dir, e.streamCcxLine)
}

func runDeck(bins solverBinaries, model *AnalysisModel, dir string) (string, error) {
	return runDeckCapturingOutputCtx(context.Background(), bins, model, dir, nil)
}

func runDeckCapturingOutputCtx(ctx context.Context, bins solverBinaries, model *AnalysisModel, dir string, onLine func(string)) (string, error) {
	stem := filepath.Join(dir, "study")
	if err := writeFile(stem+".inp", func(f *os.File) error { return WriteDeck(f, model) }); err != nil {
		return "", err
	}
	output, runErr := runCcxCtx(ctx, bins.ccx, stem, onLine)
	if diag := scrapeCcxErrors(output); diag != "" {
		return "", fmt.Errorf("CalculiX: %s", diag)
	}
	if runErr != nil {
		return "", fmt.Errorf("CalculiX solve failed: %w\n%s", runErr, lastLines(output, 8))
	}
	if err := checkCcxConvergence(stem, model); err != nil {
		return "", err
	}
	if fi, err := os.Stat(stem + ".frd"); err != nil || fi.Size() == 0 {
		return "", fmt.Errorf("CalculiX produced no results; solver output:\n%s", lastLines(output, 8))
	}
	return stem, nil
}

func solveStudyDeck(bins solverBinaries, model *AnalysisModel, dir string) (*ResultField, error) {
	stem, err := runDeck(bins, model, dir)
	if err != nil {
		return nil, err
	}
	return parseFRDFile(stem + ".frd")
}

func parseFRDFile(path string) (*ResultField, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open frd: %w", err)
	}
	defer f.Close()
	return parseFRD(f)
}

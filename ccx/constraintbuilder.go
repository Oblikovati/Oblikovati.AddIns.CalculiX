// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "fmt"

// builderKinds lists the face-based constraint types the panel builder can add. Whole-body loads
// (gravity, centrifugal) have no face selection and stay on the global load-type path.
func builderKinds() []ConstraintKind {
	return []ConstraintKind{
		KindFixed, KindRoller, KindSymmetry, KindElasticSupport,
		KindForce, KindPressure, KindHydrostatic, KindDisplacement,
	}
}

// builderKindOrDefault treats the unset builder kind as a fixed support.
func builderKindOrDefault(k ConstraintKind) ConstraintKind {
	if k == "" {
		return KindFixed
	}
	return k
}

// newConstraintSpec builds a constraint spec of the given kind over the selected faces, taking its
// parameters from the matching flat builder fields.
func newConstraintSpec(kind ConstraintKind, name string, faces []string, s StudySettings) ConstraintSpec {
	switch builderKindOrDefault(kind) {
	case KindRoller:
		return RollerSpec{Name: name, Faces: faces}
	case KindSymmetry:
		return SymmetrySpec{Name: name, Faces: faces}
	case KindElasticSupport:
		return ElasticSupportSpec{Name: name, Faces: faces, StiffnessTotal: s.SpringStiffMM}
	case KindForce:
		return ForceSpec{Name: name, Faces: faces, Dir: [3]float64{0, 0, -1}, TotalN: s.LoadN}
	case KindPressure:
		return PressureSpec{Name: name, Faces: faces, MPa: s.PressureMPa}
	case KindHydrostatic:
		return HydrostaticSpec{Name: name, Faces: faces, GradientMPa: s.HydroGradientMPaMM, SurfaceZ: s.HydroSurfaceZ}
	case KindDisplacement:
		return DisplacementSpec{Name: name, Faces: faces, DOF: 3, Value: s.DisplacementMM}
	default:
		return FixedSpec{Name: name, Faces: faces}
	}
}

// addConstraintFromSelection snapshots the current host face selection (or scoped reference-list
// faces) and builder parameters into a new constraint on the aggregate, refreshing the inspector
// and browser tree.
func (e *Engine) addConstraintFromSelection() {
	faces, ok := e.resolveBuilderFaces()
	if !ok {
		return
	}
	kind, count := e.insertConstraint(faces)
	_, _ = e.ShowPanel()
	_, _ = e.ShowAnalysisTree()
	e.reportStatus(fmt.Sprintf("CalculiX: added a %s constraint on %d face(s); %d total.",
		builderKindOrDefault(kind), len(faces), count))
}

func (e *Engine) resolveBuilderFaces() ([]string, bool) {
	sel, err := e.api.Model().Selection()
	if err != nil {
		e.reportStatus("CalculiX: could not read the selection — " + err.Error())
		return nil, false
	}
	faces := decodeSelectedFaces(sel.Refs)
	if len(faces) == 0 {
		faces = e.scopedFaceCopy()
	}
	if len(faces) == 0 {
		e.reportStatus("CalculiX: select a face of the part, then Add from selection.")
		return nil, false
	}
	return faces, true
}

func (e *Engine) insertConstraint(faces []string) (ConstraintKind, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	settings, _ := projectAnalysis(e.analysis)
	name := fmt.Sprintf("C%d", len(e.analysis.Constraints()))
	obj := e.analysis.AddConstraint(name, objectForKind(e.builderKind, faces, settings))
	e.markStudyDirtyLocked()
	return ConstraintKind(obj.Kind), len(e.analysis.Constraints())
}

// clearConstraints empties the explicit constraint list on the aggregate and refreshes UI surfaces.
func (e *Engine) clearConstraints() {
	e.mu.Lock()
	e.analysis.ClearConstraints()
	e.markStudyDirtyLocked()
	e.mu.Unlock()
	_, _ = e.ShowPanel()
	_, _ = e.ShowAnalysisTree()
	e.reportStatus("CalculiX: cleared all added constraints.")
}

func (e *Engine) scopedFaceCopy() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.scopedFaces...)
}

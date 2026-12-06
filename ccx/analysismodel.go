// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"reflect"
)

// MaterialProps is a material resolved into the CalculiX unit convention (mm, t, s →
// N, MPa). The deck writer emits these verbatim, so all unit conversion from the host's
// material data happens once, upstream (see units.go).
type MaterialProps struct {
	Name                 string             // *MATERIAL name
	YoungMPa             float64            // *ELASTIC Young's modulus (MPa = N/mm^2)
	Poisson              float64            // *ELASTIC Poisson's ratio
	DensityTonneMM3      float64            // *DENSITY (t/mm^3); only emitted when a body load needs it
	ExpansionPerK        float64            // *EXPANSION thermal coefficient (1/K); used by thermal stress
	ExpansionRefK        float64            // *EXPANSION, ZERO=<ref> reference temperature (K); 0 ⇒ ZERO=0.
	Conductivity         float64            // *CONDUCTIVITY (consistent units); used by heat transfer
	ElectricalSigma      float64            // electrical conductivity (S/mm); used by electric conduction
	RelativePermittivity float64            // relative permittivity ε_r (dimensionless); used by electrostatics (#69)
	SpecificHeat         float64            // *SPECIFIC HEAT (mJ/(t·K)); used by transient thermal analysis
	YieldMPa             float64            // *PLASTIC yield stress (MPa); 0 ⇒ purely linear-elastic, no plasticity
	PlasticCurve         [][2]float64       // optional multi-point *PLASTIC (stressMPa, plasticStrain) curve (#70)
	Ortho                *OrthoElastic      // orthotropic elastic constants; nil ⇒ isotropic (Young/Poisson)
	Hyper                *NeoHooke          // Neo-Hookean hyperelastic material; nil ⇒ linear elastic
	ElasticTable         []ElasticTempPoint // temperature-dependent isotropic elasticity; empty ⇒ constant Young/Poisson
}

// NeoHooke is a compressible Neo-Hookean hyperelastic material in the CalculiX *HYPERELASTIC,
// NEO HOOKE form: strain energy U = C10·(Ī1 − 3) + (1/D1)·(J − 1)², where C10 = μ/2 is half the
// small-strain shear modulus and D1 = 2/K sets the compressibility (K the bulk modulus). It is
// the simplest rubber-elasticity model and is solved in a large-deformation (NLGEOM) step.
type NeoHooke struct {
	C10 float64 // MPa; C10 = μ/2
	D1  float64 // 1/MPa; D1 = 2/K (0 ⇒ incompressible, which CalculiX rejects — use a small value)
}

// ElasticTempPoint is one temperature row of a temperature-dependent *ELASTIC table: the Young's
// modulus and Poisson's ratio that hold at TempK. CalculiX interpolates between rows by each
// element's temperature, so a heated part softens (or stiffens) as its real material does.
type ElasticTempPoint struct {
	YoungMPa float64
	Poisson  float64
	TempK    float64
}

// OrthoElastic holds the nine engineering constants of an orthotropic material, in CalculiX
// units (E, G in MPa), emitted as *ELASTIC, TYPE=ENGINEERING CONSTANTS. The material axes are
// the global axes (1=x, 2=y, 3=z).
type OrthoElastic struct {
	E1MPa, E2MPa, E3MPa    float64
	Nu12, Nu13, Nu23       float64
	G12MPa, G13MPa, G23MPa float64
	Alpha1, Alpha2, Alpha3 float64 // optional orthotropic thermal expansion coefficients (1/K)
}

// TransientStep parameterizes a time-dependent step: the initial time increment and the
// total step time (the CalculiX "tinc, tper" data line). A nil TransientStep means the step
// is steady-state.
type TransientStep struct {
	IncrementS float64 // initial time increment (s)
	TotalS     float64 // total step time (s)
}

// TemperatureBC prescribes a fixed temperature on a node set (the temperature degree of
// freedom 11) for a heat-transfer analysis.
type TemperatureBC struct {
	Name  string
	Nodes []int
	TempK float64
}

// HeatFlux applies a surface heat flux to a set of element-faces (*DFLUX Sn) for a
// heat-transfer analysis.
type HeatFlux struct {
	Name  string
	Faces []ElemFace
	Flux  float64
}

// FilmBC applies convective film heat exchange to a set of element-faces (*FILM Fn) for a
// heat-transfer analysis: each face exchanges q = Coeff·(T − SinkTempK) with the ambient.
type FilmBC struct {
	Name      string
	Faces     []ElemFace
	Coeff     float64 // film coefficient h
	SinkTempK float64 // ambient/sink temperature
}

// BodyHeat applies a uniform volumetric internal heat generation over the whole body via a
// *DLOAD BF card (power per unit volume) — internal heating like resistive or nuclear heating.
type BodyHeat struct {
	Rate float64 // volumetric generation (consistent units)
}

// RadiationBC applies radiative heat exchange to a set of element-faces (*RADIATE Rn) for a
// heat-transfer analysis: each face radiates q = ε·σ·(T⁴ − AmbientK⁴) to the surroundings.
type RadiationBC struct {
	Name       string
	Faces      []ElemFace
	Emissivity float64 // surface emissivity (0..1)
	AmbientK   float64 // ambient temperature (K); -1.0 for closed cavity (#70)
	CavityName string  // optional CAVITY=<name> for cavity radiation (emits RnCR, #70)
}

// ThermalLoad applies a uniform temperature change over the whole body for an uncoupled
// thermal-stress analysis: a *TEMPERATURE field in the step, relative to a stress-free
// reference of zero, producing thermal expansion against the material's *EXPANSION.
type ThermalLoad struct {
	DeltaK float64 // temperature change from the stress-free state (K)
}

// CoordTransform defines a CalculiX *TRANSFORM local coordinate system on a node set:
// TYPE=R uses PointA as local X and PointB in the local XY plane; TYPE=C uses PointA→PointB
// as the cylindrical axis (#61).
type CoordTransform struct {
	Type   string     // "R" (rectangular) or "C" (cylindrical)
	PointA [3]float64 // local X axis (R) or axis point A (C)
	PointB [3]float64 // vector in local XY plane (R) or axis point B (C)
}

// FixedConstraint pins a node set against translation. DOFLow..DOFHigh are CalculiX
// degree-of-freedom indices (1..3 for the translations of a solid C3D element). When
// Transform is non-nil, *TRANSFORM is emitted on the node set so DOFLow..DOFHigh act in
// the local coordinate system (#61).
type FixedConstraint struct {
	Name      string          // node-set name
	Nodes     []int           // node ids
	DOFLow    int             // first constrained DOF (1)
	DOFHigh   int             // last constrained DOF (3 for a solid)
	Transform *CoordTransform // optional local coordinate transform (*TRANSFORM)
}

// SpringSupport rests a support face on a grounded elastic foundation: every node of the face is
// tied to ground by a linear spring in each global direction (*SPRING / SPRING1 elements), so the
// face is held against rigid-body motion yet free to settle under load — the elastic-support
// boundary condition. The per-node-per-direction stiffness is the total face stiffness shared
// equally over the nodes, so the whole face's stiffness in any direction is StiffnessTotal.
type SpringSupport struct {
	Name           string
	Nodes          []int
	NodeWeights    map[int]float64 // optional normalized tributary weights (sum = 1); nil ⇒ uniform (#60)
	DOFs           []int           // constrained global DOFs (default [1,2,3])
	StiffnessTotal float64         // total support stiffness (N/mm) in each constrained direction
	FirstElem      int             // first free element id for the generated SPRING1 elements
}

// DisplacementBC enforces a prescribed displacement on a node set: a non-zero *BOUNDARY on a
// single translational DOF, moving the face a set distance (vs a force, which sets the load).
type DisplacementBC struct {
	Name  string  // node-set name
	Nodes []int   // node ids
	DOF   int     // constrained translational DOF (1..3)
	Value float64 // enforced displacement (mm)
}

// ForceLoad applies a total force along Dir, distributed equally as nodal loads over its
// node set (the standard CalculiX *CLOAD idiom for a face load on solid elements).
type ForceLoad struct {
	Name        string          // label (diagnostic)
	Nodes       []int           // node ids the load is spread over
	NodeWeights map[int]float64 // optional normalized tributary/shape weights (sum = 1); nil ⇒ uniform (#60)
	Dir         [3]float64      // direction (normalized by forceWriter)
	TotalN      float64         // total force magnitude (N)
}

// PressureLoad applies pressure (MPa) normal to a set of element-faces via a *DLOAD Pn card.
// Positive pressure pushes into the face (the CalculiX sign convention). The pressure is uniform
// (MPa) unless PerFaceMPa is set parallel to Faces — used by a depth-varying hydrostatic load,
// where each face carries the pressure at its own depth.
type PressureLoad struct {
	Name       string     // label (diagnostic)
	Faces      []ElemFace // element-faces the pressure acts on
	MPa        float64    // uniform pressure magnitude (N/mm^2); ignored when PerFaceMPa is set
	PerFaceMPa []float64  // per-face pressure (N/mm^2), parallel to Faces; nil ⇒ uniform MPa
}

// GravityLoad applies a body force (gravitational acceleration) over the whole model via a
// *DLOAD GRAV card; it requires *DENSITY on the material.
type GravityLoad struct {
	Accel float64    // acceleration magnitude (mm/s^2)
	Dir   [3]float64 // unit direction (e.g. {0,0,-1} for downward)
}

// CentrifugalLoad applies the body force of rotation about an axis via a *DLOAD CENTRIF card:
// each element feels ρ·ω²·r outward from the axis. It requires *DENSITY on the material.
type CentrifugalLoad struct {
	Omega2    float64    // angular velocity squared (rad/s)^2
	AxisPoint [3]float64 // a point on the rotation axis (mm)
	AxisDir   [3]float64 // axis direction (unit)
}

// MaterialSection assigns one material to an element set — a *SOLID SECTION over an *ELSET.
// A single-material study has one section over every element; a multi-body study has one per
// body (its element ids), so a part of mixed materials writes one *MATERIAL + *SOLID SECTION
// per distinct material (CalculiX's per-material ELSET idiom).
type MaterialSection struct {
	ElsetName   string               // *ELSET / *SOLID SECTION set name (e.g. "Eb0")
	Material    MaterialProps        // the material assigned to this set
	ElementIDs  []int                // ids of the elements in the set
	Orientation *MaterialOrientation // optional local *ORIENTATION for orthotropic sections (#70)
}

// AnalysisModel is one fully-resolved study ready to be written as a CalculiX deck: the
// solid mesh, the material(s), and the loads/boundary conditions, in CalculiX units.
type AnalysisModel struct {
	Analysis         AnalysisType
	Mesh             *TetMesh
	Material         MaterialProps     // the (first/only) material; see Sections for multi-material
	Sections         []MaterialSection // per-body material sections; empty ⇒ single Material over all elements
	Fixed            []FixedConstraint
	Springs          []SpringSupport // elastic-support faces (grounded *SPRING foundation)
	Displacements    []DisplacementBC
	Forces           []ForceLoad
	Pressures        []PressureLoad
	Gravity          *GravityLoad
	Centrifugal      *CentrifugalLoad
	Thermal          *ThermalLoad
	Temperatures     []TemperatureBC       // prescribed temperatures (heat transfer)
	HeatFluxes       []HeatFlux            // surface heat fluxes (heat transfer)
	Films            []FilmBC              // convective film exchanges (heat transfer)
	BodyHeat         *BodyHeat             // volumetric internal heat generation (heat transfer)
	Radiations       []RadiationBC         // radiative face exchanges (heat transfer)
	EigenmodeCount   int                   // number of modes/factors for *FREQUENCY / *BUCKLE
	ResultField      ResultFieldKind       // which scalar field a stress result is coloured by
	Ties             []TieConstraint       // bonded interfaces between touching bodies (*TIE)
	Contacts         []ContactPair         // unilateral contact interfaces between touching bodies (*CONTACT PAIR)
	InitialTempK     float64               // reference/initial temperature (*INITIAL CONDITIONS); 0 = default
	Transient        *TransientStep        // time stepping for transient thermal/coupled study; nil = steady state
	NLGEOM           bool                  // explicit geometrically nonlinear step flag (*STEP, NLGEOM)
	MaxIncrements    int                   // optional *STEP, INC=<n> cap (0 ⇒ CalculiX default)
	Electrostatic    bool                  // true ⇒ dielectric electrostatics (ε₀·εᵣ) instead of conduction (#69)
	UncoupledThermal bool                  // true ⇒ *UNCOUPLED TEMPERATURE-DISPLACEMENT (#70)
	SolverName       string                // optional SOLVER=<PASTIX|SPOOLES|ITERATIVE SCALING> (#70)
	DirectStep       bool                  // optional DIRECT incrementation on *STATIC/*HEAT TRANSFER (#70)
	FreqLowHz        float64               // optional lower frequency bound (Hz) on *FREQUENCY (#70)
	FreqHighHz       float64               // optional upper frequency bound (Hz) on *FREQUENCY (#70)
	ConcentratedFlux []ConcentratedFlux    // *CFLUX concentrated DOF-11 sources (#69, #70)
	RigidBodies      []RigidBodyConstraint // *RIGID BODY constraints for moments/torques (#70)
	Amplitudes       []AmplitudeCurve      // *AMPLITUDE time curves (#70)
	SectionPrints    []SectionPrint        // *SECTION PRINT resultant outputs (#70)
}

// sections returns the model's material sections, deriving a single section over every
// element from Material when none are set explicitly, and disambiguating colliding
// sanitized material names that carry distinct properties (#56).
func (m *AnalysisModel) sections() []MaterialSection {
	if len(m.Sections) > 0 {
		return disambiguateSectionMaterials(m.Sections)
	}
	var ids []int
	if m.Mesh != nil {
		ids = make([]int, len(m.Mesh.Elements))
		for i, e := range m.Mesh.Elements {
			ids[i] = e.ID
		}
	}
	return []MaterialSection{{ElsetName: allElementsSet, Material: m.Material, ElementIDs: ids}}
}

// disambiguateSectionMaterials ensures that two sections with the same sanitized material
// name but different physical properties receive distinct *MATERIAL names (e.g. Steel_2).
func disambiguateSectionMaterials(in []MaterialSection) []MaterialSection {
	out := make([]MaterialSection, len(in))
	assigned := map[string]MaterialProps{}
	for i, sec := range in {
		out[i] = sec
		base := sec.Material.Name
		if prev, exists := assigned[base]; !exists || materialsEqual(prev, sec.Material) {
			assigned[base] = sec.Material
			continue
		}
		out[i].Material.Name = uniqueMaterialName(base, sec.Material, assigned)
		assigned[out[i].Material.Name] = out[i].Material
	}
	return out
}

func uniqueMaterialName(base string, mat MaterialProps, assigned map[string]MaterialProps) string {
	for idx := 2; ; idx++ {
		cand := fmt.Sprintf("%s_%d", base, idx)
		if prev, exists := assigned[cand]; !exists || materialsEqual(prev, mat) {
			return cand
		}
	}
}

func materialsEqual(a, b MaterialProps) bool {
	a.Name, b.Name = "", ""
	return reflect.DeepEqual(a, b)
}

// distinctMaterials returns the model's materials deduplicated by name, preserving first
// occurrence order, so a part with several bodies sharing a material writes one *MATERIAL.
func (m *AnalysisModel) distinctMaterials() []MaterialProps {
	seen := map[string]bool{}
	var out []MaterialProps
	for _, s := range m.sections() {
		if !seen[s.Material.Name] {
			seen[s.Material.Name] = true
			out = append(out, s.Material)
		}
	}
	return out
}

// hasContact reports whether the model carries any unilateral contact pair. Contact is a
// nonlinear boundary condition, so its presence forces an incremented *STATIC solve.
func (m *AnalysisModel) hasContact() bool { return len(m.Contacts) > 0 }

// maxYoungMPa returns the stiffest material's effective Young's modulus (including
// orthotropic, temperature-table, and Neo-Hookean materials, #56), used to scale penalty
// contact stiffness off the model's real stiffness rather than a hard-coded constant.
func (m *AnalysisModel) maxYoungMPa() float64 {
	var best float64
	for _, mat := range m.distinctMaterials() {
		if e := effectiveYoungMPa(mat); e > best {
			best = e
		}
	}
	return best
}

func effectiveYoungMPa(mat MaterialProps) float64 {
	best := mat.YoungMPa
	if mat.Ortho != nil {
		for _, e := range []float64{mat.Ortho.E1MPa, mat.Ortho.E2MPa, mat.Ortho.E3MPa} {
			if e > best {
				best = e
			}
		}
	}
	for _, p := range mat.ElasticTable {
		if p.YoungMPa > best {
			best = p.YoungMPa
		}
	}
	if mat.Hyper != nil && 6*mat.Hyper.C10 > best {
		best = 6 * mat.Hyper.C10 // small-strain E ≈ 3μ = 6·C10
	}
	return best
}

// needsDensity reports whether *DENSITY must be written. A gravity body load needs it for
// the body force; a frequency analysis needs it for the mass matrix. A static stress study
// with only surface loads, and a buckling analysis (a static eigenproblem), do not.
func (m *AnalysisModel) needsDensity() bool {
	return m.Gravity != nil || m.Centrifugal != nil || m.Analysis == AnalysisFrequency || m.isTransient()
}

// isTransient reports whether the model solves a time-dependent step, which needs the
// density and specific heat for the transient heat-capacity term.
func (m *AnalysisModel) isTransient() bool { return m.Transient != nil }

// isCoupledThermal reports whether the analysis solves temperature and displacement together.
func (m *AnalysisModel) isCoupledThermal() bool { return m.Analysis == AnalysisCoupledThermal }

// needsExpansion reports whether *EXPANSION must be written: an uncoupled thermal-stress load
// or a coupled thermomechanical study both produce thermal strain against it.
func (m *AnalysisModel) needsExpansion() bool { return m.Thermal != nil || m.isCoupledThermal() }

// hasPlasticity reports whether any material has a yield stress, so the deck writes *PLASTIC
// and the step solves the resulting material nonlinearity incrementally.
func (m *AnalysisModel) hasPlasticity() bool {
	if !needsElastic(m.Analysis) {
		return false
	}
	for _, mat := range m.distinctMaterials() {
		if mat.YieldMPa > 0 || len(mat.PlasticCurve) > 0 {
			return true
		}
	}
	return false
}

// hasHyperelastic reports whether any material is hyperelastic, which makes the step a
// large-deformation (NLGEOM) nonlinear solve.
func (m *AnalysisModel) hasHyperelastic() bool {
	if !needsElastic(m.Analysis) {
		return false
	}
	for _, mat := range m.distinctMaterials() {
		if mat.Hyper != nil {
			return true
		}
	}
	return false
}

// loadDirection returns the model's load direction for the visual aids, defaulting to -Z.
func loadDirection(m *AnalysisModel) [3]float64 {
	switch {
	case len(m.Forces) > 0:
		return m.Forces[0].Dir
	case m.Gravity != nil:
		return m.Gravity.Dir
	default:
		return [3]float64{0, 0, -1}
	}
}

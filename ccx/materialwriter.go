// SPDX-License-Identifier: GPL-2.0-only

package ccx

// writeMaterials emits one *MATERIAL block per distinct material the model uses (a uniform
// study writes one; a multi-body part writes one per material). Each block includes only the
// properties the analysis needs: elastic constants for the mechanical analyses, density for a
// body load or modal study, expansion for thermal stress, and conductivity for heat transfer
// or the electrostatic analogy. Unneeded properties are omitted to avoid unused-property
// notes from the solver.
func writeMaterials(d *deckBuf, m *AnalysisModel) {
	for _, mat := range m.distinctMaterials() {
		writeMaterialBlock(d, mat, m)
	}
}

// writeMaterialBlock emits one *MATERIAL and the property cards the analysis requires:
// elastic constants (mechanical analyses), density (body load / modal / transient), expansion
// (thermal stress and coupled), conductivity (heat / electrostatic / coupled), and specific
// heat (transient coupled, for the heat-capacity term).
func writeMaterialBlock(d *deckBuf, mat MaterialProps, m *AnalysisModel) {
	d.line("*MATERIAL, NAME=%s", mat.Name)
	if needsElastic(m.Analysis) {
		writeElastic(d, mat)
		// *PLASTIC is only valid after isotropic *ELASTIC; never emit it after
		// *HYPERELASTIC or orthotropic *ELASTIC, TYPE=ENGINEERING CONSTANTS (#56).
		if m.hasPlasticity() && mat.YieldMPa > 0 && mat.Hyper == nil && mat.Ortho == nil {
			d.line("*PLASTIC")
			d.line("%.13g, 0.", mat.YieldMPa)
		}
	}
	if m.needsDensity() {
		d.line("*DENSITY")
		d.line("%.13g", mat.DensityTonneMM3)
	}
	if m.needsExpansion() {
		writeExpansion(d, mat)
	}
	if cond, ok := conductivityForMaterial(mat, m.Analysis); ok {
		d.line("*CONDUCTIVITY")
		d.line("%.13g", cond)
	}
	if m.isTransient() {
		d.line("*SPECIFIC HEAT")
		d.line("%.13g", mat.SpecificHeat)
	}
}

func writeExpansion(d *deckBuf, mat MaterialProps) {
	if o := mat.Ortho; o != nil && (o.Alpha1 != 0 || o.Alpha2 != 0 || o.Alpha3 != 0) {
		d.line("*EXPANSION, TYPE=ORTHO, ZERO=%.13g", mat.ExpansionRefK)
		d.line("%.13g, %.13g, %.13g", o.Alpha1, o.Alpha2, o.Alpha3)
		return
	}
	if mat.ExpansionRefK == 0 {
		d.line("*EXPANSION, ZERO=0.")
	} else {
		d.line("*EXPANSION, ZERO=%.13g", mat.ExpansionRefK)
	}
	d.line("%.13g", mat.ExpansionPerK)
}

// writeElastic emits the elastic constitutive card: an isotropic *ELASTIC (Young + Poisson),
// or *ELASTIC, TYPE=ENGINEERING CONSTANTS with the nine orthotropic constants (CalculiX caps a
// data line at eight values, so G23 spills to a second line).
func writeElastic(d *deckBuf, mat MaterialProps) {
	if h := mat.Hyper; h != nil {
		d.line("*HYPERELASTIC, NEO HOOKE")
		d.line("%.13g, %.13g", h.C10, h.D1)
		return
	}
	if len(mat.ElasticTable) > 0 {
		d.line("*ELASTIC")
		for _, p := range mat.ElasticTable {
			d.line("%.13g, %.13g, %.13g", p.YoungMPa, p.Poisson, p.TempK)
		}
		return
	}
	if o := mat.Ortho; o != nil {
		d.line("*ELASTIC, TYPE=ENGINEERING CONSTANTS")
		d.line("%.13g, %.13g, %.13g, %.13g, %.13g, %.13g, %.13g, %.13g",
			o.E1MPa, o.E2MPa, o.E3MPa, o.Nu12, o.Nu13, o.Nu23, o.G12MPa, o.G13MPa)
		d.line("%.13g", o.G23MPa)
		return
	}
	d.line("*ELASTIC")
	d.line("%.13g, %.13g", mat.YoungMPa, mat.Poisson)
}

// needsElastic reports whether the analysis solves a mechanical (displacement) field that
// requires elastic constants. The two field-only analyses — heat transfer and its
// electrostatic analogy — do not.
func needsElastic(a AnalysisType) bool {
	return a != AnalysisHeatTransfer && a != AnalysisElectromagnetic
}

// conductivityForMaterial returns the *CONDUCTIVITY coefficient for the analyses that need
// one: the thermal conductivity for heat transfer, the electrical conductivity for the
// electrostatic analogy. The boolean is false for analyses that write no conductivity.
func conductivityForMaterial(mat MaterialProps, a AnalysisType) (float64, bool) {
	switch a {
	case AnalysisHeatTransfer, AnalysisCoupledThermal:
		return mat.Conductivity, true
	case AnalysisElectromagnetic:
		return mat.ElectricalSigma, true
	default:
		return 0, false
	}
}

// writeSolidSections assigns each material section to its element set — one *SOLID SECTION
// per body (or the single Eall set of a uniform study).
func writeSolidSections(d *deckBuf, sections []MaterialSection) {
	for _, sec := range sections {
		d.line("*SOLID SECTION, ELSET=%s, MATERIAL=%s", sec.ElsetName, sec.Material.Name)
	}
}

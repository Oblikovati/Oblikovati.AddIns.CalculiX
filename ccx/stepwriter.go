// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "strings"

// writeStepBegin opens the analysis step with the procedure card for the analysis type:
// *STATIC for stress, *FREQUENCY for modal, *BUCKLE for buckling (the latter two take an
// eigenmode/factor count), *HEAT TRANSFER for heat/electrostatic, and
// *COUPLED TEMPERATURE-DISPLACEMENT for a coupled thermomechanical study (steady-state, or
// transient with a "tinc, tper" time line). Unsupported types fall back to a static solve.
func writeStepBegin(d *deckBuf, m *AnalysisModel) {
	d.line("%s", stepHeaderLine(m))
	switch m.Analysis {
	case AnalysisFrequency:
		writeFrequencyProcedure(d, m)
	case AnalysisBuckling:
		d.line("*BUCKLE")
		d.line("%d", m.EigenmodeCount)
	case AnalysisHeatTransfer:
		writeHeatProcedure(d, m)
	case AnalysisElectromagnetic:
		d.line("*HEAT TRANSFER, STEADY STATE")
	case AnalysisCoupledThermal:
		writeCoupledProcedure(d, m)
	default:
		writeStaticProcedure(d, m)
	}
}

func writeFrequencyProcedure(d *deckBuf, m *AnalysisModel) {
	d.line("%s", withSolverParam("*FREQUENCY", m.SolverName))
	if m.FreqLowHz > 0 || m.FreqHighHz > 0 {
		d.line("%d, %.13g, %.13g", m.EigenmodeCount, m.FreqLowHz, m.FreqHighHz)
		return
	}
	d.line("%d", m.EigenmodeCount)
}

func writeHeatProcedure(d *deckBuf, m *AnalysisModel) {
	if m.Transient == nil {
		d.line("%s", withSolverParam("*HEAT TRANSFER, STEADY STATE", m.SolverName))
		return
	}
	card := withSolverParam("*HEAT TRANSFER", m.SolverName)
	if m.DirectStep {
		card += ", DIRECT"
	}
	d.line("%s", card)
	d.line("%.13g, %.13g", m.Transient.IncrementS, m.Transient.TotalS)
}

func withSolverParam(card, solver string) string {
	if solver == "" {
		return card
	}
	return card + ", SOLVER=" + solver
}

// stepHeaderLine builds the *STEP card. NLGEOM is restricted to static/thermomech/coupled
// steps (never emitted on *FREQUENCY or *BUCKLE, #56); INC= is added when MaxIncrements > 0.
func stepHeaderLine(m *AnalysisModel) string {
	parts := []string{"*STEP"}
	if supportsNLGEOM(m.Analysis) && (m.NLGEOM || m.hasHyperelastic()) {
		parts = append(parts, "NLGEOM")
	}
	if m.MaxIncrements > 0 {
		parts = append(parts, strings.TrimSpace(formatIncParam(m.MaxIncrements)))
	}
	return strings.Join(parts, ", ")
}

func supportsNLGEOM(a AnalysisType) bool {
	return a != AnalysisFrequency && a != AnalysisBuckling &&
		a != AnalysisHeatTransfer && a != AnalysisElectromagnetic
}

func formatIncParam(n int) string {
	const prefix = "INC="
	if n <= 0 {
		return ""
	}
	// Avoid importing strconv solely for one int formatting.
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return prefix + string(digits[i:])
}

// writeStaticProcedure emits the *STATIC card, adding a time-increment data line when the step
// is nonlinear — either contact or an elastic-plastic material. CalculiX then ramps the load
// over increments (tinc, tper) so the Newton iteration converges through contact closure or
// past yield, rather than applying it in one shot; a purely linear study omits it (one
// increment, as before).
func writeStaticProcedure(d *deckBuf, m *AnalysisModel) {
	card := withSolverParam("*STATIC", m.SolverName)
	if m.DirectStep {
		card += ", DIRECT"
	}
	d.line("%s", card)
	if m.hasContact() || m.hasPlasticity() || m.hasHyperelastic() {
		d.line("0.1, 1.0")
	}
}

// writeCoupledProcedure emits the coupled or uncoupled temperature-displacement procedure card (#70).
func writeCoupledProcedure(d *deckBuf, m *AnalysisModel) {
	base := "*COUPLED TEMPERATURE-DISPLACEMENT"
	if m.UncoupledThermal {
		base = "*UNCOUPLED TEMPERATURE-DISPLACEMENT"
	}
	if m.Transient == nil {
		d.line("%s", withSolverParam(base+", STEADY STATE", m.SolverName))
		return
	}
	card := withSolverParam(base, m.SolverName)
	if m.DirectStep {
		card += ", DIRECT"
	}
	d.line("%s", card)
	d.line("%.13g, %.13g", m.Transient.IncrementS, m.Transient.TotalS)
}

// writeStepOutput requests the result fields the add-in reads back: nodal temperature (NT)
// for the field-only analyses, nodal displacement (U) plus element stress (S) for the
// mechanical analyses, and all three for a coupled thermomechanical study (which produces a
// temperature field and a thermal-stress field together).
func writeStepOutput(d *deckBuf, m *AnalysisModel) {
	a := m.Analysis
	if a == AnalysisHeatTransfer || a == AnalysisElectromagnetic {
		// NT is nodal DOF-11 (temperature / electric potential); HFL is heat / current flux.
		d.line("*NODE FILE")
		d.line("NT")
		d.line("*EL FILE")
		d.line("HFL")
		return
	}
	d.line("*NODE FILE")
	if a == AnalysisCoupledThermal {
		d.line("U, NT")
	} else {
		d.line("U")
	}
	if a != AnalysisFrequency && a != AnalysisBuckling {
		d.line("*EL FILE")
		d.line("%s", elFileFields(m))
	}
	writeReactionPrint(d, m)
}

func elFileFields(m *AnalysisModel) string {
	fields := []string{"S", "E"}
	if m.hasPlasticity() {
		fields = append(fields, "PEEQ")
	}
	if m.Analysis == AnalysisCoupledThermal {
		fields = append(fields, "HFL")
	}
	return strings.Join(fields, ", ")
}

// writeReactionPrint requests the total reaction force over every fixed or prescribed-
// displacement support so the add-in can read equilibrium reactions from .dat (#57).
func writeReactionPrint(d *deckBuf, m *AnalysisModel) {
	if !reportsReaction(m.Analysis) {
		return
	}
	seen := map[string]bool{}
	for _, f := range m.Fixed {
		if f.Name == "" || seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		d.line("*NODE PRINT, NSET=%s, TOTALS=ONLY", f.Name)
		d.line("RF")
	}
	for _, dp := range m.Displacements {
		if dp.Name == "" || seen[dp.Name] {
			continue
		}
		seen[dp.Name] = true
		d.line("*NODE PRINT, NSET=%s, TOTALS=ONLY", dp.Name)
		d.line("RF")
	}
}

// reportsReaction reports whether the analysis produces a boundary reaction the add-in reads —
// mechanical static, thermal-stress, and coupled temperature-displacement studies (#57).
func reportsReaction(a AnalysisType) bool {
	return a == AnalysisStatic || a == AnalysisThermomech || a == AnalysisCoupledThermal
}

// writeStepEnd closes the analysis step.
func writeStepEnd(d *deckBuf) { d.line("*END STEP") }

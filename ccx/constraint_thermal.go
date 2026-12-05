// SPDX-License-Identifier: GPL-2.0-only

package ccx

// allNodesSet is the node set every node belongs to (defined by the *NODE block).
const allNodesSet = "Nall"

// thermalWriter emits an uncoupled thermal-stress load: an *INITIAL CONDITIONS temperature
// of zero (the stress-free reference) before the step, and a uniform *TEMPERATURE field in
// the step. The resulting thermal strain acts against the material's *EXPANSION.
type thermalWriter struct{ c *ThermalLoad }

func (thermalWriter) WriteSets(d *deckBuf) {
	d.line("*INITIAL CONDITIONS, TYPE=TEMPERATURE")
	d.line("%s, 0.", allNodesSet)
}

func (t thermalWriter) WriteStep(d *deckBuf) {
	d.line("*TEMPERATURE")
	d.line("%s, %.10g", allNodesSet, t.c.DeltaK)
}

// writeInitialTemperature emits the *INITIAL CONDITIONS temperature on all nodes — the
// stress-free reference for thermal expansion and the starting field for transient or
// nonlinear radiation solves. Skipped when m.Thermal != nil because thermalWriter already
// emitted the *INITIAL CONDITIONS block on Nall (#56).
func writeInitialTemperature(d *deckBuf, m *AnalysisModel) {
	if m.Thermal != nil {
		return
	}
	t0 := m.InitialTempK
	if len(m.Radiations) > 0 && t0 <= 0 {
		t0 = radiationSeedTempK(m)
	}
	if !m.isCoupledThermal() && len(m.Radiations) == 0 && t0 == 0 {
		return
	}
	d.line("*INITIAL CONDITIONS, TYPE=TEMPERATURE")
	d.line("%s, %.13g", allNodesSet, t0)
}

// radiationSeedTempK picks a positive Kelvin initial temperature to seed nonlinear T^4
// radiation solves when InitialTempK is unset/zero (avoiding d(T^4)/dT = 0 at 0 K, #56).
func radiationSeedTempK(m *AnalysisModel) float64 {
	best := 0.0
	for _, tb := range m.Temperatures {
		if tb.TempK > best {
			best = tb.TempK
		}
	}
	for _, rad := range m.Radiations {
		if rad.AmbientK > best {
			best = rad.AmbientK
		}
	}
	if best <= 0 {
		return 300
	}
	return best
}

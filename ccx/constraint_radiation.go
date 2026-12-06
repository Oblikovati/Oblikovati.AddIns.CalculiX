// SPDX-License-Identifier: GPL-2.0-only

package ccx

// stefanBoltzmannConsistent is the CODATA 2018 Stefan-Boltzmann constant in the deck's
// consistent units (mm, t, s, K → power mW): 5.670374419e-8 W/(m²·K⁴) = 5.670374419e-11 mW/(mm²·K⁴).
const stefanBoltzmannConsistent = 5.670374419e-11

// radiateWriter emits a *RADIATE card with one `element, Rn, ambient, emissivity` line per
// element-face. CalculiX applies q = ε·σ·(T⁴ − ambient⁴), so it relies on the *PHYSICAL
// CONSTANTS card supplying σ and the absolute-zero offset (writePhysicalConstants).
type radiateWriter struct{ c *RadiationBC }

func (radiateWriter) WriteSets(*deckBuf) {} // addressed per element-face; no set needed

func (w radiateWriter) WriteStep(d *deckBuf) {
	if len(w.c.Faces) == 0 || w.c.Emissivity == 0 {
		return
	}
	if w.c.CavityName != "" {
		d.line("*RADIATE, CAVITY=%s", w.c.CavityName)
		for _, ef := range w.c.Faces {
			d.line("%d, R%dCR, %.13g, %.13g", ef.Elem, ef.Face, w.c.AmbientK, w.c.Emissivity)
		}
		return
	}
	d.line("*RADIATE")
	for _, ef := range w.c.Faces {
		d.line("%d, R%d, %.13g, %.13g", ef.Elem, ef.Face, w.c.AmbientK, w.c.Emissivity)
	}
}

// writePhysicalConstants emits the *PHYSICAL CONSTANTS card radiation needs: the absolute-zero
// temperature (0, since the add-in works in kelvin) and the Stefan-Boltzmann constant. Written
// in the model data, before the *STEP, only when the model radiates.
func writePhysicalConstants(d *deckBuf, m *AnalysisModel) {
	if len(m.Radiations) == 0 {
		return
	}
	d.line("*PHYSICAL CONSTANTS, ABSOLUTE ZERO=0, STEFAN BOLTZMANN=%.13g", stefanBoltzmannConsistent)
}

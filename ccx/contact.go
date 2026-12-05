// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"math"
)

// ContactPair models unilateral (separation-capable) contact between two coincident interface
// surfaces of separately-meshed bodies: unlike a *TIE — which glues the faces so they never
// part — a contact pair transmits compression and friction while still being free to open up
// in tension. It is written as a penalty *SURFACE INTERACTION (linear pressure-overclosure)
// with optional Coulomb *FRICTION, and a *CONTACT PAIR linking the slave to the master surface.
type ContactPair struct {
	Name                string
	Slave               []ElemFace
	Master              []ElemFace
	Stiffness           float64 // linear pressure-overclosure slope K (MPa/mm); penalty contact stiffness
	StickSlope          float64 // tangential stick slope (MPa/mm); 0 ⇒ Stiffness/10 (#61)
	FrictionMu          float64 // Coulomb friction coefficient μ; 0 = frictionless sliding
	Adjust              float64 // optional ADJUST=<tol> on *CONTACT PAIR (mm); 0 ⇒ omitted
	PressureOverclosure string  // "LINEAR" (default), "HARD", or "TIED"
	GapConductance      float64 // optional thermal gap conductance (mW/(mm²·K)); 0 ⇒ omitted
}

// contactStiffnessFactor scales E / L_char (MPa/mm) into a dimensionally consistent penalty
// contact stiffness (#61).
const contactStiffnessFactor = 50.0

// contactPenaltyStiffness computes a dimensionally consistent penalty slope K (MPa/mm) from
// the stiffest material's Young's modulus (MPa) and the mesh's characteristic length (mm).
func contactPenaltyStiffness(m *AnalysisModel, mesh *TetMesh) float64 {
	charLen := meshCharLength(mesh)
	return contactStiffnessFactor * m.maxYoungMPa() / charLen
}

func meshCharLength(mesh *TetMesh) float64 {
	if mesh == nil || len(mesh.Nodes) == 0 {
		return 1.0
	}
	lo, hi := meshBounds(mesh)
	dx, dy, dz := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
	diag := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if diag <= 10.0 {
		return 1.0
	}
	return diag / 10.0
}

// detectContacts turns each touching interface into a unilateral contact pair with the given
// friction coefficient and penalty stiffness, so two stacked bodies press on each other and
// transmit load through the interface while remaining free to separate.
func detectContacts(mesh *TetMesh, frictionMu, stiffness float64) []ContactPair {
	matches := matchInterfaces(mesh)
	pairs := make([]ContactPair, 0, len(matches))
	for i, m := range matches {
		pairs = append(pairs, ContactPair{
			Name:       fmt.Sprintf("CONTACT%d", i),
			Slave:      m.Slave,
			Master:     m.Master,
			Stiffness:  stiffness,
			FrictionMu: frictionMu,
		})
	}
	return pairs
}

// writeContacts emits, for each pair, the element-face surfaces, the surface interaction with
// its penalty behaviour and optional friction, and the *CONTACT PAIR linking them. These are
// model-level cards, written before the *STEP (like *TIE).
func writeContacts(d *deckBuf, pairs []ContactPair) {
	for _, p := range pairs {
		writeFaceSurface(d, p.Name+"_S", p.Slave)
		writeFaceSurface(d, p.Name+"_M", p.Master)
		writeSurfaceInteraction(d, p)
		if p.Adjust > 0 {
			d.line("*CONTACT PAIR, INTERACTION=%s_SI, TYPE=SURFACE TO SURFACE, ADJUST=%.13g", p.Name, p.Adjust)
		} else {
			d.line("*CONTACT PAIR, INTERACTION=%s_SI, TYPE=SURFACE TO SURFACE", p.Name)
		}
		d.line("%s_S, %s_M", p.Name, p.Name)
	}
}

// writeSurfaceInteraction emits the named surface interaction: pressure-overclosure law,
// optional Coulomb friction with independent stick slope, and optional *GAP CONDUCTANCE (#61).
func writeSurfaceInteraction(d *deckBuf, p ContactPair) {
	d.line("*SURFACE INTERACTION, NAME=%s_SI", p.Name)
	po := p.PressureOverclosure
	if po == "" {
		po = "LINEAR"
	}
	d.line("*SURFACE BEHAVIOR, PRESSURE-OVERCLOSURE=%s", po)
	if po == "LINEAR" {
		d.line("%.13g", p.Stiffness)
	}
	if p.FrictionMu > 0 {
		stick := p.StickSlope
		if stick <= 0 {
			stick = p.Stiffness / 10.0
		}
		d.line("*FRICTION")
		d.line("%.13g, %.13g", p.FrictionMu, stick)
	}
	if p.GapConductance > 0 {
		d.line("*GAP CONDUCTANCE")
		d.line("%.13g, 0.", p.GapConductance)
	}
}

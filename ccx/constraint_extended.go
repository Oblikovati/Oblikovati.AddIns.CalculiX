// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "strings"

// vacuumPermittivityConsistent is ε₀ = 8.8541878128e-12 F/m = 8.8541878128e-15 C/(V·mm)
// in the deck's (mm, V, C) electrostatics convention (#69).
const vacuumPermittivityConsistent = 8.8541878128e-15

// ConcentratedFlux applies a concentrated DOF-11 source (*CFLUX: heat rate in mW or
// concentrated electric charge in C) spread equally over Nodes (#69, #70).
type ConcentratedFlux struct {
	Name      string
	Nodes     []int
	Total     float64
	Amplitude string
}

type cfluxWriter struct{ c *ConcentratedFlux }

func (cfluxWriter) WriteSets(*deckBuf) {}

func (w cfluxWriter) WriteStep(d *deckBuf) {
	if len(w.c.Nodes) == 0 || w.c.Total == 0 {
		return
	}
	if w.c.Amplitude != "" {
		d.line("*CFLUX, AMPLITUDE=%s", w.c.Amplitude)
	} else {
		d.line("*CFLUX")
	}
	per := w.c.Total / float64(len(w.c.Nodes))
	for _, n := range w.c.Nodes {
		d.line("%d, 11, %.13g", n, per)
	}
}

// RigidBodyConstraint ties a face's node set to a reference/rotational node pair via
// *RIGID BODY, enabling pure moments/torques and remote forces on 3D solid elements (#70).
type RigidBodyConstraint struct {
	Name    string
	Nodes   []int
	RefNode int
	RotNode int
	Force   [3]float64 // N applied on RefNode DOFs 1..3
	Moment  [3]float64 // N·mm applied on RotNode DOFs 1..3
}

type rigidBodyWriter struct{ c *RigidBodyConstraint }

func (w rigidBodyWriter) WriteSets(d *deckBuf) {
	if len(w.c.Nodes) == 0 {
		return
	}
	d.line("*NSET, NSET=%s", w.c.Name)
	writeNodeSet(d, w.c.Nodes)
	d.line("*RIGID BODY, NSET=%s, REF NODE=%d, ROT NODE=%d", w.c.Name, w.c.RefNode, w.c.RotNode)
}

func (w rigidBodyWriter) WriteStep(d *deckBuf) {
	if w.c.Force == [3]float64{} && w.c.Moment == [3]float64{} {
		return
	}
	d.line("*CLOAD")
	writeRefLoad(d, w.c.RefNode, w.c.Force)
	writeRefLoad(d, w.c.RotNode, w.c.Moment)
}

func writeRefLoad(d *deckBuf, node int, vec [3]float64) {
	if node <= 0 {
		return
	}
	for dof := 1; dof <= 3; dof++ {
		if vec[dof-1] != 0 {
			d.line("%d, %d, %.13g", node, dof, vec[dof-1])
		}
	}
}

// AmplitudeCurve defines a piecewise-linear *AMPLITUDE time curve before *STEP (#70).
type AmplitudeCurve struct {
	Name   string
	Points [][2]float64 // (time, amplitude) pairs
}

func writeAmplitudes(d *deckBuf, curves []AmplitudeCurve) {
	for _, c := range curves {
		if c.Name == "" || len(c.Points) == 0 {
			continue
		}
		d.line("*AMPLITUDE, NAME=%s", c.Name)
		writeAmplitudePoints(d, c.Points)
	}
}

func writeAmplitudePoints(d *deckBuf, pts [][2]float64) {
	const pairsPerLine = 4
	for i := 0; i < len(pts); i += pairsPerLine {
		end := i + pairsPerLine
		if end > len(pts) {
			end = len(pts)
		}
		parts := make([]string, 0, (end-i)*2)
		for _, p := range pts[i:end] {
			parts = append(parts, formatDeckFloat(p[0]), formatDeckFloat(p[1]))
		}
		d.line("%s", strings.Join(parts, ", "))
	}
}

func formatDeckFloat(v float64) string {
	var b strings.Builder
	db := newDeckBuf(&b)
	db.line("%.13g", v)
	_ = db.flush()
	return strings.TrimSpace(b.String())
}

// SectionPrint requests resultant force, moment, and area (SOF, SOM, SOAREA) on a surface (#70).
type SectionPrint struct {
	Name  string
	Faces []ElemFace
}

func writeSectionPrintSets(d *deckBuf, prints []SectionPrint) {
	for _, sp := range prints {
		if sp.Name == "" || len(sp.Faces) == 0 {
			continue
		}
		writeFaceSurface(d, sp.Name+"_SURF", sp.Faces)
	}
}

func writeSectionPrintStep(d *deckBuf, prints []SectionPrint) {
	for _, sp := range prints {
		if sp.Name == "" || len(sp.Faces) == 0 {
			continue
		}
		d.line("*SECTION PRINT, SURFACE=%s_SURF, NAME=%s", sp.Name, sp.Name)
		d.line("SOF, SOM, SOAREA")
	}
}

// MaterialOrientation defines a local *ORIENTATION card for orthotropic sections (#70).
type MaterialOrientation struct {
	Name  string
	AxisA [3]float64
	AxisB [3]float64
}

func writeOrientations(d *deckBuf, sections []MaterialSection) {
	seen := map[string]bool{}
	for _, sec := range sections {
		o := sec.Orientation
		if o == nil || o.Name == "" || seen[o.Name] {
			continue
		}
		seen[o.Name] = true
		d.line("*ORIENTATION, NAME=%s", o.Name)
		d.line("%.13g, %.13g, %.13g, %.13g, %.13g, %.13g",
			o.AxisA[0], o.AxisA[1], o.AxisA[2], o.AxisB[0], o.AxisB[1], o.AxisB[2])
	}
}

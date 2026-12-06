// SPDX-License-Identifier: GPL-2.0-only

package ccx

// ConstraintWriter emits one load/boundary-condition kind in two phases: WriteSets adds
// any node/element sets BEFORE the *STEP, and WriteStep adds the load/BC card INSIDE the
// step. This is the Go analog of CalculiX's per-constraint deck modules; new kinds
// (pressure, gravity, temperature, …) register a writer rather than editing WriteDeck.
type ConstraintWriter interface {
	WriteSets(d *deckBuf)
	WriteStep(d *deckBuf)
}

// constraintWriters builds the ordered writer list for a model. Boundary conditions
// precede loads, matching CalculiX's customary deck ordering.
func constraintWriters(m *AnalysisModel) []ConstraintWriter {
	var cs []ConstraintWriter
	for i := range m.Fixed {
		cs = append(cs, fixedWriter{c: &m.Fixed[i]})
	}
	for i := range m.Springs {
		cs = append(cs, springWriter{c: &m.Springs[i]})
	}
	for i := range m.Displacements {
		cs = append(cs, displacementWriter{c: &m.Displacements[i]})
	}
	for i := range m.Forces {
		cs = append(cs, forceWriter{c: &m.Forces[i]})
	}
	for i := range m.Pressures {
		cs = append(cs, pressureWriter{c: &m.Pressures[i]})
	}
	if m.Gravity != nil {
		cs = append(cs, gravityWriter{c: m.Gravity})
	}
	if m.Centrifugal != nil {
		cs = append(cs, centrifugalWriter{c: m.Centrifugal})
	}
	for i := range m.RigidBodies {
		cs = append(cs, rigidBodyWriter{c: &m.RigidBodies[i]})
	}
	return appendThermalWriters(cs, m)
}

// appendThermalWriters appends the heat-transfer / thermal-stress boundary-condition writers:
// uniform thermal load, prescribed temperatures, surface fluxes, concentrated fluxes,
// convective films, volumetric body heat, and radiation.
func appendThermalWriters(cs []ConstraintWriter, m *AnalysisModel) []ConstraintWriter {
	if m.Thermal != nil {
		cs = append(cs, thermalWriter{c: m.Thermal})
	}
	for i := range m.Temperatures {
		cs = append(cs, temperatureWriter{c: &m.Temperatures[i]})
	}
	for i := range m.HeatFluxes {
		cs = append(cs, heatFluxWriter{c: &m.HeatFluxes[i]})
	}
	for i := range m.ConcentratedFlux {
		cs = append(cs, cfluxWriter{c: &m.ConcentratedFlux[i]})
	}
	for i := range m.Films {
		cs = append(cs, filmWriter{c: &m.Films[i]})
	}
	if m.BodyHeat != nil {
		cs = append(cs, bodyHeatWriter{c: m.BodyHeat})
	}
	for i := range m.Radiations {
		cs = append(cs, radiateWriter{c: &m.Radiations[i]})
	}
	return cs
}

// fixedWriter emits a fully fixed boundary condition: an *NSET of the pinned nodes and a
// *BOUNDARY card constraining their translational DOFs.
type fixedWriter struct{ c *FixedConstraint }

func (f fixedWriter) WriteSets(d *deckBuf) {
	d.line("*NSET, NSET=%s", f.c.Name)
	writeNodeSet(d, f.c.Nodes)
	if tr := f.c.Transform; tr != nil {
		kind := tr.Type
		if kind == "" {
			kind = "R"
		}
		d.line("*TRANSFORM, NSET=%s, TYPE=%s", f.c.Name, kind)
		d.line("%.13g, %.13g, %.13g, %.13g, %.13g, %.13g",
			tr.PointA[0], tr.PointA[1], tr.PointA[2],
			tr.PointB[0], tr.PointB[1], tr.PointB[2])
	}
}

func (f fixedWriter) WriteStep(d *deckBuf) {
	d.line("*BOUNDARY")
	d.line("%s, %d, %d", f.c.Name, f.c.DOFLow, f.c.DOFHigh)
}

// forceWriter emits a *CLOAD spreading the total force equally over its node set, one
// card per node per non-zero direction component.
type forceWriter struct{ c *ForceLoad }

func (forceWriter) WriteSets(*deckBuf) {} // forces are written per node; no set needed

func (f forceWriter) WriteStep(d *deckBuf) {
	if len(f.c.Nodes) == 0 && len(f.c.NodeWeights) == 0 {
		return
	}
	dir := unitDir(f.c.Dir)
	d.line("*CLOAD")
	if len(f.c.NodeWeights) > 0 {
		for _, n := range sortedWeightKeys(f.c.NodeWeights) {
			w := f.c.NodeWeights[n]
			if w == 0 {
				continue
			}
			writeNodalForce(d, n, f.c.TotalN*w, dir)
		}
		return
	}
	per := f.c.TotalN / float64(len(f.c.Nodes))
	for _, n := range f.c.Nodes {
		writeNodalForce(d, n, per, dir)
	}
}

func writeNodalForce(d *deckBuf, node int, mag float64, dir [3]float64) {
	for dof := 1; dof <= 3; dof++ {
		if comp := dir[dof-1]; comp != 0 {
			d.line("%d, %d, %.13g", node, dof, mag*comp)
		}
	}
}

// writeNodeSet writes node ids in CalculiX-friendly rows (the .inp line length is
// bounded, so the set is chunked).
func writeNodeSet(d *deckBuf, nodes []int) {
	const perLine = 10
	for i := 0; i < len(nodes); i += perLine {
		end := i + perLine
		if end > len(nodes) {
			end = len(nodes)
		}
		d.line("%s", joinInts(nodes[i:end]))
	}
}

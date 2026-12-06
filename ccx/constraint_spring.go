// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "strconv"

// springWriter emits a grounded elastic foundation for one support face: a SPRING1 element on
// every node in each of the three global directions, plus the *SPRING stiffness for each
// direction. SPRING1 is CalculiX's grounded spring — one node, acting along a single global DOF
// — so a node held in x, y and z is sprung to ground in every direction. The cards are
// model-level (before *STEP), so this is written from WriteSets; WriteStep adds nothing.
type springWriter struct{ c *SpringSupport }

// springDOFs are the global translational directions a grounded support spring acts in.
var springDOFs = [3]int{1, 2, 3}

func (s springWriter) WriteSets(d *deckBuf) {
	dofs := s.c.DOFs
	if len(dofs) == 0 {
		dofs = springDOFs[:]
	}
	if len(s.c.NodeWeights) > 0 {
		s.writeWeightedSprings(d, dofs)
		return
	}
	if len(s.c.Nodes) == 0 {
		return
	}
	perNode := s.c.StiffnessTotal / float64(len(s.c.Nodes))
	for axis, dof := range dofs {
		elset := s.elsetName(dof)
		writeSpringElements(d, elset, s.c.Nodes, s.c.FirstElem+axis*len(s.c.Nodes))
		d.line("*SPRING, ELSET=%s", elset)
		d.line("%d", dof)
		d.line("%.13g", perNode)
	}
}

func (s springWriter) writeWeightedSprings(d *deckBuf, dofs []int) {
	elemID := s.c.FirstElem
	for _, dof := range dofs {
		for _, n := range sortedWeightKeys(s.c.NodeWeights) {
			w := s.c.NodeWeights[n]
			if w <= 0 {
				continue
			}
			elset := s.elsetName(dof) + "_" + strconv.Itoa(n)
			d.line("*ELEMENT, TYPE=SPRING1, ELSET=%s", elset)
			d.line("%d, %d", elemID, n)
			d.line("*SPRING, ELSET=%s", elset)
			d.line("%d", dof)
			d.line("%.13g", s.c.StiffnessTotal*w)
			elemID++
		}
	}
}

func (springWriter) WriteStep(*deckBuf) {} // spring cards are model-level, written in WriteSets

// elsetName names the per-direction spring element set (e.g. "FIX_SPRING1").
func (s springWriter) elsetName(dof int) string {
	return s.c.Name + "_SPRING" + strconv.Itoa(dof)
}

// writeSpringElements emits one SPRING1 element per node, numbering them from firstElem so they
// never collide with the solid mesh's element ids.
func writeSpringElements(d *deckBuf, elset string, nodes []int, firstElem int) {
	d.line("*ELEMENT, TYPE=SPRING1, ELSET=%s", elset)
	for i, n := range nodes {
		d.line("%d, %d", firstElem+i, n)
	}
}

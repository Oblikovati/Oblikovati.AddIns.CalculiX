// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"math"
	"sort"
)

// tet10FaceMids maps each CalculiX C3D10 face (1..4) to its three 0-based mid-edge node
// indices in the CalculiX C3D10 connectivity:
//
//	corners: 0,1,2,3; mid-edges: 4=(0,1), 5=(1,2), 6=(2,0), 7=(0,3), 8=(1,3), 9=(2,3)
//	P1=(0,1,2) -> mids (4,5,6)
//	P2=(0,3,1) -> mids (7,8,4)
//	P3=(1,3,2) -> mids (8,9,5)
//	P4=(2,3,0) -> mids (9,7,6)
var tet10FaceMids = [4][3]int{
	{4, 5, 6},
	{7, 8, 4},
	{8, 9, 5},
	{9, 7, 6},
}

// faceNodeWeights computes normalized nodal load/stiffness weights (summing to 1.0) over
// the given tetrahedral element-faces using exact triangle tributary areas and consistent
// shape-function integrals (#60):
//   - Linear T3 faces (C3D4): each corner receives A/3.
//   - Quadratic T6 faces (C3D10): corner nodes receive 0, each mid-edge node receives A/3.
func faceNodeWeights(mesh *TetMesh, faces []ElemFace) map[int]float64 {
	if mesh == nil || len(faces) == 0 {
		return nil
	}
	elems := elemByID(mesh)
	nodes := mesh.nodeByID()
	raw := map[int]float64{}
	totalArea := 0.0
	for _, ef := range faces {
		el, ok := elems[ef.Elem]
		if !ok || ef.Face < 1 || ef.Face > 4 {
			continue
		}
		area := accumulateFaceWeights(el, ef.Face, nodes, raw)
		totalArea += area
	}
	if totalArea <= 0 {
		return nil
	}
	for id, w := range raw {
		raw[id] = w / totalArea
	}
	return raw
}

func accumulateFaceWeights(el TetElement, face int, nodes map[int]Node, dst map[int]float64) float64 {
	corners := tetFaceCorners[face-1]
	if len(el.Nodes) < 4 {
		return 0
	}
	a := nodes[el.Nodes[corners[0]]]
	b := nodes[el.Nodes[corners[1]]]
	c := nodes[el.Nodes[corners[2]]]
	area := triArea3D(a, b, c)
	if area <= 0 {
		return 0
	}
	third := area / 3.0
	if len(el.Nodes) >= 10 {
		// Quadratic T6 consistent traction integral: corners = 0, mid-edge nodes = A/3.
		for _, idx := range tet10FaceMids[face-1] {
			dst[el.Nodes[idx]] += third
		}
		return area
	}
	for _, idx := range corners {
		dst[el.Nodes[idx]] += third
	}
	return area
}

func triArea3D(a, b, c Node) float64 {
	ux, uy, uz := b.X-a.X, b.Y-a.Y, b.Z-a.Z
	vx, vy, vz := c.X-a.X, c.Y-a.Y, c.Z-a.Z
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func elemByID(mesh *TetMesh) map[int]TetElement {
	out := make(map[int]TetElement, len(mesh.Elements))
	for _, el := range mesh.Elements {
		out[el.ID] = el
	}
	return out
}

func sortedWeightKeys(m map[int]float64) []int {
	keys := make([]int, 0, len(m))
	for id := range m {
		keys = append(keys, id)
	}
	sort.Ints(keys)
	return keys
}

func unitDir(v [3]float64) [3]float64 {
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n == 0 {
		return v
	}
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}

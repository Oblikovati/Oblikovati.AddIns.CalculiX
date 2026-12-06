// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// gmsh MSH 2.2 element type codes we consume.
const (
	gmshTet4  = 4  // 4-node linear tetrahedron  -> C3D4
	gmshTet10 = 11 // 10-node quadratic tetrahedron -> C3D10
	gmshTri3  = 2  // 3-node triangle (boundary of a linear mesh)
	gmshTri6  = 9  // 6-node triangle (boundary of a quadratic mesh)
)

// parseMSH reads a gmsh MSH version-2.2 ASCII mesh into a TetMesh. Tetrahedra are
// re-ordered from gmsh's node numbering to CalculiX's C3D10 numbering; boundary
// triangles are collected for face-group binding. Volume tets and surface triangles
// are the only element kinds kept.
func parseMSH(r io.Reader) (*TetMesh, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	mesh := &TetMesh{}
	for sc.Scan() {
		switch strings.TrimSpace(sc.Text()) {
		case "$Nodes":
			if err := readNodes(sc, mesh); err != nil {
				return nil, err
			}
		case "$Elements":
			if err := readElements(sc, mesh); err != nil {
				return nil, err
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read msh: %w", err)
	}
	if len(mesh.Nodes) == 0 || len(mesh.Elements) == 0 {
		return nil, fmt.Errorf("msh has no volume mesh (%d nodes, %d tets)", len(mesh.Nodes), len(mesh.Elements))
	}
	return mesh, nil
}

// readNodes consumes a $Nodes block: a count line then "id x y z" rows.
func readNodes(sc *bufio.Scanner, mesh *TetMesh) error {
	count, err := scanCount(sc, "$Nodes")
	if err != nil {
		return err
	}
	mesh.Nodes = make([]Node, 0, count)
	for i := 0; i < count && sc.Scan(); i++ {
		n, err := parseNodeLine(sc.Text(), i)
		if err != nil {
			return err
		}
		mesh.Nodes = append(mesh.Nodes, n)
	}
	return nil
}

func parseNodeLine(line string, row int) (Node, error) {
	f := strings.Fields(line)
	if len(f) < 4 {
		return Node{}, fmt.Errorf("msh node line %d malformed: %q", row, line)
	}
	id, err := strconv.Atoi(f[0])
	if err != nil {
		return Node{}, fmt.Errorf("msh node line %d invalid id %q: %w", row, f[0], err)
	}
	x, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return Node{}, fmt.Errorf("msh node line %d invalid x %q: %w", row, f[1], err)
	}
	y, err := strconv.ParseFloat(f[2], 64)
	if err != nil {
		return Node{}, fmt.Errorf("msh node line %d invalid y %q: %w", row, f[2], err)
	}
	z, err := strconv.ParseFloat(f[3], 64)
	if err != nil {
		return Node{}, fmt.Errorf("msh node line %d invalid z %q: %w", row, f[3], err)
	}
	return Node{ID: id, X: x, Y: y, Z: z}, nil
}

// readElements consumes an $Elements block, keeping tetrahedra (as volume elements)
// and triangles (as boundary facets); all other element kinds are ignored.
func readElements(sc *bufio.Scanner, mesh *TetMesh) error {
	count, err := scanCount(sc, "$Elements")
	if err != nil {
		return err
	}
	for i := 0; i < count && sc.Scan(); i++ {
		nums, err := parseInts(sc.Text())
		if err != nil || len(nums) < 3 {
			return fmt.Errorf("msh element line %d malformed: %q", i, sc.Text())
		}
		if err := addElement(mesh, nums); err != nil {
			return fmt.Errorf("msh element line %d: %w", i, err)
		}
	}
	return nil
}

// addElement appends one parsed element row to the mesh as a tet or boundary facet.
// Row layout (MSH 2.2): id, type, ntags, <ntags tags>, node-ids...
func addElement(mesh *TetMesh, nums []int) error {
	id, etype, ntags := nums[0], nums[1], nums[2]
	if ntags < 0 || 3+ntags > len(nums) {
		return fmt.Errorf("invalid ntags=%d for row of %d fields", ntags, len(nums))
	}
	nodes := nums[3+ntags:]
	switch etype {
	case gmshTet10:
		mesh.Elements = append(mesh.Elements, TetElement{ID: id, Nodes: gmshTet10ToCcx(nodes)})
	case gmshTet4:
		mesh.Elements = append(mesh.Elements, TetElement{ID: id, Nodes: append([]int(nil), nodes...)})
	case gmshTri6, gmshTri3:
		if len(nodes) >= 3 {
			mesh.Surface = append(mesh.Surface, BoundaryFacet{
				Nodes:   append([]int(nil), nodes...),
				Corners: [3]int{nodes[0], nodes[1], nodes[2]},
				Face:    elementaryTag(nums, ntags),
			})
		}
	}
	return nil
}

// elementaryTag returns the gmsh elementary (geometric) entity tag of an element row.
// In MSH 2.2 the tags are [physical, elementary, ...]; the elementary tag (the second,
// when present) identifies the model surface a boundary triangle lies on.
func elementaryTag(nums []int, ntags int) int {
	switch {
	case ntags >= 2:
		return nums[4]
	case ntags == 1:
		return nums[3]
	default:
		return 0
	}
}

// gmshTet10ToCcx reorders a gmsh 10-node tetrahedron into CalculiX C3D10 numbering.
// The corner nodes (1-4) and the first four mid-edge nodes match; gmsh's last two
// mid-edge nodes are swapped relative to Abaqus/CalculiX (gmsh node 9 = mid(3,4),
// node 10 = mid(2,4); CalculiX wants them the other way round). Same permutation the
// gmsh2ccx converter applies.
func gmshTet10ToCcx(g []int) []int {
	if len(g) != 10 {
		return append([]int(nil), g...)
	}
	c := append([]int(nil), g...)
	c[8], c[9] = g[9], g[8]
	return c
}

// scanCount reads the integer count line that follows a block header.
func scanCount(sc *bufio.Scanner, block string) (int, error) {
	if !sc.Scan() {
		return 0, fmt.Errorf("msh: %s block truncated before count", block)
	}
	n, err := strconv.Atoi(strings.TrimSpace(sc.Text()))
	if err != nil {
		return 0, fmt.Errorf("msh: %s count %q: %w", block, sc.Text(), err)
	}
	return n, nil
}

// parseInts splits a whitespace-separated line of integers.
func parseInts(line string) ([]int, error) {
	f := strings.Fields(line)
	out := make([]int, len(f))
	for i, s := range f {
		v, err := strconv.Atoi(s)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

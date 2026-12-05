// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"math"
	"sort"
)

// TieConstraint bonds two coincident interface surfaces of separately-meshed bodies with a
// CalculiX *TIE (tied / mesh-tie contact): it glues the slave faces' nodes to the master
// faces, generating MPCs so load transfers across the otherwise non-conformal interface as
// if the bodies were one. Both surfaces are written as element-face (*SURFACE TYPE=ELEMENT)
// surfaces; the slave is listed first, the master second (the CalculiX data-line order).
type TieConstraint struct {
	Name              string
	Slave             []ElemFace
	Master            []ElemFace
	PositionTolerance float64 // optional POSITION TOLERANCE=<tol> (mm); 0 ⇒ CalculiX auto (#64)
	NoAdjust          bool    // emits ADJUST=NO when true (#64)
}

// interfaceMatch is one coincident pair of opposing body boundary faces — the geometric
// result of interface detection, before it is turned into either a *TIE (bonded) or a
// *CONTACT PAIR. Slave is the smaller/finer face's element-faces, master the larger's.
type interfaceMatch struct {
	BodyA  int
	BodyB  int
	Slave  []ElemFace
	Master []ElemFace
}

// matchInterfaces finds touching interfaces in a merged multi-body mesh: pairs of per-body
// boundary face groups whose planes coincide (opposing normals, coplanar within tol) and
// whose 3D bounding boxes overlap. Supports partial overlap and 1-to-many interfaces (#64).
func matchInterfaces(mesh *TetMesh) []interfaceMatch {
	faceIndex := faceElemIndex(mesh)
	elemBody := elementBodyIndex(mesh)
	tol := tieMatchTolerance(mesh)
	groups := mergeCoplanarGroups(tieGroups(mesh, faceIndex, elemBody), mesh, tol)

	var matches []interfaceMatch
	for i := range groups {
		for j := i + 1; j < len(groups); j++ {
			if groups[i].body == groups[j].body || !coincidentFaces(groups[i], groups[j], tol) {
				continue
			}
			slave, master := orientSlaveMaster(groups[i], groups[j], faceIndex)
			matches = append(matches, interfaceMatch{
				BodyA:  groups[i].body,
				BodyB:  groups[j].body,
				Slave:  slave,
				Master: master,
			})
		}
	}
	return matches
}

func orientSlaveMaster(a, b tieGroup, faceIndex map[[3]int]ElemFace) ([]ElemFace, []ElemFace) {
	// Put the smaller-area (or finer-meshed) face on the slave side per CalculiX guidance.
	if b.area < a.area {
		return resolveElemFaces(b.facets, faceIndex), resolveElemFaces(a.facets, faceIndex)
	}
	return resolveElemFaces(a.facets, faceIndex), resolveElemFaces(b.facets, faceIndex)
}

// detectTies turns each touching interface into a *TIE, so a bonded assembly transmits load
// across the otherwise non-conformal interface and an otherwise-unconstrained body is held.
func detectTies(mesh *TetMesh) []TieConstraint {
	matches := matchInterfaces(mesh)
	ties := make([]TieConstraint, 0, len(matches))
	for i, m := range matches {
		ties = append(ties, TieConstraint{
			Name:   fmt.Sprintf("TIE%d", i),
			Slave:  m.Slave,
			Master: m.Master,
		})
	}
	return ties
}

// tieGroup is one body's boundary face group reduced to what interface matching needs: its
// source body, a representative centroid and outward normal, and its corner-triples (for the
// element-face surface).
type tieGroup struct {
	body     int
	centroid [3]float64
	normal   [3]float64
	lo, hi   [3]float64
	area     float64
	facets   [][3]int
}

// tieGroups builds the per-face boundary groups in a deterministic order (sorted by gmsh
// surface tag), each tagged with its source body.
func tieGroups(mesh *TetMesh, faceIndex map[[3]int]ElemFace, elemBody map[int]int) []tieGroup {
	byTag := groupBoundaryByFace(mesh)
	tags := make([]int, 0, len(byTag))
	for tag := range byTag {
		tags = append(tags, tag)
	}
	sort.Ints(tags)
	groups := make([]tieGroup, 0, len(tags))
	for _, tag := range tags {
		agg := byTag[tag]
		groups = append(groups, tieGroup{
			body:     groupBody(agg, faceIndex, elemBody),
			centroid: agg.centroid(),
			normal:   agg.normal(),
			facets:   agg.facets,
		})
	}
	return groups
}

// mergeCoplanarGroups fuses a body's boundary face groups that lie on the same plane (same
// outward normal, same offset along it) into one group, recomputing the centroid from the
// combined facets. This makes interface matching independent of how gmsh patched a flat face.
func mergeCoplanarGroups(groups []tieGroup, mesh *TetMesh, tol float64) []tieGroup {
	index := mesh.nodeByID()
	used := make([]bool, len(groups))
	var merged []tieGroup
	for i := range groups {
		if used[i] {
			continue
		}
		facets := append([][3]int{}, groups[i].facets...)
		for j := i + 1; j < len(groups); j++ {
			if !used[j] && groups[j].body == groups[i].body && samePlane(groups[i], groups[j], tol) {
				facets = append(facets, groups[j].facets...)
				used[j] = true
			}
		}
		lo, hi, area := facetsBoundsAndArea(facets, index)
		merged = append(merged, tieGroup{
			body:     groups[i].body,
			centroid: facetsCentroid(facets, index),
			normal:   groups[i].normal,
			lo:       lo,
			hi:       hi,
			area:     area,
			facets:   facets,
		})
	}
	return merged
}

func facetsBoundsAndArea(facets [][3]int, index map[int]Node) ([3]float64, [3]float64, float64) {
	var lo, hi [3]float64
	area, first := 0.0, true
	for _, tri := range facets {
		a, b, c := index[tri[0]], index[tri[1]], index[tri[2]]
		area += triArea3D(a, b, c)
		for _, n := range [3]Node{a, b, c} {
			p := [3]float64{n.X, n.Y, n.Z}
			if first {
				lo, hi, first = p, p, false
				continue
			}
			for k := 0; k < 3; k++ {
				lo[k] = math.Min(lo[k], p[k])
				hi[k] = math.Max(hi[k], p[k])
			}
		}
	}
	return lo, hi, area
}

// samePlane reports whether two same-body face groups lie on one plane: their normals point
// the same way and their signed offsets along that normal agree.
func samePlane(a, b tieGroup, tol float64) bool {
	if dot(a.normal, b.normal) < 0.99 {
		return false
	}
	return math.Abs(dot(a.normal, a.centroid)-dot(b.normal, b.centroid)) < tol
}

// facetsCentroid returns the mean corner-centroid of a set of facets.
func facetsCentroid(facets [][3]int, index map[int]Node) [3]float64 {
	var sum [3]float64
	for _, tri := range facets {
		for _, id := range tri {
			n := index[id]
			sum[0] += n.X / 3
			sum[1] += n.Y / 3
			sum[2] += n.Z / 3
		}
	}
	if len(facets) == 0 {
		return sum
	}
	inv := 1.0 / float64(len(facets))
	return [3]float64{sum[0] * inv, sum[1] * inv, sum[2] * inv}
}

// groupBody resolves which body a face group belongs to via the parent element of its first
// resolvable facet.
func groupBody(agg *faceAgg, faceIndex map[[3]int]ElemFace, elemBody map[int]int) int {
	for _, tri := range agg.facets {
		if ef, ok := faceIndex[sortedTriple(tri[0], tri[1], tri[2])]; ok {
			return elemBody[ef.Elem]
		}
	}
	return -1
}

// elementBodyIndex maps each element id to its source body index.
func elementBodyIndex(mesh *TetMesh) map[int]int {
	out := make(map[int]int, len(mesh.Elements))
	for _, el := range mesh.Elements {
		out[el.ID] = el.Body
	}
	return out
}

// coincidentFaces reports whether two face groups form a touching interface: opposing
// outward normals, coplanar planes within tol, and overlapping 3D bounding boxes (#64).
// This handles both full-face and partial-overlap interfaces.
func coincidentFaces(a, b tieGroup, tol float64) bool {
	if dot(a.normal, b.normal) > -0.9 {
		return false
	}
	planeDist := math.Abs(dot(a.normal, [3]float64{
		b.centroid[0] - a.centroid[0],
		b.centroid[1] - a.centroid[1],
		b.centroid[2] - a.centroid[2],
	}))
	if planeDist >= tol {
		return false
	}
	return boxesOverlap(a.lo, a.hi, b.lo, b.hi, tol)
}

func boxesOverlap(aLo, aHi, bLo, bHi [3]float64, tol float64) bool {
	for k := 0; k < 3; k++ {
		if aHi[k]+tol < bLo[k] || bHi[k]+tol < aLo[k] {
			return false
		}
	}
	return true
}

// tieMatchTolerance is the plane-coincidence tolerance for interface detection.
func tieMatchTolerance(mesh *TetMesh) float64 {
	lo, hi := meshBounds(mesh)
	diag := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	return diag * 0.02
}

// writeTies emits the *SURFACE pair and *TIE card for each bonded interface, before the
// *STEP, including optional POSITION TOLERANCE and ADJUST=NO (#64).
func writeTies(d *deckBuf, ties []TieConstraint) {
	for _, t := range ties {
		writeFaceSurface(d, t.Name+"_S", t.Slave)
		writeFaceSurface(d, t.Name+"_M", t.Master)
		d.line("%s", tieHeaderLine(t))
		d.line("%s_S, %s_M", t.Name, t.Name)
	}
}

func tieHeaderLine(t TieConstraint) string {
	line := "*TIE, NAME=" + t.Name
	if t.PositionTolerance > 0 {
		line += fmt.Sprintf(", POSITION TOLERANCE=%.13g", t.PositionTolerance)
	}
	if t.NoAdjust {
		line += ", ADJUST=NO"
	}
	return line
}

// writeFaceSurface writes a TYPE=ELEMENT surface as one "element, Sn" line per element-face.
func writeFaceSurface(d *deckBuf, name string, faces []ElemFace) {
	d.line("*SURFACE, NAME=%s, TYPE=ELEMENT", name)
	for _, f := range faces {
		d.line("%d, S%d", f.Elem, f.Face)
	}
}

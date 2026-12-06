// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"math"
	"sort"

	"oblikovati.org/api/wire"
)

// FaceGroups binds each selected host face (by reference key) to the mesh entities on that
// face: the node set (for *BOUNDARY / *CLOAD) and the element-faces (for *DLOAD pressure).
type FaceGroups struct {
	Nodes     map[string][]int
	ElemFaces map[string][]ElemFace
	Normals   map[string][3]float64 // each bound face's outward unit normal (for roller/symmetry DOF)
}

// normalAlignMin is the minimum |dot| of two unit normals to consider two facets coplanar
// (about 25°). Box/prism faces meet at sharp edges, so this cleanly separates them.
const normalAlignMin = 0.9

// faceAgg accumulates a group of mesh boundary facets sharing a gmsh surface id: a
// representative centroid and normal, the union of their node ids, and the corner triples
// of the facets (resolved to element-faces for pressure loads).
type faceAgg struct {
	centroidSum [3]float64
	normalSum   [3]float64
	areaSum     float64
	lo, hi      [3]float64
	hasBounds   bool
	count       int
	nodes       map[int]bool
	facets      [][3]int
}

// buildFaceGroups binds each selected host face to a mesh node set. gmsh has already
// partitioned the mesh surface into per-face groups (BoundaryFacet.Face); each host face
// is matched to the gmsh group with the aligned normal and nearest centroid. This is
// exact for the planar/prismatic faces of the v1 slice; a curved host face that gmsh
// splits into several patches matches only its nearest patch (a documented follow-up).
func (e *Engine) buildFaceGroups(faceKeys []string, mesh *TetMesh, solids []wire.BodyInfo) (*FaceGroups, error) {
	groups := groupBoundaryByFace(mesh)
	faceIndex := faceElemIndex(mesh)
	out := &FaceGroups{
		Nodes:     make(map[string][]int, len(faceKeys)),
		ElemFaces: make(map[string][]ElemFace, len(faceKeys)),
		Normals:   make(map[string][3]float64, len(faceKeys)),
	}
	for _, key := range faceKeys {
		host, err := e.pullFaceOnAnyBody(key, solids)
		if err != nil {
			return nil, err
		}
		hc, hn := surfaceCentroidNormal(host)
		hLo, hHi := surfaceBounds(host)
		match := matchFaceWithBounds(groups, hc, hn, hLo, hHi)
		if match == nil {
			return nil, fmt.Errorf("face %s did not match any mesh surface group", key)
		}
		out.Nodes[key] = match.nodeList()
		out.ElemFaces[key] = resolveElemFaces(match.facets, faceIndex)
		out.Normals[key] = match.normal()
	}
	return out, nil
}

// pullFaceOnAnyBody fetches a face's triangulation by trying each solid body until the key
// resolves — a selected face belongs to one body, but the selection ref carries no body
// index, so the engine probes (the FaceCalculateFacets handler is body-scoped). The match is
// cheap: a part has few bodies and a study few picked faces.
func (e *Engine) pullFaceOnAnyBody(key string, solids []wire.BodyInfo) (*SurfaceMesh, error) {
	var lastErr error
	for _, b := range solids {
		host, err := e.pullFaceFacets(b.Index, key)
		if err == nil {
			return host, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("face %s not found on any of the %d solid bodies: %w", key, len(solids), lastErr)
}

// groupBoundaryByFace aggregates the mesh's boundary facets by their gmsh surface id.
func groupBoundaryByFace(mesh *TetMesh) map[int]*faceAgg {
	index := mesh.nodeByID()
	groups := map[int]*faceAgg{}
	for _, bf := range mesh.Surface {
		a, b, c := nodeXYZ(index[bf.Corners[0]]), nodeXYZ(index[bf.Corners[1]]), nodeXYZ(index[bf.Corners[2]])
		cen := [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		area := triArea3D(index[bf.Corners[0]], index[bf.Corners[1]], index[bf.Corners[2]])
		n := triNormal(a, b, c)
		agg := groups[bf.Face]
		if agg == nil {
			agg = &faceAgg{nodes: map[int]bool{}}
			groups[bf.Face] = agg
		}
		agg.accumulate(cen, n, area, [3][3]float64{a, b, c}, bf.Nodes, bf.Corners)
	}
	return groups
}

// accumulate folds one facet's area-weighted centroid/normal, bounds, nodes, and corners.
func (a *faceAgg) accumulate(centroid, normal [3]float64, area float64, pts [3][3]float64, nodes []int, corners [3]int) {
	w := area
	if w <= 0 {
		w = 1
	}
	for k := 0; k < 3; k++ {
		a.centroidSum[k] += centroid[k] * w
		a.normalSum[k] += normal[k] * w
	}
	a.areaSum += w
	a.count++
	a.expandBounds(pts)
	for _, n := range nodes {
		a.nodes[n] = true
	}
	a.facets = append(a.facets, corners)
}

func (a *faceAgg) expandBounds(pts [3][3]float64) {
	for _, p := range pts {
		if !a.hasBounds {
			a.lo, a.hi, a.hasBounds = p, p, true
			continue
		}
		for k := 0; k < 3; k++ {
			a.lo[k] = math.Min(a.lo[k], p[k])
			a.hi[k] = math.Max(a.hi[k], p[k])
		}
	}
}

// centroid returns the area-weighted centroid of the group.
func (a *faceAgg) centroid() [3]float64 {
	if a.areaSum == 0 {
		return [3]float64{}
	}
	inv := 1.0 / a.areaSum
	return [3]float64{a.centroidSum[0] * inv, a.centroidSum[1] * inv, a.centroidSum[2] * inv}
}

// normal returns the (unit) area-weighted mean facet normal of the group.
func (a *faceAgg) normal() [3]float64 { return normalize(a.normalSum) }

// nodeList returns the group's node ids in deterministic ascending order (#65).
func (a *faceAgg) nodeList() []int {
	ids := make([]int, 0, len(a.nodes))
	for n := range a.nodes {
		ids = append(ids, n)
	}
	sort.Ints(ids)
	return ids
}

// matchFaceWithBounds handles planar faces (same-sign normal preference + multi-patch
// merging) and closed/curved faces whose mean normal cancels to ~0 (bbox + proximity, #65).
func matchFaceWithBounds(groups map[int]*faceAgg, hc, hn, hLo, hHi [3]float64) *faceAgg {
	tags := sortedGroupTags(groups)
	if math.Sqrt(dot(hn, hn)) < 0.1 {
		return matchCurvedFace(groups, tags, hc, hLo, hHi)
	}
	if best := matchPlanarPass(groups, tags, hc, hn, false); best != nil {
		return best
	}
	return matchPlanarPass(groups, tags, hc, hn, true)
}

func matchPlanarPass(groups map[int]*faceAgg, tags []int, hc, hn [3]float64, allowFlipped bool) *faceAgg {
	var best *faceAgg
	bestDist := math.Inf(1)
	for _, tag := range tags {
		agg := groups[tag]
		align := dot(agg.normal(), hn)
		if allowFlipped {
			align = math.Abs(align)
		}
		if align < normalAlignMin {
			continue
		}
		if d := distance(agg.centroid(), hc); d < bestDist {
			bestDist, best = d, agg
		}
	}
	return best
}

func matchCurvedFace(groups map[int]*faceAgg, tags []int, hc, hLo, hHi [3]float64) *faceAgg {
	diag := distance(hLo, hHi)
	tol := math.Max(diag*0.05, 1e-3)
	merged := &faceAgg{nodes: map[int]bool{}}
	for _, tag := range tags {
		agg := groups[tag]
		if agg.hasBounds && boxesOverlap(agg.lo, agg.hi, hLo, hHi, tol) {
			mergeAggInto(merged, agg)
		}
	}
	if merged.count > 0 {
		return merged
	}
	return nearestGroupByCentroid(groups, tags, hc)
}

func mergeAggInto(dst, src *faceAgg) {
	for k := 0; k < 3; k++ {
		dst.centroidSum[k] += src.centroidSum[k]
		dst.normalSum[k] += src.normalSum[k]
	}
	dst.areaSum += src.areaSum
	dst.count += src.count
	for n := range src.nodes {
		dst.nodes[n] = true
	}
	dst.facets = append(dst.facets, src.facets...)
}

func nearestGroupByCentroid(groups map[int]*faceAgg, tags []int, hc [3]float64) *faceAgg {
	var best *faceAgg
	bestDist := math.Inf(1)
	for _, tag := range tags {
		agg := groups[tag]
		if d := distance(agg.centroid(), hc); d < bestDist {
			bestDist, best = d, agg
		}
	}
	return best
}

func sortedGroupTags(groups map[int]*faceAgg) []int {
	tags := make([]int, 0, len(groups))
	for tag := range groups {
		tags = append(tags, tag)
	}
	sort.Ints(tags)
	return tags
}

func surfaceBounds(s *SurfaceMesh) ([3]float64, [3]float64) {
	if len(s.Verts) == 0 {
		return [3]float64{}, [3]float64{}
	}
	lo, hi := s.Verts[0], s.Verts[0]
	for _, v := range s.Verts[1:] {
		for k := 0; k < 3; k++ {
			lo[k] = math.Min(lo[k], v[k])
			hi[k] = math.Max(hi[k], v[k])
		}
	}
	return lo, hi
}

// surfaceCentroidNormal returns the mean triangle centroid and unit mean normal of a
// host face's tessellation.
func surfaceCentroidNormal(s *SurfaceMesh) ([3]float64, [3]float64) {
	var cs, ns [3]float64
	for _, tri := range s.Tris {
		a, b, c := s.Verts[tri[0]], s.Verts[tri[1]], s.Verts[tri[2]]
		n := triNormal(a, b, c)
		for k := 0; k < 3; k++ {
			cs[k] += (a[k] + b[k] + c[k]) / 3
			ns[k] += n[k]
		}
	}
	if len(s.Tris) > 0 {
		inv := 1.0 / float64(len(s.Tris))
		cs = [3]float64{cs[0] * inv, cs[1] * inv, cs[2] * inv}
	}
	return cs, normalize(ns)
}

func nodeXYZ(n Node) [3]float64 { return [3]float64{n.X, n.Y, n.Z} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func distance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func normalize(v [3]float64) [3]float64 {
	mag := math.Sqrt(dot(v, v))
	if mag == 0 {
		return [3]float64{}
	}
	return [3]float64{v[0] / mag, v[1] / mag, v[2] / mag}
}

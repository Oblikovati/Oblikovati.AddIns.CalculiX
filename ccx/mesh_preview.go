// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"os"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// meshPreviewClientID is the client-graphics group used to render the mesh wireframe overlay.
const meshPreviewClientID = "ccx.mesh.preview"

// meshPreviewColor paints the finite-element wireframe preview in Indigo-Violet accent tone.
var meshPreviewColor = []float32{0.51, 0.45, 0.98, 0.90}

// PreviewMeshOnHost meshes all solid bodies with gmsh (honoring MeshSizeMM and
// ElementOrder) and renders the real FEA surface wireframe, returning the element count.
// When gmsh is unavailable (e.g. pure-Go headless unit tests), falls back to CAD facets (#65).
//
//	count, err := eng.PreviewMeshOnHost()
func (e *Engine) PreviewMeshOnHost() (int, error) {
	solids, err := e.solidBodies()
	if err != nil {
		return 0, err
	}
	coords, edges, count, err := e.previewWireframe(solids)
	if err != nil {
		return 0, err
	}
	if _, err := e.api.Graphics().AddLines(meshPreviewClientID, coords, edges, meshPreviewColor); err != nil {
		return 0, fmt.Errorf("render mesh preview: %w", err)
	}
	e.recordMeshPreview(count)
	return count, nil
}

func (e *Engine) previewWireframe(solids []wire.BodyInfo) ([]float64, []int, int, error) {
	bins, err := findSolverBinaries()
	if err == nil {
		if coords, edges, count, meshErr := e.gmshPreviewWireframe(bins, solids); meshErr == nil {
			return coords, edges, count, nil
		}
	}
	return e.collectWireframeData(solids)
}

func (e *Engine) gmshPreviewWireframe(bins solverBinaries, solids []wire.BodyInfo) ([]float64, []int, int, error) {
	dir, err := os.MkdirTemp("", "ccx-preview")
	if err != nil {
		return nil, nil, 0, err
	}
	defer os.RemoveAll(dir)
	settings, _ := e.study()
	mesh, err := e.meshSolidBodies(bins, settings, solids, dir)
	if err != nil {
		return nil, nil, 0, err
	}
	coords, edges := tetMeshWireframe(mesh)
	return coords, edges, len(mesh.Elements), nil
}

// tetMeshWireframe flattens a TetMesh's boundary facets into model-unit coordinates and
// deduplicated line-list edge pairs.
func tetMeshWireframe(mesh *TetMesh) ([]float64, []int) {
	idToPos := make(map[int]int, len(mesh.Nodes))
	coords := make([]float64, 0, len(mesh.Nodes)*3)
	for _, n := range mesh.Nodes {
		idToPos[n.ID] = len(coords) / 3
		coords = append(coords, n.X/modelUnitMM, n.Y/modelUnitMM, n.Z/modelUnitMM)
	}
	triIdx := make([]int, 0, len(mesh.Surface)*3)
	for _, bf := range mesh.Surface {
		triIdx = append(triIdx, idToPos[bf.Corners[0]], idToPos[bf.Corners[1]], idToPos[bf.Corners[2]])
	}
	return coords, extractWireframeEdges(triIdx, 0)
}

// previewMeshAndReport runs PreviewMeshOnHost off the session goroutine and logs the outcome.
func (e *Engine) previewMeshAndReport() {
	facets, err := e.PreviewMeshOnHost()
	if err != nil {
		e.appendMonitorLog(false, wire.LogLineSpec{Text: "Mesh preview failed: " + err.Error(), Severity: types.SeverityError})
		e.reportStatus("CalculiX mesh preview failed: " + err.Error())
		return
	}
	msg := fmt.Sprintf("CalculiX mesh preview: %d surface facets across solid bodies.", facets)
	e.appendMonitorLog(false, wire.LogLineSpec{Text: msg, Severity: types.SeverityInfo})
	_, _ = e.ShowAnalysisTree()
	e.reportStatus(msg)
}

// collectWireframeData gathers merged coordinates and deduplicated line-segment indices across solids.
func (e *Engine) collectWireframeData(solids []wire.BodyInfo) ([]float64, []int, int, error) {
	var coords []float64
	var edges []int
	var facets int
	for _, b := range solids {
		f, err := e.api.Body().CalculateFacets(wire.CalculateFacetsArgs{BodyIndex: b.Index, Tolerance: facetTolerance})
		if err != nil {
			return nil, nil, 0, fmt.Errorf("calculate facets for body %d: %w", b.Index, err)
		}
		base := len(coords) / 3
		coords = append(coords, f.VertexCoordinates...)
		edges = append(edges, extractWireframeEdges(f.VertexIndices, base)...)
		facets += len(f.VertexIndices) / 3
	}
	return coords, edges, facets, nil
}

// edgePair keys an undirected mesh edge with lo <= hi for deterministic deduplication.
type edgePair struct{ lo, hi int }

// extractWireframeEdges converts 0-based triangle corner triples into deduplicated line-list pairs.
func extractWireframeEdges(triIndices []int, vertexOffset int) []int {
	seen := make(map[edgePair]bool, len(triIndices))
	out := make([]int, 0, len(triIndices)*2)
	for i := 0; i+2 < len(triIndices); i += 3 {
		corners := [3]int{triIndices[i] + vertexOffset, triIndices[i+1] + vertexOffset, triIndices[i+2] + vertexOffset}
		for k := range 3 {
			a, b := corners[k], corners[(k+1)%3]
			key := orderedEdge(a, b)
			if !seen[key] {
				seen[key] = true
				out = append(out, a, b)
			}
		}
	}
	return out
}

func orderedEdge(a, b int) edgePair {
	if a <= b {
		return edgePair{lo: a, hi: b}
	}
	return edgePair{lo: b, hi: a}
}

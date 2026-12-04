// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// meshPreviewClientID is the client-graphics group used to render the mesh wireframe overlay.
const meshPreviewClientID = "ccx.mesh.preview"

// meshPreviewColor paints the finite-element wireframe preview in Indigo-Violet accent tone.
var meshPreviewColor = []float32{0.51, 0.45, 0.98, 0.90}

// PreviewMeshOnHost tessellates all solid bodies in the active document and renders their
// unique triangle edges as a 3D wireframe mesh preview in the viewport, returning the facet count.
//
//	facets, err := eng.PreviewMeshOnHost()
func (e *Engine) PreviewMeshOnHost() (int, error) {
	solids, err := e.solidBodies()
	if err != nil {
		return 0, err
	}
	coords, edges, facets, err := e.collectWireframeData(solids)
	if err != nil {
		return 0, err
	}
	if _, err := e.api.Graphics().AddLines(meshPreviewClientID, coords, edges, meshPreviewColor); err != nil {
		return 0, fmt.Errorf("render mesh preview: %w", err)
	}
	e.recordMeshPreview(facets)
	return facets, nil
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

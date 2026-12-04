// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"os"

	"oblikovati.org/api/types"
)

// resultClientID is the client-graphics group the stress/temperature result is pushed under.
const resultClientID = "ccx.result"

// renderScalarField paints a steady-state nodal DOF-11 field (temperature or electric potential)
// over the surface using the built-in Viridis perceptual colormap and updates the 2D HUD legend.
func (e *Engine) renderScalarField(mesh *TetMesh, values map[int]float64, title, unit string) error {
	coords, indices, scalars := surfaceRenderData(mesh, values)
	lo, hi := minMaxField(values)
	if _, err := e.api.Graphics().AddNamedFloodPlot(resultClientID, coords, indices, scalars, types.ColormapViridis, 1.0); err != nil {
		return err
	}
	_, err := e.api.Graphics().SetLegend(buildViewportLegend(title, unit, lo, hi, hi))
	return err
}

// renderModeShape paints the first mode's displacement-magnitude field over the surface and
// anchors a 2D ViewportLegend HUD card in the lower-right safe zone.
func (e *Engine) renderModeShape(frdPath string, mesh *TetMesh) error {
	f, err := os.Open(frdPath)
	if err != nil {
		return fmt.Errorf("open frd: %w", err)
	}
	defer f.Close()
	disp, err := parseFirstModeDisp(f)
	if err != nil {
		return err
	}
	field := dispMagnitude(&ResultField{Disp: disp})
	coords, indices, scalars := surfaceRenderData(mesh, field)
	pk := peak(field)
	if _, err := e.api.Graphics().AddNamedFloodPlot(resultClientID, coords, indices, scalars, types.ColormapViridis, 1.0); err != nil {
		return err
	}
	_, err = e.api.Graphics().SetLegend(buildViewportLegend("Mode Shape Displacement", "mm", 0, pk, pk))
	return err
}

// renderResult paints the selected scalar field (Von Mises / displacement / principal stress)
// over the mesh surface using AddNamedFloodPlot (ColormapViridis) and updates the 2D ViewportLegend.
func (e *Engine) renderResult(mesh *TetMesh, res *ResultField, kind ResultFieldKind) (float64, string, string, error) {
	field, label, unit := computeResultField(res, kind)
	coords, indices, scalars := surfaceRenderData(mesh, field)
	lo, hi := minMaxField(field)
	pk := peak(field)
	if _, err := e.api.Graphics().AddNamedFloodPlot(resultClientID, coords, indices, scalars, types.ColormapViridis, 1.0); err != nil {
		return 0, "", "", err
	}
	if _, err := e.api.Graphics().SetLegend(buildViewportLegend(legendTitleForField(kind), unit, lo, hi, pk)); err != nil {
		return 0, "", "", err
	}
	return pk, label, unit, nil
}

// surfaceRenderData flattens the mesh surface into (coords, triangle-indices, per-vertex scalar)
// arrays in host model units.
func surfaceRenderData(mesh *TetMesh, vm map[int]float64) ([]float64, []int, []float64) {
	index := mesh.nodeByID()
	slot := make(map[int]int)
	var coords []float64
	var scalars []float64
	var indices []int
	for _, bf := range mesh.Surface {
		for _, nid := range bf.Corners {
			if _, ok := slot[nid]; !ok {
				slot[nid] = len(coords) / 3
				n := index[nid]
				coords = append(coords, n.X/modelUnitMM, n.Y/modelUnitMM, n.Z/modelUnitMM)
				scalars = append(scalars, vm[nid])
			}
			indices = append(indices, slot[nid])
		}
	}
	return coords, indices, scalars
}

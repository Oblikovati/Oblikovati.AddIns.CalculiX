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

// renderModeShape paints the first mode's displacement-magnitude field over the surface,
// applying DeformScale if non-zero, and caches all modes for interactive switching (#66).
func (e *Engine) renderModeShape(frdPath string, mesh *TetMesh, deformScale float64) error {
	f, err := os.Open(frdPath)
	if err != nil {
		return fmt.Errorf("open frd: %w", err)
	}
	defer f.Close()
	modes, err := parseAllModesDisp(f)
	if err != nil {
		return err
	}
	e.cacheModes(mesh, modes)
	return e.renderModeDisp(mesh, modes[0], deformScale, 1)
}

// RenderMode switches the viewport to eigenmode index modeIdx (0-based) from the cached
// modal results without re-solving CalculiX (#66).
func (e *Engine) RenderMode(modeIdx int) error {
	e.mu.Lock()
	mesh, modes := e.cachedMesh, e.cachedModes
	settings, _ := projectAnalysis(e.analysis)
	e.mu.Unlock()
	if mesh == nil || modeIdx < 0 || modeIdx >= len(modes) {
		return fmt.Errorf("mode %d unavailable (have %d cached modes)", modeIdx, len(modes))
	}
	return e.renderModeDisp(mesh, modes[modeIdx], settings.DeformScale, modeIdx+1)
}

// RenderStep switches the viewport to increment stepIdx (0-based) from cached multi-step
// results without re-solving CalculiX (#66).
func (e *Engine) RenderStep(stepIdx int) error {
	e.mu.Lock()
	mesh, res, yieldMPa := e.cachedMesh, e.cachedRes, e.cachedYieldMPa
	settings, _ := projectAnalysis(e.analysis)
	e.mu.Unlock()
	if mesh == nil || res == nil || stepIdx < 0 || stepIdx >= len(res.Steps) {
		return fmt.Errorf("step %d unavailable", stepIdx)
	}
	st := res.Steps[stepIdx]
	stepRes := &ResultField{
		Disp: st.Disp, Stress: st.Stress, Temp: st.Temp,
		Strain: st.Strain, PEEQ: st.PEEQ, Flux: st.Flux, Force: st.Force,
	}
	_, _, _, err := e.renderResult(mesh, stepRes, settings.ResultField, settings.DeformScale, yieldMPa)
	return err
}

// RerenderCachedResult re-paints the cached static/coupled result with the current
// ResultField and DeformScale without re-meshing or re-solving (#66).
func (e *Engine) RerenderCachedResult() error {
	e.mu.Lock()
	mesh, res, yieldMPa := e.cachedMesh, e.cachedRes, e.cachedYieldMPa
	settings, _ := projectAnalysis(e.analysis)
	e.mu.Unlock()
	if mesh == nil || res == nil {
		return nil
	}
	_, _, _, err := e.renderResult(mesh, res, settings.ResultField, settings.DeformScale, yieldMPa)
	return err
}

func (e *Engine) renderModeDisp(mesh *TetMesh, disp map[int][3]float64, deformScale float64, modeNum int) error {
	field := dispMagnitude(&ResultField{Disp: disp})
	coords, indices, scalars := surfaceRenderDataDeformed(mesh, field, disp, deformScale)
	pk := peak(field)
	if _, err := e.api.Graphics().AddNamedFloodPlot(resultClientID, coords, indices, scalars, types.ColormapViridis, 1.0); err != nil {
		return err
	}
	title := fmt.Sprintf("Mode %d Displacement", modeNum)
	_, err := e.api.Graphics().SetLegend(buildViewportLegend(title, "mm", 0, pk, pk))
	return err
}

// renderResult paints the selected scalar field over the (optionally deformed) mesh surface
// using AddNamedFloodPlot (ColormapViridis) and updates the 2D ViewportLegend (#66, #67).
func (e *Engine) renderResult(mesh *TetMesh, res *ResultField, kind ResultFieldKind, deformScale, yieldMPa float64) (float64, string, string, error) {
	field, label, unit := computeResultFieldWithYield(res, kind, yieldMPa)
	coords, indices, scalars := surfaceRenderDataDeformed(mesh, field, res.Disp, deformScale)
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

// surfaceRenderData flattens the undeformed mesh surface into (coords, indices, scalars)
// in host model units.
func surfaceRenderData(mesh *TetMesh, vm map[int]float64) ([]float64, []int, []float64) {
	return surfaceRenderDataDeformed(mesh, vm, nil, 0)
}

// surfaceRenderDataDeformed flattens the mesh surface into (coords, indices, scalars) in
// host model units, displacing each vertex by deformScale * disp[nid] (mm) when active (#66).
func surfaceRenderDataDeformed(mesh *TetMesh, vm map[int]float64, disp map[int][3]float64, deformScale float64) ([]float64, []int, []float64) {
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
				x, y, z := n.X, n.Y, n.Z
				if deformScale != 0 && len(disp) > 0 {
					u := disp[nid]
					x += u[0] * deformScale
					y += u[1] * deformScale
					z += u[2] * deformScale
				}
				coords = append(coords, x/modelUnitMM, y/modelUnitMM, z/modelUnitMM)
				scalars = append(scalars, vm[nid])
			}
			indices = append(indices, slot[nid])
		}
	}
	return coords, indices, scalars
}

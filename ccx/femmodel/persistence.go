// SPDX-License-Identifier: GPL-2.0-only

package femmodel

import (
	"encoding/json"
	"fmt"
)

// analysisSnapshot is the versioned JSON representation of an Analysis aggregate (#68).
type analysisSnapshot struct {
	Version     int                `json:"version"`
	Solver      SolverObject       `json:"solver"`
	Mesh        MeshObject         `json:"mesh"`
	Materials   []MaterialObject   `json:"materials"`
	Results     []ResultObject     `json:"results"`
	Constraints []ConstraintObject `json:"constraints,omitempty"`
	Load        LoadDefaults       `json:"load"`
	Support     SupportDefaults    `json:"support"`
	Thermal     ThermalDefaults    `json:"thermal"`
	EM          EMDefaults         `json:"em"`
}

const snapshotVersion = 1

// MarshalJSON serializes the full Analysis aggregate (solver, mesh, materials, results,
// constraints, and regime defaults) so FEA studies persist across save/close (#68).
func (a *Analysis) MarshalJSON() ([]byte, error) {
	snap := analysisSnapshot{
		Version:     snapshotVersion,
		Solver:      a.solver,
		Mesh:        a.mesh,
		Materials:   a.materials,
		Results:     a.results,
		Constraints: a.constraints,
		Load:        a.load,
		Support:     a.support,
		Thermal:     a.thermal,
		EM:          a.em,
	}
	return json.Marshal(snap)
}

// UnmarshalAnalysis restores an Analysis aggregate from JSON, upholding aggregate invariants
// (at least one material and one primary result, valid unique IDs, #68).
func UnmarshalAnalysis(data []byte) (*Analysis, error) {
	var snap analysisSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("unmarshal analysis: %w", err)
	}
	a := NewDefaultAnalysis()
	a.SetSolver(snap.Solver)
	a.SetMesh(snap.Mesh)
	a.SetLoad(snap.Load)
	a.SetSupport(snap.Support)
	a.SetThermal(snap.Thermal)
	a.SetEM(snap.EM)
	restoreMaterials(a, snap.Materials)
	restoreResults(a, snap.Results)
	restoreConstraints(a, snap.Constraints)
	return a, nil
}

func restoreMaterials(a *Analysis, mats []MaterialObject) {
	if len(mats) == 0 {
		return
	}
	a.materials = nil
	a.nextMat = 0
	for _, m := range mats {
		added := a.AddMaterial(m.Name(), m.YoungGPa, m.Poisson, m.DensityGCm3, m.YieldMPa, m.ScopeAll)
		m.id, m.name = added.id, added.name
		a.materials[len(a.materials)-1] = m
	}
}

func restoreResults(a *Analysis, results []ResultObject) {
	if len(results) == 0 {
		return
	}
	a.results = nil
	a.nextResult = 0
	for _, r := range results {
		a.AddResult(r.Field, r.DeformScale)
	}
}

func restoreConstraints(a *Analysis, cons []ConstraintObject) {
	a.ClearConstraints()
	for i, c := range cons {
		name := c.Name()
		if name == "" {
			name = fmt.Sprintf("C%d", i)
		}
		a.AddConstraint(name, c)
	}
}

// RemoveConstraint deletes the constraint at index idx (0-based), returning false if out of range (#68).
func (a *Analysis) RemoveConstraint(idx int) bool {
	if idx < 0 || idx >= len(a.constraints) {
		return false
	}
	a.constraints = append(a.constraints[:idx], a.constraints[idx+1:]...)
	return true
}

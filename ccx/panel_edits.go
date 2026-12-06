// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "strings"

// applyPanelEdit writes one edited study parameter back into the engine, keyed by control id.
// View-only result edits (result_field, deform_scale) re-render cached results without
// marking the study dirty (#66).
func (e *Engine) applyPanelEdit(controlID, value string) {
	e.mu.Lock()
	isViewOnly := controlID == "result_field" || controlID == "deform_scale"
	changed := e.routePanelEditLocked(controlID, value)
	hasCache := e.cachedRes != nil && e.cachedMesh != nil
	hasHost := e.host != nil
	if changed && (!isViewOnly || !hasCache) {
		e.markStudyDirtyLocked()
	}
	e.mu.Unlock()
	if changed && isViewOnly && hasCache && hasHost {
		e.goRun(func() { _ = e.RerenderCachedResult() })
	}
}

func (e *Engine) routePanelEditLocked(controlID, value string) bool {
	if e.applySolverEdit(controlID, value) {
		return true
	}
	if e.applyMeshAggEdit(controlID, value) {
		return true
	}
	if e.applyResultAggEdit(controlID, value) {
		return true
	}
	return e.applyMaterialOrLoadEdit(controlID, value)
}

// applySolverEdit routes analysis/eigenmodes/transient_time to the Analysis.Solver aggregate.
func (e *Engine) applySolverEdit(controlID, value string) bool {
	sv := e.analysis.Solver()
	switch controlID {
	case "analysis":
		sv.AnalysisType = strings.TrimSpace(value)
	case "eigenmodes":
		sv.Eigenmodes = int(panelNum(value, float64(sv.Eigenmodes)))
	case "transient_time":
		sv.TransientTimeS = panelNum(value, sv.TransientTimeS)
	default:
		return false
	}
	e.analysis.SetSolver(sv)
	return true
}

// applyMeshAggEdit routes mesh_size/element_order to the Analysis.Mesh aggregate.
func (e *Engine) applyMeshAggEdit(controlID, value string) bool {
	m := e.analysis.Mesh()
	switch controlID {
	case "mesh_size":
		m.MaxSizeMM = panelNum(value, m.MaxSizeMM)
	case "element_order":
		m.Quadratic = parseElementOrder(value, elementOrder(m.Quadratic)) == QuadraticTet
	default:
		return false
	}
	e.analysis.SetMesh(m)
	return true
}

// applyResultAggEdit routes result_field/deform_scale to the Analysis.PrimaryResult aggregate.
func (e *Engine) applyResultAggEdit(controlID, value string) bool {
	r, ok := e.analysis.PrimaryResult()
	if !ok {
		return false
	}
	switch controlID {
	case "result_field":
		r.Field = strings.TrimSpace(value)
	case "deform_scale":
		r.DeformScale = panelNum(value, r.DeformScale)
	default:
		return false
	}
	e.analysis.SetPrimaryResult(r)
	return true
}

// applyMaterialOrLoadEdit handles the material, load, and constraint-builder control edits.
func (e *Engine) applyMaterialOrLoadEdit(controlID, value string) bool {
	if controlID == "constraint_type" {
		e.builderKind = ConstraintKind(strings.TrimSpace(value))
		return true
	}
	if controlID == "load_type" {
		// Selecting a global load_type releases builderKind so the matching load input
		// (force/pressure/gravity/centrifugal/etc.) becomes visible again (#68).
		e.builderKind = ""
	}
	if e.applyMaterialEdit(controlID, value) {
		return true
	}
	if e.applyAggLoadEdit(controlID, value) {
		return true
	}
	return e.applyLoadEdit(controlID, value)
}

func (e *Engine) applyMaterialEdit(controlID, value string) bool {
	if e.applyAggMechanicalMatEdit(controlID, value) {
		return true
	}
	if e.applyAggThermalMatEdit(controlID, value) {
		return true
	}
	return e.applyAggEMHyperMatEdit(controlID, value)
}

func (e *Engine) applyAggMechanicalMatEdit(controlID, value string) bool {
	mat, ok := e.analysis.DefaultMaterial()
	if !ok {
		return false
	}
	switch controlID {
	case "young":
		mat.YoungGPa = panelNum(value, mat.YoungGPa)
	case "poisson":
		mat.Poisson = panelNum(value, mat.Poisson)
	case "yield":
		mat.YieldMPa = panelNum(value, mat.YieldMPa)
	case "density":
		mat.DensityGCm3 = panelNum(value, mat.DensityGCm3)
	default:
		return false
	}
	e.analysis.SetDefaultMaterial(mat)
	return true
}

func (e *Engine) applyAggThermalMatEdit(controlID, value string) bool {
	mat, ok := e.analysis.DefaultMaterial()
	if !ok {
		return false
	}
	switch controlID {
	case "alpha":
		mat.ThermalAlpha = panelNum(value, mat.ThermalAlpha)
	case "conductivity":
		mat.Conductivity = panelNum(value, mat.Conductivity)
	case "specific_heat":
		mat.SpecificHeat = panelNum(value, mat.SpecificHeat)
	default:
		return false
	}
	e.analysis.SetDefaultMaterial(mat)
	return true
}

func (e *Engine) applyAggEMHyperMatEdit(controlID, value string) bool {
	mat, ok := e.analysis.DefaultMaterial()
	if !ok {
		return false
	}
	switch controlID {
	case "elec_sigma":
		mat.ElectricalSigma = panelNum(value, mat.ElectricalSigma)
	case "material_model":
		mat.MaterialModel = strings.TrimSpace(value)
	case "neo_c10":
		mat.NeoHookeC10 = panelNum(value, mat.NeoHookeC10)
	case "neo_d1":
		mat.NeoHookeD1 = panelNum(value, mat.NeoHookeD1)
	case "young_hot":
		mat.YoungHotGPa = panelNum(value, mat.YoungHotGPa)
	case "hot_temp":
		mat.HotTempK = panelNum(value, mat.HotTempK)
	default:
		return false
	}
	e.analysis.SetDefaultMaterial(mat)
	return true
}

func (e *Engine) applyAggLoadEdit(controlID, value string) bool {
	if e.applyAggLoadScalarEdit(controlID, value) {
		return true
	}
	ld := e.analysis.Load()
	switch controlID {
	case "load_type":
		ld.LoadType = strings.TrimSpace(value)
	case "hydro_gradient":
		ld.HydroGradientMPaMM = panelNum(value, ld.HydroGradientMPaMM)
	case "hydro_surface":
		ld.HydroSurfaceZ = panelNum(value, ld.HydroSurfaceZ)
	default:
		return false
	}
	e.analysis.SetLoad(ld)
	return true
}

func (e *Engine) applyAggLoadScalarEdit(controlID, value string) bool {
	ld := e.analysis.Load()
	switch controlID {
	case "load":
		ld.LoadN = panelNum(value, ld.LoadN)
	case "pressure":
		ld.PressureMPa = panelNum(value, ld.PressureMPa)
	case "gravity":
		ld.GravityG = panelNum(value, ld.GravityG)
	case "rotation":
		ld.RotationRadS = panelNum(value, ld.RotationRadS)
	case "displacement":
		ld.DisplacementMM = panelNum(value, ld.DisplacementMM)
	default:
		return false
	}
	e.analysis.SetLoad(ld)
	return true
}

func (e *Engine) applyAggSupportEdit(controlID, value string) bool {
	sup := e.analysis.Support()
	switch controlID {
	case "support_type":
		sup.SupportType = strings.TrimSpace(value)
	case "spring_stiffness":
		sup.SpringStiffMM = panelNum(value, sup.SpringStiffMM)
	default:
		return false
	}
	e.analysis.SetSupport(sup)
	return true
}

func (e *Engine) applyLoadEdit(controlID, value string) bool {
	if e.applyAggSupportEdit(controlID, value) {
		return true
	}
	if e.applyAggThermalEdit(controlID, value) {
		return true
	}
	if e.applyAggStudySwitchEdit(controlID, value) {
		return true
	}
	return e.applyAggEMEdit(controlID, value)
}

func (e *Engine) applyAggThermalEdit(controlID, value string) bool {
	if e.applyAggThermalModeEdit(controlID, value) {
		return true
	}
	th := e.analysis.Thermal()
	switch controlID {
	case "delta_t":
		th.DeltaK = panelNum(value, th.DeltaK)
	case "cold_temp":
		th.ColdTempK = panelNum(value, th.ColdTempK)
	case "heat_flux":
		th.HeatFluxQ = panelNum(value, th.HeatFluxQ)
	case "heat_drive":
		th.HeatDriveMode = strings.TrimSpace(value)
	default:
		return false
	}
	e.analysis.SetThermal(th)
	return true
}

func (e *Engine) applyAggThermalModeEdit(controlID, value string) bool {
	th := e.analysis.Thermal()
	switch controlID {
	case "film_coeff":
		th.FilmCoeff = panelNum(value, th.FilmCoeff)
	case "sink_temp":
		th.SinkTempK = panelNum(value, th.SinkTempK)
	case "body_heat":
		th.BodyHeatRate = panelNum(value, th.BodyHeatRate)
	case "emissivity":
		th.Emissivity = panelNum(value, th.Emissivity)
	case "rad_ambient":
		th.RadAmbientK = panelNum(value, th.RadAmbientK)
	default:
		return false
	}
	e.analysis.SetThermal(th)
	return true
}

func (e *Engine) applyAggStudySwitchEdit(controlID, value string) bool {
	sv := e.analysis.Solver()
	switch controlID {
	case "body_scope":
		sv.BodyScope = strings.TrimSpace(value)
	case "contact_mode":
		sv.ContactMode = strings.TrimSpace(value) == "contact"
	case "friction":
		sv.FrictionMu = panelNum(value, sv.FrictionMu)
	default:
		return false
	}
	e.analysis.SetSolver(sv)
	return true
}

func (e *Engine) applyAggEMEdit(controlID, value string) bool {
	em := e.analysis.EM()
	switch controlID {
	case "voltage":
		em.VoltageV = panelNum(value, em.VoltageV)
	case "em_drive":
		em.EMDriveMode = strings.TrimSpace(value)
	case "current_density":
		em.CurrentDensity = panelNum(value, em.CurrentDensity)
	default:
		return false
	}
	e.analysis.SetEM(em)
	return true
}

// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "fmt"

// buildModel assembles the analysis model from the settings, mesh, per-body materials, and
// face bindings.
func buildModel(settings StudySettings, mesh *TetMesh, groups *FaceGroups, faces []string, materials []MaterialProps) *AnalysisModel {
	m := &AnalysisModel{
		Analysis:       settings.Analysis,
		Mesh:           mesh,
		Material:       materials[0],
		Sections:       buildSections(mesh, materials),
		EigenmodeCount: settings.eigenmodeCount(),
		ResultField:    settings.ResultField,
	}
	applyInterfaces(m, settings, mesh)
	if applyFieldAnalysisBCs(m, settings, groups, faces) {
		return m
	}
	specs := settings.Constraints
	if len(specs) == 0 {
		specs = defaultConstraints(settings, faces)
	}
	resolveSpecs(specs, &ResolveContext{Model: m, Mesh: mesh, Groups: groups})
	return m
}

// applyFieldAnalysisBCs applies the boundary conditions for DOF-11 field analyses.
func applyFieldAnalysisBCs(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) bool {
	switch settings.Analysis {
	case AnalysisHeatTransfer:
		applyThermalBCs(m, settings, groups, faces)
	case AnalysisElectromagnetic:
		applyElectrostaticBCs(m, settings, groups, faces)
	case AnalysisCoupledThermal:
		applyCoupledThermal(m, settings, groups, faces)
	default:
		return false
	}
	return true
}

// applyInterfaces binds touching body interfaces as either unilateral contact or bonded *TIE.
func applyInterfaces(m *AnalysisModel, settings StudySettings, mesh *TetMesh) {
	if !settings.ContactMode {
		m.Ties = detectTies(mesh)
		return
	}
	m.Contacts = detectContacts(mesh, settings.FrictionMu, contactPenaltyStiffness(m, mesh))
}

// buildSections groups merged mesh elements by source body into per-body material sections.
func buildSections(mesh *TetMesh, materials []MaterialProps) []MaterialSection {
	byBody := map[int][]int{}
	for _, el := range mesh.Elements {
		byBody[el.Body] = append(byBody[el.Body], el.ID)
	}
	var sections []MaterialSection
	for body := range len(materials) {
		ids := byBody[body]
		if len(ids) == 0 {
			continue
		}
		sections = append(sections, MaterialSection{
			ElsetName:  fmt.Sprintf("Eb%d", body),
			Material:   materials[body],
			ElementIDs: ids,
		})
	}
	return sections
}

func applyCoupledThermal(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) {
	cold := groups.Nodes[faces[0]]
	m.Fixed = []FixedConstraint{{Name: "FIX", Nodes: cold, DOFLow: 1, DOFHigh: 3}}
	hot := subtractInts(dedupeInts(faceNodes(groups, faces[1:])), cold)
	m.Temperatures = []TemperatureBC{
		{Name: "TCOLD", Nodes: cold, TempK: settings.ColdTempK},
		{Name: "THOT", Nodes: hot, TempK: settings.ColdTempK + settings.DeltaK},
	}
	m.InitialTempK = settings.ColdTempK
	if settings.TransientTimeS > 0 {
		m.Transient = &TransientStep{IncrementS: settings.TransientTimeS / 10, TotalS: settings.TransientTimeS}
	}
	// Resolve any explicit mechanical constraints alongside the coupled thermal BCs (#62).
	if len(settings.Constraints) > 0 {
		resolveSpecs(settings.Constraints, &ResolveContext{Model: m, Mesh: m.Mesh, Groups: groups})
	}
}

func applyThermalBCs(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) {
	m.Temperatures = []TemperatureBC{{Name: "TEMP", Nodes: groups.Nodes[faces[0]], TempK: settings.ColdTempK}}
	ef := faceElemFaces(groups, faces[1:])
	switch settings.HeatDriveMode {
	case HeatDriveFilm:
		m.Films = []FilmBC{{Name: "FILM", Faces: ef, Coeff: settings.FilmCoeff, SinkTempK: settings.SinkTempK}}
	case HeatDriveBody:
		m.Temperatures = append(m.Temperatures, TemperatureBC{Name: "TEMP2", Nodes: dedupeInts(faceNodes(groups, faces[1:])), TempK: settings.ColdTempK})
		m.BodyHeat = &BodyHeat{Rate: settings.BodyHeatRate}
	case HeatDriveRadiation:
		m.Radiations = []RadiationBC{{Name: "RAD", Faces: ef, Emissivity: settings.Emissivity, AmbientK: settings.RadAmbientK}}
		m.InitialTempK = settings.ColdTempK
	default:
		m.HeatFluxes = []HeatFlux{{Name: "FLUX", Faces: ef, Flux: settings.HeatFluxQ}}
	}
}

func faceElemFaces(groups *FaceGroups, keys []string) []ElemFace {
	var ef []ElemFace
	for _, key := range keys {
		ef = append(ef, groups.ElemFaces[key]...)
	}
	return ef
}

func faceNodes(groups *FaceGroups, keys []string) []int {
	var nodes []int
	for _, key := range keys {
		nodes = append(nodes, groups.Nodes[key]...)
	}
	return nodes
}

func applyElectrostaticBCs(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) {
	switch settings.EMDriveMode {
	case EMCurrent:
		applyCurrentDrive(m, settings, groups, faces)
	case EMElectrostatic:
		m.Electrostatic = true
		applyVoltageDrive(m, settings, groups, faces)
	default:
		applyVoltageDrive(m, settings, groups, faces)
	}
}

func applyVoltageDrive(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) {
	high := groups.Nodes[faces[0]]
	ground := subtractInts(dedupeInts(faceNodes(groups, faces[1:])), high)
	m.Temperatures = []TemperatureBC{
		{Name: "VHIGH", Nodes: high, TempK: settings.VoltageV},
		{Name: "VGND", Nodes: ground, TempK: 0},
	}
}

func applyCurrentDrive(m *AnalysisModel, settings StudySettings, groups *FaceGroups, faces []string) {
	m.Temperatures = []TemperatureBC{{Name: "VGND", Nodes: groups.Nodes[faces[0]], TempK: 0}}
	ef := faceElemFaces(groups, faces[1:])
	m.HeatFluxes = []HeatFlux{{Name: "ICURR", Faces: ef, Flux: settings.CurrentDensity}}
}

func minFaces(load LoadType) int {
	if isBodyLoad(load) {
		return 1
	}
	return 2
}

func isBodyLoad(load LoadType) bool {
	return load == LoadGravity || load == LoadCentrifugal
}

func loadHint(load LoadType) string {
	if isBodyLoad(load) {
		return " (the load acts over the whole body)"
	}
	return ", the rest carry the load"
}

func dedupeInts(ids []int) []int {
	seen := make(map[int]bool, len(ids))
	out := ids[:0:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// subtractInts removes any id present in exclude from ids, preventing overlapping *BOUNDARY
// cards on shared edges between adjacent Dirichlet faces (#62).
func subtractInts(ids, exclude []int) []int {
	if len(exclude) == 0 {
		return ids
	}
	drop := make(map[int]bool, len(exclude))
	for _, id := range exclude {
		drop[id] = true
	}
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if !drop[id] {
			out = append(out, id)
		}
	}
	return out
}

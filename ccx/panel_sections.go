// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// inspectorControls constructs the three Study Inspector PanelAccordion sections:
// Regime & Material, Boundary Condition, and Mesh & Results.
func inspectorControls(st inspectorState) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		regimeAndMaterialAccordion(st),
		boundaryConditionAccordion(st),
		meshAndResultsAccordion(st),
	}
}

func regimeAndMaterialAccordion(st inspectorState) wire.PanelControlSpec {
	s := st.Settings
	children := append(regimeControls(st), materialControls(s)...)
	children = append(children, interfaceControls(s)...)
	return accordionControl("acc_regime_material", "Regime & Material", children)
}

func regimeControls(st inspectorState) []wire.PanelControlSpec {
	s := st.Settings
	return []wire.PanelControlSpec{
		visControl(client.PanelDropdown("analysis", "Analysis regime", analysisTypeOptions(), string(s.Analysis)), true),
		unitBox("eigenmodes", "Mode count", formatNum(float64(s.Eigenmodes)), "", showEigenmodes(s)),
		readoutControl("first_mode_hz", "Fundamental mode", formatReadoutVal(st.Solved, st.FirstModeHz), "Hz", showFirstModeHz(s)),
		unitBox("transient_time", "Transient time", formatNum(s.TransientTimeS), "s", showTransientInputs(s)),
	}
}

func materialControls(s StudySettings) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		visControl(client.PanelDropdown("material_model", "Material model", materialModelOptions(), string(materialModelOrDefault(s.MaterialModel))), true),
		unitBox("young", "Young's modulus", formatNum(s.YoungGPa), "GPa", true),
		unitBox("poisson", "Poisson's ratio", formatNum(s.Poisson), "", true),
		unitBox("yield", "Yield stress", formatNum(s.YieldMPa), "MPa", true),
		unitBox("density", "Density", formatNum(s.DensityGCm3), "g/cm³", true),
		unitBox("neo_c10", "Neo-Hookean C10", formatNum(s.NeoHookeC10), "MPa", showNeoHookeInputs(s)),
		unitBox("neo_d1", "Neo-Hookean D1", formatNum(s.NeoHookeD1), "1/MPa", showNeoHookeInputs(s)),
		unitBox("young_hot", "Hot Young's modulus", formatNum(s.YoungHotGPa), "GPa", showThermalMatInputs(s)),
		unitBox("hot_temp", "Hot temperature", formatNum(s.HotTempK), "K", showThermalMatInputs(s)),
		unitBox("alpha", "Thermal expansion", formatNum(s.ThermalAlpha), "1/K", showThermalMatInputs(s)),
		unitBox("conductivity", "Thermal conductivity", formatNum(s.Conductivity), "W/(m·K)", showConductivityInput(s)),
		unitBox("specific_heat", "Specific heat", formatNum(s.SpecificHeat), "mJ/(t·K)", showTransientInputs(s)),
		unitBox("elec_sigma", "Electrical conductivity", formatNum(s.ElectricalSigma), "S/mm", showEMInputs(s)),
	}
}

func interfaceControls(s StudySettings) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		visControl(client.PanelDropdown("body_scope", "Body scope", bodyScopeOptions(), string(bodyScopeOrDefault(s.BodyScope))), true),
		visControl(client.PanelDropdown("contact_mode", "Body interfaces", contactModeOptions(), contactModeLabel(s.ContactMode)), true),
		unitBox("friction", "Friction coefficient", formatNum(s.FrictionMu), "", s.ContactMode),
	}
}

func boundaryConditionAccordion(st inspectorState) wire.PanelControlSpec {
	s := st.Settings
	children := []wire.PanelControlSpec{
		scopedFaceReferenceList(st.ScopedFaces),
		visControl(client.PanelDropdown("constraint_type", "Constraint type", constraintKindOptions(), string(builderKindOrDefault(s.BuilderKind))), true),
		client.PanelLabel("constraint_count", "Constraints added: "+strconv.Itoa(len(s.Constraints))),
		visControl(client.PanelDropdown("support_type", "Support face", supportTypeOptions(), string(supportTypeOrDefault(s.SupportType))), showMechanicalBCs(s)),
		unitBox("spring_stiffness", "Spring stiffness", formatNum(s.SpringStiffMM), "N/mm", showSpringInput(s)),
	}
	children = append(children, mechanicalLoadControls(s)...)
	children = append(children, thermalBCControls(s)...)
	children = append(children, emBCControls(s)...)
	return accordionControl("acc_boundary_condition", "Boundary Condition", children)
}

func scopedFaceReferenceList(rawFaces []string) wire.PanelControlSpec {
	rows := make([]wire.PanelReferenceRow, len(rawFaces))
	for i, key := range rawFaces {
		rows[i] = wire.PanelReferenceRow{
			Ref:   encodeFaceSelectionRef(key),
			Label: fmt.Sprintf("Face %d", i+1),
		}
	}
	ctrl := client.PanelReferenceList(ScopedFacesControlID, "Scoped faces", []string{"face"}, rows)
	ctrl.Placeholder = "Pick B-rep faces in viewport"
	ctrl.Visible = boolPtr(true)
	return ctrl
}

func mechanicalLoadControls(s StudySettings) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		visControl(client.PanelDropdown("load_type", "Load mode", loadTypeOptions(), string(loadTypeOrDefault(s.LoadType))), showLoadTypeSelector(s)),
		unitBox("load", "Applied force", formatNum(s.LoadN), "N", showForceInput(s)),
		unitBox("pressure", "Surface pressure", formatNum(s.PressureMPa), "MPa", showPressureInput(s)),
		unitBox("hydro_gradient", "Hydrostatic gradient", formatNum(s.HydroGradientMPaMM), "MPa/mm", showHydroInputs(s)),
		unitBox("hydro_surface", "Fluid surface Z", formatNum(s.HydroSurfaceZ), "mm", showHydroInputs(s)),
		unitBox("gravity", "Gravity factor", formatNum(s.GravityG), "g", showGravityInput(s)),
		unitBox("rotation", "Angular velocity", formatNum(s.RotationRadS), "rad/s", showRotationInput(s)),
		unitBox("displacement", "Enforced displacement", formatNum(s.DisplacementMM), "mm", showDisplacementInput(s)),
	}
}

func thermalBCControls(s StudySettings) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		unitBox("delta_t", "Temperature change ΔT", formatNum(s.DeltaK), "K", showThermalDeltaInput(s)),
		unitBox("cold_temp", "Prescribed temperature", formatNum(s.ColdTempK), "K", showThermalBCInputs(s)),
		visControl(client.PanelDropdown("heat_drive", "Heat drive", heatDriveOptions(), string(heatDriveOrDefault(s.HeatDriveMode))), s.Analysis == AnalysisHeatTransfer),
		unitBox("heat_flux", "Surface heat flux", formatNum(s.HeatFluxQ), "mW/mm²", showFluxInput(s)),
		unitBox("film_coeff", "Film coefficient", formatNum(s.FilmCoeff), "mW/(mm²·K)", showFilmInputs(s)),
		unitBox("sink_temp", "Ambient sink temp", formatNum(s.SinkTempK), "K", showFilmInputs(s)),
		unitBox("body_heat", "Volumetric heat", formatNum(s.BodyHeatRate), "mW/mm³", showBodyHeatInput(s)),
		unitBox("emissivity", "Surface emissivity", formatNum(s.Emissivity), "", showRadiationInputs(s)),
		unitBox("rad_ambient", "Radiation ambient", formatNum(s.RadAmbientK), "K", showRadiationInputs(s)),
	}
}

func emBCControls(s StudySettings) []wire.PanelControlSpec {
	showEM := showEMInputs(s)
	return []wire.PanelControlSpec{
		visControl(client.PanelDropdown("em_drive", "EM excitation", emDriveOptions(), string(emDriveOrDefault(s.EMDriveMode))), showEM),
		unitBox("voltage", "Applied potential", formatNum(s.VoltageV), "V", showEM && emDriveOrDefault(s.EMDriveMode) == EMVoltage),
		unitBox("current_density", "Current density", formatNum(s.CurrentDensity), "A/mm²", showEM && s.EMDriveMode == EMCurrent),
	}
}

func meshAndResultsAccordion(st inspectorState) wire.PanelControlSpec {
	s := st.Settings
	return accordionControl("acc_mesh_results", "Mesh & Results", []wire.PanelControlSpec{
		unitBox("mesh_size", "Max element size", formatNum(s.MeshSizeMM), "mm", true),
		visControl(client.PanelDropdown("element_order", "Element order", elementOrderOptions(), elementOrderLabel(s.ElementOrder)), true),
		visControl(client.PanelDropdown("result_field", "Result field", resultFieldOptions(), string(s.ResultField)), true),
		unitBox("deform_scale", "Deformation scale", formatNum(s.DeformScale), "", true),
		readoutControl("peak_readout", "Peak stress", formatReadoutVal(st.Solved, st.PeakMPa), "MPa", true),
	})
}

func accordionControl(id, title string, children []wire.PanelControlSpec) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:     types.PanelAccordion,
		ID:       id,
		Title:    title,
		Visible:  boolPtr(true),
		Children: children,
	}
}

func unitBox(id, text, val, unit string, visible bool) wire.PanelControlSpec {
	ctrl := client.PanelValueEditor(id, text, val)
	ctrl.Unit = unit
	ctrl.Visible = boolPtr(visible)
	return ctrl
}

func readoutControl(id, text, val, unit string, visible bool) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:    types.PanelReadout,
		ID:      id,
		Text:    text,
		Value:   val,
		Unit:    unit,
		Visible: boolPtr(visible),
	}
}

func visControl(ctrl wire.PanelControlSpec, visible bool) wire.PanelControlSpec {
	ctrl.Visible = boolPtr(visible)
	return ctrl
}

func constraintKindOptions() []string {
	kinds := builderKinds()
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}

func bodyScopeOrDefault(scope BodyScope) BodyScope {
	if scope == "" {
		return BodyScopeAll
	}
	return scope
}

func contactModeOptions() []string { return []string{"bonded", "contact"} }

func contactModeLabel(contact bool) string {
	if contact {
		return "contact"
	}
	return "bonded"
}

func materialModelOrDefault(m MaterialModel) MaterialModel {
	if m == "" {
		return MaterialLinear
	}
	return m
}

func supportTypeOrDefault(t SupportType) SupportType {
	if t == "" {
		return SupportFixed
	}
	return t
}

func loadTypeOrDefault(t LoadType) LoadType {
	if t == "" {
		return LoadForce
	}
	return t
}

func heatDriveOrDefault(h HeatDrive) HeatDrive {
	if h == "" {
		return HeatDriveFlux
	}
	return h
}

func emDriveOrDefault(d EMDrive) EMDrive {
	if d == "" {
		return EMVoltage
	}
	return d
}

func elementOrderOptions() []string { return []string{"linear (C3D4)", "quadratic (C3D10)"} }

func elementOrderLabel(o ElementOrder) string {
	if o == LinearTet {
		return "linear (C3D4)"
	}
	return "quadratic (C3D10)"
}

func parseElementOrder(value string, fallback ElementOrder) ElementOrder {
	switch {
	case strings.HasPrefix(value, "linear"):
		return LinearTet
	case strings.HasPrefix(value, "quadratic"):
		return QuadraticTet
	default:
		return fallback
	}
}

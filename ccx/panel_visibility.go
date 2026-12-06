// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func showEigenmodes(s StudySettings) bool {
	return s.Analysis == AnalysisFrequency || s.Analysis == AnalysisBuckling
}

func showFirstModeHz(s StudySettings) bool {
	return s.Analysis == AnalysisFrequency
}

func showTransientInputs(s StudySettings) bool {
	return s.Analysis == AnalysisCoupledThermal
}

func showNeoHookeInputs(s StudySettings) bool {
	return materialModelOrDefault(s.MaterialModel) == MaterialNeoHooke
}

func showThermalMatInputs(s StudySettings) bool {
	return s.Analysis == AnalysisThermomech || s.Analysis == AnalysisCoupledThermal
}

func showConductivityInput(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer || s.Analysis == AnalysisCoupledThermal
}

func showEMInputs(s StudySettings) bool {
	return s.Analysis == AnalysisElectromagnetic
}

func showMechanicalBCs(s StudySettings) bool {
	switch s.Analysis {
	case AnalysisHeatTransfer, AnalysisElectromagnetic, AnalysisCoupledThermal:
		return false
	default:
		return true
	}
}

func showLoadTypeSelector(s StudySettings) bool {
	return s.Analysis == "" || s.Analysis == AnalysisStatic || s.Analysis == AnalysisBuckling
}

func showSpringInput(s StudySettings) bool {
	if !showMechanicalBCs(s) {
		return false
	}
	return supportTypeOrDefault(s.SupportType) == SupportElastic || s.BuilderKind == KindElasticSupport
}

func showForceInput(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindForce
	}
	return loadTypeOrDefault(s.LoadType) == LoadForce
}

func showPressureInput(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindPressure
	}
	return s.LoadType == LoadPressure
}

func showHydroInputs(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindHydrostatic
	}
	return s.LoadType == LoadHydrostatic
}

func showGravityInput(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindGravity
	}
	return s.LoadType == LoadGravity
}

func showRotationInput(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindCentrifugal
	}
	return s.LoadType == LoadCentrifugal
}

func showDisplacementInput(s StudySettings) bool {
	if !showLoadTypeSelector(s) {
		return false
	}
	if s.BuilderKind != "" {
		return s.BuilderKind == KindDisplacement
	}
	return s.LoadType == LoadDisplacement
}

func showThermalDeltaInput(s StudySettings) bool {
	return s.Analysis == AnalysisThermomech || s.Analysis == AnalysisCoupledThermal
}

func showThermalBCInputs(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer || s.Analysis == AnalysisCoupledThermal
}

func showFluxInput(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer && heatDriveOrDefault(s.HeatDriveMode) == HeatDriveFlux
}

func showFilmInputs(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer && s.HeatDriveMode == HeatDriveFilm
}

func showBodyHeatInput(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer && s.HeatDriveMode == HeatDriveBody
}

func showRadiationInputs(s StudySettings) bool {
	return s.Analysis == AnalysisHeatTransfer && s.HeatDriveMode == HeatDriveRadiation
}

// visibilityPatchControls builds the flat list of PanelControlSpec visibility and readout
// patches sent via DockableWindows.PatchControls whenever the active regime or BC type changes.
func visibilityPatchControls(st inspectorState) []wire.PanelControlSpec {
	s := st.Settings
	patches := regimeAndMaterialPatches(st)
	patches = append(patches, mechanicalBCPatches(s)...)
	patches = append(patches, thermalAndEMBCPatches(s)...)
	patches = append(patches, readoutControl("peak_readout", "Peak stress", formatReadoutVal(st.Solved, st.PeakMPa), "MPa", true))
	return patches
}

func regimeAndMaterialPatches(st inspectorState) []wire.PanelControlSpec {
	s := st.Settings
	return []wire.PanelControlSpec{
		visPatch("eigenmodes", showEigenmodes(s)),
		{Kind: types.PanelReadout, ID: "first_mode_hz", Text: "Fundamental mode", Value: formatReadoutVal(st.Solved, st.FirstModeHz), Unit: "Hz", Visible: boolPtr(showFirstModeHz(s))},
		visPatch("transient_time", showTransientInputs(s)),
		visPatch("neo_c10", showNeoHookeInputs(s)),
		visPatch("neo_d1", showNeoHookeInputs(s)),
		visPatch("young_hot", showThermalMatInputs(s)),
		visPatch("hot_temp", showThermalMatInputs(s)),
		visPatch("alpha", showThermalMatInputs(s)),
		visPatch("conductivity", showConductivityInput(s)),
		visPatch("specific_heat", showTransientInputs(s)),
		visPatch("elec_sigma", showEMInputs(s)),
		visPatch("friction", s.ContactMode),
	}
}

func mechanicalBCPatches(s StudySettings) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		visPatch("support_type", showMechanicalBCs(s)),
		visPatch("spring_stiffness", showSpringInput(s)),
		visPatch("load_type", showLoadTypeSelector(s)),
		visPatch("load", showForceInput(s)),
		visPatch("pressure", showPressureInput(s)),
		visPatch("hydro_gradient", showHydroInputs(s)),
		visPatch("hydro_surface", showHydroInputs(s)),
		visPatch("gravity", showGravityInput(s)),
		visPatch("rotation", showRotationInput(s)),
		visPatch("displacement", showDisplacementInput(s)),
	}
}

func thermalAndEMBCPatches(s StudySettings) []wire.PanelControlSpec {
	showEM := showEMInputs(s)
	return []wire.PanelControlSpec{
		visPatch("delta_t", showThermalDeltaInput(s)),
		visPatch("cold_temp", showThermalBCInputs(s)),
		visPatch("heat_drive", s.Analysis == AnalysisHeatTransfer),
		visPatch("heat_flux", showFluxInput(s)),
		visPatch("film_coeff", showFilmInputs(s)),
		visPatch("sink_temp", showFilmInputs(s)),
		visPatch("body_heat", showBodyHeatInput(s)),
		visPatch("emissivity", showRadiationInputs(s)),
		visPatch("rad_ambient", showRadiationInputs(s)),
		visPatch("em_drive", showEM),
		visPatch("voltage", showEM && emDriveOrDefault(s.EMDriveMode) == EMVoltage),
		visPatch("current_density", showEM && s.EMDriveMode == EMCurrent),
	}
}

func visPatch(id string, visible bool) wire.PanelControlSpec {
	return wire.PanelControlSpec{ID: id, Visible: boolPtr(visible)}
}

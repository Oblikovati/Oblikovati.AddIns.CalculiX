// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// ResultLegendID is the 2D screen-space ViewportLegend HUD card owned by the CalculiX add-in.
const ResultLegendID = "com.oblikovati.calculix.legend"

var fieldLegendTitles = map[ResultFieldKind]string{
	ResultDisplacement: "Displacement",
	ResultMaxPrincipal: "Max Principal Stress",
	ResultMidPrincipal: "Mid Principal Stress",
	ResultMinPrincipal: "Min Principal Stress",
	ResultTresca:       "Tresca Shear Stress",
	ResultSafetyFactor: "Safety Factor",
	ResultPEEQ:         "Equivalent Plastic Strain",
	ResultTotalStrain:  "Total Strain",
	ResultTemperature:  "Temperature",
	ResultHeatFlux:     "Heat Flux",
	ResultDispX:        "Displacement X",
	ResultDispY:        "Displacement Y",
	ResultDispZ:        "Displacement Z",
}

// legendTitleForField maps a ResultFieldKind to its Title-Cased 2D ViewportLegend heading.
func legendTitleForField(kind ResultFieldKind) string {
	if title, ok := fieldLegendTitles[kind]; ok {
		return title
	}
	return "Von Mises Stress"
}

// buildViewportLegend constructs a 2D screen-space ViewportLegendSpec anchored at LegendLowerRight
// using the host's built-in Viridis perceptual colormap and peak annotation.
func buildViewportLegend(title, unit string, lo, hi, pk float64) wire.ViewportLegendSpec {
	return buildViewportLegendWithCutoff(title, unit, lo, hi, pk, nil, nil)
}

// buildViewportLegendWithCutoff builds a ViewportLegendSpec with optional user min/max cutoffs (#67).
func buildViewportLegendWithCutoff(title, unit string, lo, hi, pk float64, cutoffMin, cutoffMax *float64) wire.ViewportLegendSpec {
	if cutoffMin != nil {
		lo = *cutoffMin
	}
	if cutoffMax != nil {
		hi = *cutoffMax
	}
	if hi <= lo {
		hi = lo + 1
	}
	minVal := lo
	peakVal := pk
	return wire.ViewportLegendSpec{
		ID:         ResultLegendID,
		ClientID:   resultClientID,
		Title:      title,
		Unit:       unit,
		MapperName: types.ColormapViridis,
		Min:        lo,
		Max:        hi,
		TickCount:  5,
		ShowPeak:   true,
		PeakValue:  &peakVal,
		MinValue:   &minVal,
		Placement:  types.LegendLowerRight,
		Visible:    boolPtr(true),
	}
}

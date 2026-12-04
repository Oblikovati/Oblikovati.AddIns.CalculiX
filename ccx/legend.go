// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// ResultLegendID is the 2D screen-space ViewportLegend HUD card owned by the CalculiX add-in.
const ResultLegendID = "com.oblikovati.calculix.legend"

// legendTitleForField maps a ResultFieldKind to its Title-Cased 2D ViewportLegend heading.
func legendTitleForField(kind ResultFieldKind) string {
	switch kind {
	case ResultDisplacement:
		return "Displacement"
	case ResultMaxPrincipal:
		return "Max Principal Stress"
	case ResultMinPrincipal:
		return "Min Principal Stress"
	default:
		return "Von Mises Stress"
	}
}

// buildViewportLegend constructs a 2D screen-space ViewportLegendSpec anchored at LegendLowerRight
// using the host's built-in Viridis perceptual colormap and peak annotation.
func buildViewportLegend(title, unit string, lo, hi, pk float64) wire.ViewportLegendSpec {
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

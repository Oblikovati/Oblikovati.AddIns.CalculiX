// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "math"

// computeResultField returns the per-node scalar field to colour a stress result by, with a
// human-readable label and unit, for the requested field kind.
func computeResultField(res *ResultField, kind ResultFieldKind) (map[int]float64, string, string) {
	return computeResultFieldWithYield(res, kind, 0)
}

// computeResultFieldWithYield computes any supported scalar result field including derived
// quantities (Tresca, yield safety factor, intermediate principal, displacement components,
// PEEQ, total strain, coupled temperature, and flux magnitude, #67).
func computeResultFieldWithYield(res *ResultField, kind ResultFieldKind, yieldMPa float64) (map[int]float64, string, string) {
	if field, label, unit, ok := computeDerivedField(res, kind, yieldMPa); ok {
		return field, label, unit
	}
	switch kind {
	case ResultDisplacement:
		return dispMagnitude(res), "displacement", "mm"
	case ResultMaxPrincipal:
		return maxPrincipalField(res), "max principal stress", "MPa"
	case ResultMidPrincipal:
		return midPrincipalField(res), "mid principal stress", "MPa"
	case ResultMinPrincipal:
		return minPrincipalField(res), "min principal stress", "MPa"
	default:
		return vonMisesField(res), "von Mises stress", "MPa"
	}
}

func computeDerivedField(res *ResultField, kind ResultFieldKind, yieldMPa float64) (map[int]float64, string, string, bool) {
	if field, label, unit, ok := computeComponentField(res, kind); ok {
		return field, label, unit, true
	}
	switch kind {
	case ResultTresca:
		return trescaField(res), "Tresca shear stress", "MPa", true
	case ResultSafetyFactor:
		return safetyFactorField(res, yieldMPa), "safety factor", "x", true
	case ResultPEEQ:
		return res.PEEQ, "equivalent plastic strain", "-", true
	case ResultTotalStrain:
		return equivalentStrainField(res), "total strain", "-", true
	case ResultTemperature:
		return res.Temp, "temperature", "K", true
	case ResultHeatFlux:
		return vec3MagnitudeField(res.Flux), "heat flux", "mW/mm^2", true
	default:
		return nil, "", "", false
	}
}

func computeComponentField(res *ResultField, kind ResultFieldKind) (map[int]float64, string, string, bool) {
	switch kind {
	case ResultDispX:
		return dispComponentField(res, 0), "displacement X", "mm", true
	case ResultDispY:
		return dispComponentField(res, 1), "displacement Y", "mm", true
	case ResultDispZ:
		return dispComponentField(res, 2), "displacement Z", "mm", true
	default:
		return nil, "", "", false
	}
}

func midPrincipalField(res *ResultField) map[int]float64 {
	out := make(map[int]float64, len(res.Stress))
	for id, s := range res.Stress {
		_, s2, _ := principalStresses(s)
		out[id] = s2
	}
	return out
}

func trescaField(res *ResultField) map[int]float64 {
	out := make(map[int]float64, len(res.Stress))
	for id, s := range res.Stress {
		s1, _, s3 := principalStresses(s)
		out[id] = 0.5 * (s1 - s3)
	}
	return out
}

// safetyFactorField computes YieldMPa / sigma_vM capped at 100 for near-zero stress nodes (#67).
func safetyFactorField(res *ResultField, yieldMPa float64) map[int]float64 {
	const maxSF = 100.0
	out := make(map[int]float64, len(res.Stress))
	for id, s := range res.Stress {
		vm := vonMises(s)
		if yieldMPa <= 0 || vm <= 0 {
			out[id] = maxSF
			continue
		}
		out[id] = math.Min(maxSF, yieldMPa/vm)
	}
	return out
}

func equivalentStrainField(res *ResultField) map[int]float64 {
	out := make(map[int]float64, len(res.Strain))
	for id, e := range res.Strain {
		out[id] = (2.0 / 3.0) * vonMises(e)
	}
	return out
}

func vec3MagnitudeField(vecs map[int][3]float64) map[int]float64 {
	out := make(map[int]float64, len(vecs))
	for id, v := range vecs {
		out[id] = math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	}
	return out
}

func dispComponentField(res *ResultField, axis int) map[int]float64 {
	out := make(map[int]float64, len(res.Disp))
	for id, u := range res.Disp {
		out[id] = u[axis]
	}
	return out
}

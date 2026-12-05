// SPDX-License-Identifier: GPL-2.0-only

package ccx

// modelUnitMM is the host length unit expressed in millimetres: the kernel length unit
// is the centimetre (1 model unit = 10 mm, see ADR-0042 / units of measure #146). The
// CalculiX deck is written in mm / N / MPa, so host coordinates are scaled by this on the
// way in and results are scaled back by its inverse on the way out.
const modelUnitMM = 10.0

// gpaToMPa converts Young's modulus from GPa to CalculiX MPa; gCm3ToTonneMM3 converts
// density from g/cm^3 to the CalculiX t/mm^3 convention (consumed by gravity body loads).
// Both convert the host's assigned material (material_resolve.go) and the panel material
// (settings.material()) into the deck's mm/t/s units.
const (
	gpaToMPa       = 1000.0
	gCm3ToTonneMM3 = 1e-9
	// sPerMToSPerMM converts electrical conductivity from S/m (1/(Ω·m)) to S/mm to match
	// the deck's mm length unit and A/mm² current density (1 S/m = 1e-3 S/mm, #55).
	sPerMToSPerMM = 1e-3
	// jKgKToMJtK converts specific heat from J/(kg·K) to mJ/(t·K) = mm²/(s²·K) in the
	// consistent (mm, t, s, K) unit system (#55).
	jKgKToMJtK = 1e6
)

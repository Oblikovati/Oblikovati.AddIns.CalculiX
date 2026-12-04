// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"embed"
	"strings"
)

// iconFS bundles the CalculiX add-in's Pure SVG 1.1 Dual-Theme glyphs under icons/*.svg.
// Each asset uses explicit viewBox dimensions (16x16 or 32x32) and semantic Dual-Theme
// token classes (f-icon-*, s-icon-*, f-status-*, s-status-*, s-accent-*) so the host
// rasterizes crisp glyphs across Dark, Light, and Custom themes.
//
//go:embed icons/*.svg
var iconFS embed.FS

// iconAliases maps semantic and legacy CalculiX glyph keys to the approved Dual-Theme
// SVG master filenames under ccx/icons/.
var iconAliases = map[string]string{
	"solve":            "cmd-ccx-solve-32",
	"constraint":       "cmd-ccx-constraint-32",
	"mesh":             "cmd-ccx-mesh-32",
	"clearconstraints": "cmd-ccx-clear-16",
	"clear":            "cmd-ccx-clear-16",
	"panel":            "cmd-ccx-panel-16",
	"tree":             "cmd-ccx-tree-16",
	"monitor":          "cmd-ccx-monitor-16",
	"finish":           "cmd-finish-fea-32",
	"analysis":         "cmd-ccx-tree-16",
	"solver":           "cmd-ccx-monitor-16",
	"material":         "cmd-ccx-panel-16",
	"result":           "cmd-ccx-solve-32",
}

// iconSVG returns the inline Pure SVG 1.1 Dual-Theme markup for key (either a canonical
// asset stem such as "cmd-ccx-solve-32" or a semantic alias such as "solve"), or "" when
// no matching asset is bundled.
func iconSVG(key string) string {
	stem := strings.TrimSuffix(key, ".svg")
	if mapped, ok := iconAliases[stem]; ok {
		stem = mapped
	}
	b, err := iconFS.ReadFile("icons/" + stem + ".svg")
	if err != nil {
		return ""
	}
	return string(b)
}

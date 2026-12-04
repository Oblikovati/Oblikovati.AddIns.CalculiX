// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// ParallelEnvironmentID is the reverse-DNS identifier of the CalculiX Tier 4 Parallel Environment.
const ParallelEnvironmentID = "com.oblikovati.calculix.env"

// ccxRibbonTab is the CalculiX add-in's contextual ribbon tab name.
const ccxRibbonTab = "FEA"

// ccxDocumentRibbons lists the document ribbons where CalculiX FEA commands appear.
var ccxDocumentRibbons = []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}

// ccxRibbonSpot places one command on a panel of the FEA tab with its Dual-Theme SVG glyph and style.
type ccxRibbonSpot struct {
	panel     string
	icon      string
	smallIcon string
	style     types.ButtonStyle
}

// ccxRibbonSpots maps every CalculiX command ID to its FEA ribbon category, approved Dual-Theme
// SVG asset stem, and button style.
var ccxRibbonSpots = map[string]ccxRibbonSpot{
	AddConstraintCommandID:    {"Constraints", "cmd-ccx-constraint-32", "", types.LargeIconButton},
	ClearConstraintsCommandID: {"Constraints", "cmd-ccx-clear-16", "cmd-ccx-clear-16", types.SmallIconButton},
	PreviewMeshCommandID:      {"Mesh", "cmd-ccx-mesh-32", "", types.LargeIconButton},
	RunStudyCommandID:         {"Solve", "cmd-ccx-solve-32", "", types.LargeIconButton},
	ShowTreeCommandID:         {"Windows", "cmd-ccx-tree-16", "cmd-ccx-tree-16", types.SmallIconButton},
	ShowPanelCommandID:        {"Windows", "cmd-ccx-panel-16", "cmd-ccx-panel-16", types.SmallIconButton},
	ShowMonitorCommandID:      {"Windows", "cmd-ccx-monitor-16", "cmd-ccx-monitor-16", types.SmallIconButton},
	FinishFEACommandID:        {"Exit", "cmd-finish-fea-32", "", types.LargeIconButton},
}

// EnvironmentSpec returns the Tier 4 Parallel Environment specification for CalculiX FEA,
// declaring Part + Assembly ribbon support and the 1+1+1 workspace layout.
//
//	spec := EnvironmentSpec()
func EnvironmentSpec() wire.EnvironmentSpec {
	return wire.EnvironmentSpec{
		ID:           ParallelEnvironmentID,
		DisplayName:  "Stress Analysis (CalculiX)",
		Description:  "Finite-element stress, modal, thermal, and electrostatic analysis with CalculiX.",
		ExitLabel:    "Finish FEA",
		IconSVG:      iconSVG("cmd-ccx-solve-32"),
		IconSmallSVG: iconSVG("cmd-ccx-tree-16"),
		Ribbons:      append([]types.RibbonKey(nil), ccxDocumentRibbons...),
		InheritTabs:  []string{"Inspect", "View"},
		Layout:       workspaceLayoutSpec(),
	}
}

// workspaceLayoutSpec declares the 1+1+1 FEA workbench dock arrangement: Left Analysis Browser,
// Right Study Inspector (300px), and Bottom Solver Monitor (180px).
func workspaceLayoutSpec() *wire.WorkspaceLayoutSpec {
	return &wire.WorkspaceLayoutSpec{
		EnvironmentID:     ParallelEnvironmentID,
		LeftBrowserPaneID: AnalysisBrowserPaneID,
		LeftWidthPx:       240,
		RightWindowIDs:    []string{PanelID},
		RightActiveID:     PanelID,
		RightWidthPx:      300,
		BottomWindowIDs:   []string{MonitorWindowID},
		BottomActiveID:    MonitorWindowID,
		BottomHeightPx:    180,
	}
}

// commandArgs builds the host command-registration arguments, scoping the command to the
// CalculiX Parallel Environment across Part and Assembly ribbons.
func commandArgs(id, name, tip string) wire.CreateCommandArgs {
	spot := ccxRibbonSpots[id]
	return wire.CreateCommandArgs{
		ID:            id,
		DisplayName:   name,
		Tooltip:       tip,
		TooltipTitle:  name,
		Ribbon:        types.PartRibbon,
		Ribbons:       append([]types.RibbonKey(nil), ccxDocumentRibbons...),
		Tab:           ccxRibbonTab,
		Category:      spot.panel,
		EnvironmentID: ParallelEnvironmentID,
		IconSVG:       iconSVG(spot.icon),
		IconSmallSVG:  iconSVG(spot.smallIcon),
		ButtonStyle:   spot.style,
	}
}

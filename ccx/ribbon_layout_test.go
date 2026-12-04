// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"reflect"
	"testing"

	"oblikovati.org/api/types"
)

func TestEnvironmentSpecDeclaresWorkbenchLayout(t *testing.T) {
	spec := EnvironmentSpec()
	if spec.ID != ParallelEnvironmentID || spec.DisplayName != "Stress Analysis (CalculiX)" || spec.ExitLabel != "Finish FEA" {
		t.Fatalf("unexpected EnvironmentSpec identity: %+v", spec)
	}
	wantRibbons := []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}
	if !reflect.DeepEqual(spec.Ribbons, wantRibbons) {
		t.Fatalf("EnvironmentSpec.Ribbons = %v, want %v", spec.Ribbons, wantRibbons)
	}
	if spec.IconSVG == "" || spec.IconSmallSVG == "" {
		t.Fatal("EnvironmentSpec must carry 32px and 16px Dual-Theme icons")
	}
	if spec.Layout == nil {
		t.Fatal("EnvironmentSpec.Layout must not be nil")
	}
	if spec.Layout.LeftBrowserPaneID != AnalysisBrowserPaneID ||
		!reflect.DeepEqual(spec.Layout.RightWindowIDs, []string{PanelID}) ||
		spec.Layout.RightWidthPx != 300 ||
		!reflect.DeepEqual(spec.Layout.BottomWindowIDs, []string{MonitorWindowID}) {
		t.Fatalf("unexpected 1+1+1 WorkspaceLayoutSpec: %+v", spec.Layout)
	}
}

func TestCommandArgsPlacesOnFEATabAcrossPartAndAssemblyRibbons(t *testing.T) {
	a := commandArgs(RunStudyCommandID, "Run Study", "tip")
	if a.ID != RunStudyCommandID || a.DisplayName != "Run Study" || a.Tooltip != "tip" {
		t.Fatalf("identity fields wrong: %+v", a)
	}
	if a.Ribbon != types.PartRibbon || a.Tab != "FEA" || a.Category != "Solve" || a.EnvironmentID != ParallelEnvironmentID {
		t.Fatalf("placement wrong: ribbon=%q tab=%q cat=%q env=%q", a.Ribbon, a.Tab, a.Category, a.EnvironmentID)
	}
	wantRibbons := []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}
	if !reflect.DeepEqual(a.Ribbons, wantRibbons) {
		t.Fatalf("Ribbons = %v, want %v", a.Ribbons, wantRibbons)
	}
	if a.ButtonStyle != types.LargeIconButton || a.IconSVG == "" {
		t.Fatalf("Run Study style/icon wrong: style=%v iconLen=%d", a.ButtonStyle, len(a.IconSVG))
	}
}

func TestEveryCommandIsAnIconButton(t *testing.T) {
	for _, c := range ccxCommands {
		args := commandArgs(c.id, c.name, c.tip)
		if args.IconSVG == "" {
			t.Errorf("command %q has no glyph (icons/%s.svg missing?)", c.id, ccxRibbonSpots[c.id].icon)
		}
		if args.ButtonStyle == types.SmallIconButton && args.IconSmallSVG == "" {
			t.Errorf("small-icon command %q missing IconSmallSVG", c.id)
		}
	}
}

func TestEveryCommandHasARibbonSpot(t *testing.T) {
	wantCategories := map[string]string{
		AddConstraintCommandID:    "Constraints",
		ClearConstraintsCommandID: "Constraints",
		PreviewMeshCommandID:      "Mesh",
		RunStudyCommandID:         "Solve",
		ShowTreeCommandID:         "Windows",
		ShowPanelCommandID:        "Windows",
		ShowMonitorCommandID:      "Windows",
		FinishFEACommandID:        "Exit",
	}
	for _, c := range ccxCommands {
		spot, ok := ccxRibbonSpots[c.id]
		if !ok {
			t.Fatalf("command %q has no ribbon spot", c.id)
		}
		if spot.panel != wantCategories[c.id] {
			t.Errorf("command %q category = %q, want %q", c.id, spot.panel, wantCategories[c.id])
		}
	}
}

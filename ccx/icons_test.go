// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"
)

// ccxCanonicalIconStems lists every approved Dual-Theme SVG asset embedded under ccx/icons/.
var ccxCanonicalIconStems = []string{
	"cmd-ccx-solve-32",
	"cmd-ccx-constraint-32",
	"cmd-ccx-mesh-32",
	"cmd-ccx-clear-16",
	"cmd-ccx-panel-16",
	"cmd-ccx-tree-16",
	"cmd-ccx-monitor-16",
	"cmd-finish-fea-32",
}

// ccxGlyphKeys covers both canonical stems and semantic/legacy aliases used by tree nodes and tests.
var ccxGlyphKeys = []string{
	"solve", "constraint", "clearconstraints", "panel", "tree", "monitor", "finish",
	"analysis", "solver", "mesh", "material", "result",
}

func TestEveryReferencedGlyphResolves(t *testing.T) {
	for _, key := range append(append([]string(nil), ccxCanonicalIconStems...), ccxGlyphKeys...) {
		if iconSVG(key) == "" {
			t.Errorf("glyph %q does not resolve", key)
		}
	}
	if iconSVG("cmd-ccx-solve-32.svg") == "" {
		t.Error("explicit .svg suffix should resolve cleanly")
	}
}

func TestMissingGlyphReturnsEmpty(t *testing.T) {
	if got := iconSVG("no-such-glyph"); got != "" {
		t.Errorf("unknown glyph should resolve to \"\", got %q", got)
	}
}

// TestDualThemePureSVG11Compliance verifies every bundled command glyph and the repo-root
// 64x64 add-in icon conform to Pure SVG 1.1 Dual-Theme rules (well-formed XML, explicit viewBox,
// <title>, semantic token classes, and zero forbidden <style>/<script>/legacy sentinel paints).
func TestDualThemePureSVG11Compliance(t *testing.T) {
	for _, stem := range ccxCanonicalIconStems {
		svg := iconSVG(stem)
		wantBox := `viewBox="0 0 32 32"`
		if strings.HasSuffix(stem, "-16") {
			wantBox = `viewBox="0 0 16 16"`
		}
		assertPureDualThemeSVG(t, stem, svg, wantBox)
	}
	rootSVG, err := os.ReadFile("../icon.svg")
	if err != nil {
		t.Fatalf("read ../icon.svg: %v", err)
	}
	assertPureDualThemeSVG(t, "icon.svg", string(rootSVG), `viewBox="0 0 64 64"`)
}

func assertPureDualThemeSVG(t *testing.T, name, svg, wantBox string) {
	t.Helper()
	var parsed struct {
		XMLName xml.Name `xml:"svg"`
		Title   string   `xml:"title"`
	}
	if err := xml.Unmarshal([]byte(svg), &parsed); err != nil {
		t.Fatalf("%s: invalid XML: %v", name, err)
	}
	if strings.TrimSpace(parsed.Title) == "" {
		t.Errorf("%s: missing <title>", name)
	}
	if !strings.Contains(svg, wantBox) {
		t.Errorf("%s: missing %s", name, wantBox)
	}
	if !hasSemanticTokenClass(svg) {
		t.Errorf("%s: missing Dual-Theme semantic class token", name)
	}
	for _, forbidden := range []string{"<style", "<script", "currentColor", "#00ff00", "#ff0000"} {
		if strings.Contains(strings.ToLower(svg), forbidden) {
			t.Errorf("%s: contains forbidden token %q", name, forbidden)
		}
	}
}

func hasSemanticTokenClass(svg string) bool {
	for _, prefix := range []string{"f-icon-", "s-icon-", "f-status-", "s-status-", "s-accent-"} {
		if strings.Contains(svg, prefix) {
			return true
		}
	}
	return false
}

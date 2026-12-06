// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteStepGeoContainsOCCAndCurvedSecondOrder(t *testing.T) {
	dir := t.TempDir()
	geo := filepath.Join(dir, "part.geo")
	if err := writeFile(geo, func(f *os.File) error {
		return writeStepGeo(f, "part.step", 5.0, QuadraticTet)
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(geo)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		`SetFactory("OpenCASCADE");`,
		`ShapeFromFile("part.step");`,
		"Mesh.MeshSizeMax = 5;",
		"Mesh.MeshSizeFromCurvature = 12;",
		"Mesh.ElementOrder = 2;",
		"Mesh.SecondOrderLinear = 0;",
		"Mesh.HighOrderOptimize = 2;",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("STEP .geo missing %q:\n%s", want, text)
		}
	}
}

func TestHasOCCBuildOption(t *testing.T) {
	if !hasOCCBuildOption("Build options : 64Bit Mesh OpenCASCADE Netgen") {
		t.Error("expected OpenCASCADE detection to return true")
	}
	if hasOCCBuildOption("Build options : 64Bit Mesh Netgen") {
		t.Error("expected OpenCASCADE detection to return false when absent")
	}
}

func TestDecodeSelectedEntitiesFacesEdgesVertices(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	refs := []string{
		"face/" + enc("F1"),
		"edge/" + enc("E2"),
		"vertex/" + enc("V3"),
		"workplane/" + enc("WP"),
		"edge/!!!invalid!!!",
	}
	ents := decodeSelectedEntities(refs)
	if len(ents) != 3 {
		t.Fatalf("decoded %d entities, want 3: %+v", len(ents), ents)
	}
	if ents[0].Kind != EntityFace || ents[0].Key != "F1" ||
		ents[1].Kind != EntityEdge || ents[1].Key != "E2" ||
		ents[2].Kind != EntityVertex || ents[2].Key != "V3" {
		t.Errorf("unexpected decoded entities: %+v", ents)
	}
}

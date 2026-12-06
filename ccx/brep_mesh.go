// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

var (
	occCacheMu sync.Mutex
	occCache   = map[string]bool{}
)

// gmshSupportsOCC reports whether the gmsh binary was built with OpenCASCADE support
// (required for direct STEP/B-rep import via SetFactory("OpenCASCADE")). Results are
// cached per binary path so gmsh -info runs at most once (#71).
func gmshSupportsOCC(gmshBin string) bool {
	occCacheMu.Lock()
	if supported, ok := occCache[gmshBin]; ok {
		occCacheMu.Unlock()
		return supported
	}
	occCacheMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, gmshBin, "-info").CombinedOutput()
	supported := err == nil && hasOCCBuildOption(string(out))

	occCacheMu.Lock()
	occCache[gmshBin] = supported
	occCacheMu.Unlock()
	return supported
}

func hasOCCBuildOption(info string) bool {
	return strings.Contains(info, "OpenCASCADE")
}

// MeshSTEP meshes a STEP B-rep file directly with Gmsh's OpenCASCADE geometry kernel,
// projecting quadratic C3D10 mid-edge nodes onto exact curved B-rep surfaces
// (Mesh.SecondOrderLinear = 0) and preserving exact B-rep face tags (#71).
func (g GmshMesher) MeshSTEP(stepPath string, opts MeshOptions, workdir string) (*TetMesh, error) {
	if _, err := os.Stat(stepPath); err != nil {
		return nil, fmt.Errorf("step mesh: %w", err)
	}
	geoPath := filepath.Join(workdir, "part_step.geo")
	if err := writeFile(geoPath, func(f *os.File) error {
		return writeStepGeo(f, filepath.Base(stepPath), opts.SizeMM, opts.Order)
	}); err != nil {
		return nil, err
	}
	mshPath := filepath.Join(workdir, "part_step.msh")
	if err := runGmsh(g.bin, geoPath, mshPath); err != nil {
		return nil, err
	}
	return readMSHFile(mshPath)
}

// writeStepGeo emits a Gmsh OpenCASCADE script that imports exact B-rep geometry from STEP,
// enables curvature-adaptive sizing, and projects 2nd-order mid-edge nodes onto true curves (#71).
func writeStepGeo(f *os.File, stepName string, size float64, order ElementOrder) error {
	highOrderOpt := 0
	if order == QuadraticTet {
		highOrderOpt = 2
	}
	sizeLine := ""
	if size > 0 {
		sizeLine = fmt.Sprintf("Mesh.MeshSizeMax = %.15g;\n", size)
	}
	_, err := fmt.Fprintf(f, `SetFactory("OpenCASCADE");
v() = ShapeFromFile("%s");
General.NumThreads = %d;
%sMesh.MeshSizeMin = 0;
Mesh.MeshSizeFromCurvature = 12;
Mesh.ElementOrder = %d;
Mesh.SecondOrderLinear = 0;
Mesh.Algorithm3D = 1;
Mesh.Optimize = 1;
Mesh.OptimizeNetgen = 1;
Mesh.HighOrderOptimize = %d;
`, stepName, runtime.NumCPU(), sizeLine, int(order), highOrderOpt)
	return err
}

// tryMeshViaSTEP attempts exact B-rep meshing by exporting the active part to STEP via
// documents.export and running Gmsh's OpenCASCADE kernel. Returns (mesh, true) on success,
// or (nil, false) when gmsh lacks OCC, multiple bodies need per-body STL tagging, or the
// host does not support STEP export — falling back cleanly to the STL pipeline (#71).
func (e *Engine) tryMeshViaSTEP(bins solverBinaries, settings StudySettings, solids []wire.BodyInfo, dir string) (*TetMesh, bool) {
	if len(solids) != 1 || !gmshSupportsOCC(bins.gmsh) {
		return nil, false
	}
	stepDir := filepath.Join(dir, "step")
	if err := os.MkdirAll(stepDir, 0o755); err != nil {
		return nil, false
	}
	stepPath := filepath.Join(stepDir, "part.step")
	if _, err := e.api.Documents().Export(wire.ExportRequest{
		Path:   stepPath,
		Format: string(types.FormatSTEP),
	}); err != nil {
		return nil, false
	}
	opts := MeshOptions{SizeMM: settings.MeshSizeMM, Order: settings.ElementOrder}
	mesh, err := NewGmshMesher(bins.gmsh).MeshSTEP(stepPath, opts, stepDir)
	if err != nil {
		return nil, false
	}
	return mesh, true
}

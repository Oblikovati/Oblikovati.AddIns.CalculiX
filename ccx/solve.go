// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// defaultSolverTimeout bounds a hung or diverging solver/mesher subprocess (#58).
const defaultSolverTimeout = 10 * time.Minute

// solverBinaries locates the vendored ccx solver and gmsh mesher the engine runs at
// arm's length (subprocess + file exchange; the engine never links them). Both are
// built from source under vendor-src/ (see vendor-src/*/NOTICE.md).
type solverBinaries struct {
	ccx  string
	gmsh string
}

// findSolverBinaries resolves the solver paths, erroring if either is missing so the
// failure names what to build rather than surfacing a cryptic exec error. Resolution:
// OBK_CCX_BIN / OBK_GMSH_BIN, else vendor-src/*/build, else PATH via exec.LookPath (#58).
func findSolverBinaries() (solverBinaries, error) {
	b := solverBinaries{
		ccx:  resolveBinary("OBK_CCX_BIN", "vendor-src/ccx/build", "ccx"),
		gmsh: resolveBinary("OBK_GMSH_BIN", "vendor-src/gmsh/build", "gmsh"),
	}
	for _, item := range []struct{ tool, path string }{{"ccx", b.ccx}, {"gmsh", b.gmsh}} {
		if _, err := os.Stat(item.path); err != nil {
			return b, fmt.Errorf("%s binary missing: %s (run `make build-solvers` or set OBK_%s_BIN): %w",
				item.tool, item.path, envSuffix(item.tool), err)
		}
	}
	return b, nil
}

// resolveBinary checks the env override (file or directory), then the in-repo build
// directory, then PATH via exec.LookPath, appending .exe on Windows (#58).
func resolveBinary(env, defaultDir, name string) string {
	exe := binName(name)
	if override := os.Getenv(env); override != "" {
		if fi, err := os.Stat(override); err == nil && !fi.IsDir() {
			return override
		}
		return filepath.Join(override, exe)
	}
	local := filepath.Join(defaultDir, exe)
	if _, err := os.Stat(local); err == nil {
		return local
	}
	if found, err := exec.LookPath(name); err == nil {
		return found
	}
	return local
}

func binName(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name + ".exe"
	}
	return name
}

// envSuffix maps a tool name to its env-var infix (ccx -> CCX, gmsh -> GMSH).
func envSuffix(tool string) string {
	if tool == "ccx" {
		return "CCX"
	}
	return "GMSH"
}

// runGmsh runs the mesher on geoPath, writing the MSH 2.2 mesh to outPath.
func runGmsh(gmsh, geoPath, outPath string) error {
	return runGmshCtx(context.Background(), gmsh, geoPath, outPath)
}

// runGmshCtx runs gmsh with cancellation and timeout support (#58).
func runGmshCtx(ctx context.Context, gmsh, geoPath, outPath string) error {
	cctx, cancel := withSolverTimeout(ctx)
	defer cancel()
	cmd := exec.CommandContext(cctx, gmsh, geoPath, "-3", "-format", "msh2", "-o", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gmsh mesh %s: %w: %s", geoPath, err, out)
	}
	return nil
}

// runCcxCtx runs ccx with cancellation, timeout, de-duplicated OMP_NUM_THREADS, and live
// line-by-line output streaming to onLine when non-nil (#58).
func runCcxCtx(ctx context.Context, ccx, stem string, onLine func(string)) (string, error) {
	cctx, cancel := withSolverTimeout(ctx)
	defer cancel()
	cmd := exec.CommandContext(cctx, ccx, "-i", filepath.Base(stem))
	cmd.Dir = filepath.Dir(stem)
	cmd.Env = setEnvVar(os.Environ(), "OMP_NUM_THREADS", strconv.Itoa(runtime.NumCPU()))

	if onLine == nil {
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	return streamCommandOutput(cmd, onLine)
}

func streamCommandOutput(cmd *exec.Cmd, onLine func(string)) (string, error) {
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return "", err
	}
	var sb strings.Builder
	done := scanLinesAsync(pr, &sb, onLine)
	waitErr := cmd.Wait()
	_ = pw.Close()
	<-done
	_ = pr.Close()
	return sb.String(), waitErr
}

func scanLinesAsync(r io.Reader, sb *strings.Builder, onLine func(string)) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			sb.WriteString(line)
			sb.WriteByte('\n')
			onLine(line)
		}
	}()
	return done
}

func withSolverTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultSolverTimeout)
}

// setEnvVar sets or replaces key=val in an environment slice without duplicating key (#58).
func setEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			if !replaced {
				out = append(out, prefix+val)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}

// writeFile creates path and hands the open file to write, ensuring it is closed.
func writeFile(path string, write func(*os.File) error) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()
	if err := write(f); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// FRD record geometry (CalculiX writes fixed-width fields). A data record is
//
//	" -1" + node-id(I10) + values(E12.5 each)
//
// so values must be sliced by column, not split on whitespace — adjacent negative
// values run together with no separator.
const (
	frdKeyWidth   = 3  // leading " -1" / " -2" / " -3" / " -4" / " -5"
	frdNodeWidth  = 10 // node id field after the key
	frdValueWidth = 12 // each E12.5 value field
	frdDataStart  = frdKeyWidth + frdNodeWidth
)

// ResultStep holds the parsed nodal fields for one increment or eigenmode in an .frd file.
type ResultStep struct {
	Time   float64
	Mode   int
	Disp   map[int][3]float64
	Stress map[int][6]float64
	Temp   map[int]float64
	Strain map[int][6]float64
	PEEQ   map[int]float64
	Flux   map[int][3]float64
	Force  map[int][3]float64
}

// ResultField holds the nodal results read back from a .frd: the final converged increment's
// fields at top level plus every parsed increment/mode in Steps (#57).
type ResultField struct {
	Disp   map[int][3]float64
	Stress map[int][6]float64
	Temp   map[int]float64
	Strain map[int][6]float64
	PEEQ   map[int]float64
	Flux   map[int][3]float64
	Force  map[int][3]float64
	Steps  []ResultStep
}

// frdMode tracks which result block the parser is inside.
type frdMode int

const (
	frdNone frdMode = iota
	frdDisp
	frdStress
	frdTemp
	frdStrain
	frdPEEQ
	frdFlux
	frdForce
)

type frdParserState struct {
	res      *ResultField
	step     *ResultStep
	mode     frdMode
	nextMode int
}

// parseFRD reads all recognized nodal result blocks (DISP, STRESS, NDTEMP, TOSTRAIN, PE,
// FLUX, FORC) of a CalculiX .frd file. Each new block of a given field replaces the prior
// map so partial blocks never mix stale nodes, and all steps are retained in Steps (#57).
func parseFRD(r io.Reader) (*ResultField, error) {
	st := &frdParserState{
		res: &ResultField{
			Disp:   map[int][3]float64{},
			Stress: map[int][6]float64{},
			Temp:   map[int]float64{},
			Strain: map[int][6]float64{},
			PEEQ:   map[int]float64{},
			Flux:   map[int][3]float64{},
			Force:  map[int][3]float64{},
		},
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		st.consumeLine(sc.Text())
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read frd: %w", err)
	}
	if len(st.res.Disp) == 0 {
		return nil, fmt.Errorf("frd has no displacement block")
	}
	return st.res, nil
}

// parseAllModesDisp reads every DISP block from an .frd file in order (modes 1..N of a
// modal/buckling analysis or increments of a nonlinear run).
func parseAllModesDisp(r io.Reader) ([]map[int][3]float64, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	var modes []map[int][3]float64
	var cur map[int][3]float64
	for sc.Scan() {
		cur = stepModeDisp(sc.Text(), cur, &modes)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read frd: %w", err)
	}
	if len(modes) == 0 {
		return nil, fmt.Errorf("frd has no mode-shape displacement")
	}
	return modes, nil
}

func stepModeDisp(line string, cur map[int][3]float64, modes *[]map[int][3]float64) map[int][3]float64 {
	switch strings.TrimSpace(frdSlice(line, 0, frdKeyWidth)) {
	case "-4":
		if frdBlockMode(line) == frdDisp {
			return map[int][3]float64{}
		}
		return nil
	case "-3":
		if len(cur) > 0 {
			*modes = append(*modes, cur)
		}
		return nil
	case "-1":
		if cur != nil {
			if id, v, ok := frdRow(line, 3); ok {
				cur[id] = [3]float64{v[0], v[1], v[2]}
			}
		}
	}
	return cur
}

// parseFirstModeDisp reads the displacement of the FIRST DISP block of a .frd — mode 1 of
// a modal/buckling analysis.
func parseFirstModeDisp(r io.Reader) (map[int][3]float64, error) {
	modes, err := parseAllModesDisp(r)
	if err != nil {
		return nil, err
	}
	return modes[0], nil
}

// parseNodalTemperatures reads the final nodal temperature field (the NDTEMP block)
// from a heat-transfer or electromagnetic .frd. Each new NDTEMP block resets the map
// so transient outputs keep only the final converged step cleanly (#57).
func parseNodalTemperatures(r io.Reader) (map[int]float64, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	var temps map[int]float64
	inTemp := false
	for sc.Scan() {
		temps, inTemp = stepNodalTemp(sc.Text(), temps, inTemp)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read frd: %w", err)
	}
	if len(temps) == 0 {
		return nil, fmt.Errorf("frd has no temperature field")
	}
	return temps, nil
}

func stepNodalTemp(line string, temps map[int]float64, inTemp bool) (map[int]float64, bool) {
	switch strings.TrimSpace(frdSlice(line, 0, frdKeyWidth)) {
	case "-4":
		if frdBlockMode(line) == frdTemp {
			return map[int]float64{}, true
		}
		return temps, false
	case "-3":
		return temps, false
	case "-1":
		if inTemp {
			if id, v, ok := frdRow(line, 1); ok {
				temps[id] = v[0]
			}
		}
	}
	return temps, inTemp
}

func (st *frdParserState) consumeLine(line string) {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "1PMODE") {
		st.nextMode = parseFRDModeNumber(trimmed)
		return
	}
	if strings.HasPrefix(trimmed, "100CL") {
		st.beginStep(parseFRDTime(line))
		return
	}
	key := strings.TrimSpace(frdSlice(line, 0, frdKeyWidth))
	switch key {
	case "-4":
		st.beginBlock(frdBlockMode(line))
	case "-3":
		st.mode = frdNone
	case "-1":
		st.readDataRow(line)
	}
}

func (st *frdParserState) beginStep(t float64) {
	if st.step != nil && st.step.Time == t && st.step.Mode == st.nextMode {
		return
	}
	st.res.Steps = append(st.res.Steps, ResultStep{
		Time: t,
		Mode: st.nextMode,
	})
	st.step = &st.res.Steps[len(st.res.Steps)-1]
}

func (st *frdParserState) ensureStep() *ResultStep {
	if st.step == nil {
		st.beginStep(0)
	}
	return st.step
}

func (st *frdParserState) beginBlock(mode frdMode) {
	st.mode = mode
	if mode == frdNone {
		return
	}
	step := st.ensureStep()
	if st.beginVectorOrTensorBlock(mode, step) {
		return
	}
	st.beginScalarBlock(mode, step)
}

func (st *frdParserState) beginVectorOrTensorBlock(mode frdMode, step *ResultStep) bool {
	switch mode {
	case frdDisp:
		m := map[int][3]float64{}
		st.res.Disp, step.Disp = m, m
	case frdStress:
		m := map[int][6]float64{}
		st.res.Stress, step.Stress = m, m
	case frdStrain:
		m := map[int][6]float64{}
		st.res.Strain, step.Strain = m, m
	case frdFlux:
		m := map[int][3]float64{}
		st.res.Flux, step.Flux = m, m
	case frdForce:
		m := map[int][3]float64{}
		st.res.Force, step.Force = m, m
	default:
		return false
	}
	return true
}

func (st *frdParserState) beginScalarBlock(mode frdMode, step *ResultStep) {
	switch mode {
	case frdTemp:
		m := map[int]float64{}
		st.res.Temp, step.Temp = m, m
	case frdPEEQ:
		m := map[int]float64{}
		st.res.PEEQ, step.PEEQ = m, m
	}
}

func (st *frdParserState) readDataRow(line string) {
	switch st.mode {
	case frdDisp:
		storeVec3(st.res.Disp, line)
	case frdStress:
		storeTensor6(st.res.Stress, line)
	case frdTemp:
		storeScalar(st.res.Temp, line)
	case frdStrain:
		storeTensor6(st.res.Strain, line)
	case frdPEEQ:
		storeScalar(st.res.PEEQ, line)
	case frdFlux:
		storeVec3(st.res.Flux, line)
	case frdForce:
		storeVec3(st.res.Force, line)
	}
}

func storeScalar(dst map[int]float64, line string) {
	if id, v, ok := frdRow(line, 1); ok {
		dst[id] = v[0]
	}
}

func storeVec3(dst map[int][3]float64, line string) {
	if id, v, ok := frdRow(line, 3); ok {
		dst[id] = [3]float64{v[0], v[1], v[2]}
	}
}

func storeTensor6(dst map[int][6]float64, line string) {
	if id, v, ok := frdRow(line, 6); ok {
		dst[id] = [6]float64{v[0], v[1], v[2], v[3], v[4], v[5]}
	}
}

// frdBlockMode maps a " -4  <NAME>" block header to the exact result mode by parsing the
// block name token rather than substring matching (so DISPI/STRESSI/PSTRESS never collide
// with DISP/STRESS, #57).
func frdBlockMode(line string) frdMode {
	name := frdBlockName(line)
	switch name {
	case "DISP":
		return frdDisp
	case "STRESS":
		return frdStress
	case "NDTEMP":
		return frdTemp
	case "TOSTRAIN":
		return frdStrain
	case "PE", "PEEQ":
		return frdPEEQ
	case "FLUX":
		return frdFlux
	case "FORC":
		return frdForce
	default:
		return frdNone
	}
}

// frdBlockName extracts the exact field identifier from a " -4  <NAME> ..." record.
func frdBlockName(line string) string {
	if len(line) >= 13 {
		if name := strings.TrimSpace(line[5:13]); name != "" {
			return name
		}
	}
	fields := strings.Fields(line)
	if len(fields) >= 2 {
		return fields[1]
	}
	return ""
}

func parseFRDModeNumber(trimmed string) int {
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return 0
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return n
}

func parseFRDTime(line string) float64 {
	// Standard 100CL record stores the step time in columns 12..24.
	if s := strings.TrimSpace(frdSlice(line, 12, 24)); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v
		}
	}
	return 0
}

// frdRow parses a data record: the node id and n fixed-width value fields.
// Sanitizes MSVC "NAN(IND)" tokens to math.NaN() instead of dropping the node (#57).
func frdRow(line string, n int) (int, []float64, bool) {
	id, err := strconv.Atoi(strings.TrimSpace(frdSlice(line, frdKeyWidth, frdDataStart)))
	if err != nil {
		return 0, nil, false
	}
	vals := make([]float64, n)
	for i := 0; i < n; i++ {
		start := frdDataStart + i*frdValueWidth
		raw := strings.TrimSpace(frdSlice(line, start, start+frdValueWidth))
		f, ok := parseFRDFloat(raw)
		if !ok {
			return 0, nil, false
		}
		vals[i] = f
	}
	return id, vals, true
}

func parseFRDFloat(raw string) (float64, bool) {
	upper := strings.ToUpper(raw)
	if strings.Contains(upper, "NAN(") || upper == "NAN" || upper == "-NAN" {
		return math.NaN(), true
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// frdSlice returns line[lo:hi], clamped to the line length (FRD rows may be space-padded
// or trimmed by the writer).
func frdSlice(line string, lo, hi int) string {
	if lo > len(line) {
		return ""
	}
	if hi > len(line) {
		hi = len(line)
	}
	return line[lo:hi]
}

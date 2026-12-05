// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// MonitorWindowID is the dockable-window ID of the bottom CalculiX Solver Monitor.
const MonitorWindowID = "com.oblikovati.calculix.monitor"

// MonitorProgressControlID and MonitorLogControlID identify the progress bar and streaming
// log console inside the Solver Monitor window.
const (
	MonitorProgressControlID = "solver_progress"
	MonitorLogControlID      = "solver_log"
)

// maxMonitorLogLines caps buffered Solver Monitor lines so memory stays bounded.
const maxMonitorLogLines = 500

// ShowSolverMonitor opens and brings forward the bottom CalculiX Solver Monitor dockable window.
//
//	_, err := eng.ShowSolverMonitor()
func (e *Engine) ShowSolverMonitor() (wire.OKResult, error) {
	return e.setSolverMonitor(true)
}

// setSolverMonitor registers or refreshes the bottom Solver Monitor dockable window.
func (e *Engine) setSolverMonitor(visible bool) (wire.OKResult, error) {
	e.mu.Lock()
	spec := solverMonitorSpec(visible, e.monitorProgress, e.monitorStatus, e.monitorLogs)
	e.mu.Unlock()
	return e.api.DockableWindows().Set(spec)
}

// solverMonitorSpec builds the declarative DockBottom window carrying PanelProgressBar + PanelLogView.
func solverMonitorSpec(visible bool, progress float64, status string, logs []wire.LogLineSpec) wire.DockableWindowSpec {
	if status == "" {
		status = "Ready"
	}
	copied := append([]wire.LogLineSpec(nil), logs...)
	return wire.DockableWindowSpec{
		ID:      MonitorWindowID,
		Title:   "Solver Monitor",
		IconSVG: iconSVG("cmd-ccx-monitor-16"),
		Dock:    types.DockBottom,
		Visible: visible,
		Placement: &wire.DockPlacementSpec{
			Slot:            types.DockBottom,
			PreferredHeight: 180,
			MinHeight:       110,
			MaxHeight:       280,
			Startup:         types.StartupWithEnvironment,
			EnvironmentID:   ParallelEnvironmentID,
		},
		Controls: []wire.PanelControlSpec{
			{Kind: types.PanelProgressBar, ID: MonitorProgressControlID, Text: status, Progress: progress},
			{Kind: types.PanelLogView, ID: MonitorLogControlID, Text: "CalculiX Output", LogLines: copied, MaxLogLines: maxMonitorLogLines},
		},
	}
}

// updateMonitorProgress updates the progress fraction and patches the Solver Monitor's progress bar.
func (e *Engine) updateMonitorProgress(progress float64, status string) {
	e.mu.Lock()
	e.monitorProgress = progress
	e.monitorStatus = status
	hasHost := e.host != nil
	e.mu.Unlock()
	if !hasHost {
		return
	}
	_, _ = e.api.DockableWindows().PatchControls(MonitorWindowID, []wire.PanelControlSpec{{
		Kind:     types.PanelProgressBar,
		ID:       MonitorProgressControlID,
		Text:     status,
		Progress: progress,
	}})
}

// appendMonitorLog appends structured log lines to the Solver Monitor ring buffer and streams
// them to the host via AppendLog.
func (e *Engine) appendMonitorLog(clear bool, lines ...wire.LogLineSpec) {
	e.mu.Lock()
	if clear {
		e.monitorLogs = nil
	}
	e.monitorLogs = trimLogLines(append(e.monitorLogs, lines...), maxMonitorLogLines)
	hasHost := e.host != nil
	e.mu.Unlock()
	if !hasHost {
		return
	}
	_, _ = e.api.DockableWindows().AppendLog(wire.AppendDockableWindowLogArgs{
		WindowId:  MonitorWindowID,
		ControlId: MonitorLogControlID,
		Lines:     lines,
		Clear:     clear,
	})
}

func trimLogLines(lines []wire.LogLineSpec, capLines int) []wire.LogLineSpec {
	if len(lines) <= capLines {
		return lines
	}
	return append([]wire.LogLineSpec(nil), lines[len(lines)-capLines:]...)
}

// streamCcxLine appends a single live solver output line to the Solver Monitor (#58).
func (e *Engine) streamCcxLine(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return
	}
	e.appendMonitorLog(false, wire.LogLineSpec{Text: line, Severity: severityForSolverLine(line)})
}

// streamCcxOutput parses CalculiX stdout/stderr lines and appends them to the Solver Monitor.
func (e *Engine) streamCcxOutput(output string) {
	var specs []wire.LogLineSpec
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		specs = append(specs, wire.LogLineSpec{Text: line, Severity: severityForSolverLine(line)})
	}
	if len(specs) > 0 {
		e.appendMonitorLog(false, specs...)
	}
}

func severityForSolverLine(line string) types.MessageSeverity {
	upper := strings.ToUpper(line)
	switch {
	case strings.Contains(upper, "*ERROR"):
		return types.SeverityError
	case strings.Contains(upper, "*WARNING"):
		return types.SeverityWarning
	default:
		return types.SeverityInfo
	}
}

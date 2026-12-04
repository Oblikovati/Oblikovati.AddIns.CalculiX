// SPDX-License-Identifier: GPL-2.0-only

package ccx

import "oblikovati.org/api/wire"

// RunStudyCommandID is the host command the add-in registers; firing it (a ribbon click or
// the MCP bridge's execute_command) runs the FEA study on the active part or assembly.
const RunStudyCommandID = "CCX.RunStudy"

// AddConstraintCommandID snapshots the current face selection + builder parameters into a new
// study constraint; ClearConstraintsCommandID empties the explicit constraint list.
const (
	AddConstraintCommandID    = "CCX.AddConstraint"
	ClearConstraintsCommandID = "CCX.ClearConstraints"
)

// PreviewMeshCommandID generates and displays a 3D wireframe mesh preview on the active solid bodies.
const PreviewMeshCommandID = "CCX.PreviewMesh"

// ShowPanelCommandID, ShowTreeCommandID, and ShowMonitorCommandID re-open the Study Inspector,
// Analysis browser tree, and Solver Monitor dockable surfaces from the FEA ribbon.
const (
	ShowPanelCommandID   = "CCX.ShowPanel"
	ShowTreeCommandID    = "CCX.ShowTree"
	ShowMonitorCommandID = "CCX.ShowMonitor"
)

// FinishFEACommandID exits the CalculiX Parallel Environment back to the modeling workspace.
const FinishFEACommandID = "CCX.FinishFEA"

// ccxCommandDef pairs one command ID with its ribbon label and progressive tooltip text.
type ccxCommandDef struct {
	id, name, tip string
}

// ccxCommands is the exhaustive command list; RegisterCommands places each on the FEA tab.
var ccxCommands = []ccxCommandDef{
	{AddConstraintCommandID, "Add Constraint", "Scope Fixed Support, Force, Pressure, Displacement, or Temperature to selected faces."},
	{ClearConstraintsCommandID, "Clear Constraints", "Remove all boundary conditions added to the active study."},
	{PreviewMeshCommandID, "Mesh Preview", "Tessellate and preview the finite-element surface wireframe in the viewport."},
	{RunStudyCommandID, "Run Study", "Mesh, solve, and visualize the CalculiX FEA field on the active document."},
	{ShowTreeCommandID, "Analysis Tree", "Open the CalculiX Analysis browser tree."},
	{ShowPanelCommandID, "Study Panel", "Open the CalculiX Study Inspector dockable panel."},
	{ShowMonitorCommandID, "Solver Monitor", "Open the CalculiX Solver Monitor log and progress console."},
	{FinishFEACommandID, "Finish FEA", "Exit the Stress Analysis Parallel Environment and restore the modeling layout."},
}

// Setup performs the one-time host-facing initialization: register the Parallel Environment,
// register all FEA commands, declare the Study Inspector and Solver Monitor dockable windows,
// and declare the Analysis browser tree.
//
//	err := eng.Setup()
func (e *Engine) Setup() error {
	if _, err := e.RegisterEnvironment(); err != nil {
		return err
	}
	if err := e.RegisterCommands(); err != nil {
		return err
	}
	if _, err := e.setStudyInspector(false); err != nil {
		return err
	}
	if _, err := e.setSolverMonitor(false); err != nil {
		return err
	}
	_, err := e.ShowAnalysisTree()
	return err
}

// RegisterEnvironment registers the CalculiX Tier 4 Parallel Environment and its 1+1+1
// workspace layout with the host shell.
//
//	_, err := eng.RegisterEnvironment()
func (e *Engine) RegisterEnvironment() (wire.OKResult, error) {
	return e.api.UI().RegisterParallelEnvironment(EnvironmentSpec())
}

// RegisterCommands registers every CalculiX command on the FEA ribbon tab across Part and
// Assembly ribbons.
//
//	err := eng.RegisterCommands()
func (e *Engine) RegisterCommands() error {
	for _, c := range ccxCommands {
		if _, err := e.api.Commands().Create(commandArgs(c.id, c.name, c.tip)); err != nil {
			return err
		}
	}
	return nil
}

// ExitEnvironment leaves the CalculiX Parallel Environment and restores the modeling workspace.
//
//	_, err := eng.ExitEnvironment()
func (e *Engine) ExitEnvironment() (wire.OKResult, error) {
	return e.api.UI().ExitParallelEnvironment()
}

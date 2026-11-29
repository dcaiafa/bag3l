package tui

// DisassemblyPane is the placeholder of the Disassembly pane (T7.6, spec 16.2 "Disassembly"): it
// draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), search.*, cancel, and, as the code pane of the IL mode, the
//     root offers it breakpoint.toggle (an instruction breakpoint at the address of the cursor),
//     breakpoint.enable and view.exec_point when the focused pane declines them. The mode toggle
//     is the root's: the layout follows the mode of the session, and the step keys use it.
//   - Update: client.StateChanged, client.Stopped and client.SelectionChanged (follow the
//     function of the selected frame; the listing is the answer of the disassemble command,
//     which Env.Executor runs, asked for with Env.Async), client.BreakpointsChanged,
//     client.ModeChanged, GotoMsg (with an Address), ResyncMsg, and the ResponseMsg of its
//     requests.
//   - SetSize with the size of the content area of its slot.
type DisassemblyPane struct{ placeholder }

// NewDisassemblyPane makes the pane. env is what it has of the root: keep it.
func NewDisassemblyPane(env *Env) *DisassemblyPane {
	return &DisassemblyPane{newPlaceholder(PaneDisassembly, "Disassembly")}
}

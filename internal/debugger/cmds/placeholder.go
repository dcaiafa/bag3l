package cmds

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// PLACEHOLDER OF T4.3b. This file goes away when T4.3b lands: the commands of spec 15
// "Data" (locals, args, captures, globals, stack, regs), "Code" (list, disassemble,
// info, status) and "Client" (mode, source, layout, focus, help) get their own methods
// and their cases in Executor.dispatch, which sends to placeholder everything that
// has none. print, set, whatis, display, undisplay, watch and catch are not here: they
// wait for later tasks and stay "not available yet" after T4.3b.
func (e *Executor) placeholder(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	return nil, ErrNotAvailableYet
}

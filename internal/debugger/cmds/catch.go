package cmds

import (
	"context"
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// This file is catch (spec 15), the error filters of spec 9.4. The filters are the
// session's (Session.ErrorFilters), and the command works in every state of the program,
// as the commands on the breakpoint list do, a program that has exited and a connection
// that is gone included: the session keeps the set, and a restart sends it.
//
// catch shows all three filters, catch FILTER shows one, catch FILTER on|off changes one
// and catch on|off changes all of them. The answer is the same for all the forms, an
// ErrorFilterList of the filters that the command was about as they are after it.

// catch runs catch.
func (e *Executor) catch(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.CatchArgs](cmd)
	if err != nil {
		return nil, err
	}
	named, err := namedFilters(args.Filter)
	if err != nil {
		return nil, err
	}

	if args.Action != cmdlang.CatchShow {
		err = e.setFilters(ctx, named, args.Action == cmdlang.CatchOn)
		if err != nil {
			return nil, err
		}
	}

	on := e.sess.ErrorFilters()
	list := make([]ErrorFilter, len(named))
	for i, f := range named {
		list[i] = ErrorFilter{Name: string(f), On: slices.Contains(on, f)}
	}
	return ErrorFilterList{Filters: list}, nil
}

// setFilters turns the filters on or off, and leaves the others as they are. Two of these
// do not run at once, or one would undo the other: the session takes the whole set.
func (e *Executor) setFilters(ctx context.Context, filters []client.ErrorFilter, on bool) error {
	e.catchMu.Lock()
	defer e.catchMu.Unlock()
	set := e.sess.ErrorFilters()
	set = slices.DeleteFunc(set, func(f client.ErrorFilter) bool { return slices.Contains(filters, f) })
	if on {
		set = append(set, filters...)
	}
	err := e.edited(e.sess.SetErrorFilters(ctx, set...))
	if err != nil {
		// The session has the set, and sends it again with the next change, with Start and with Reattach.
		return fmt.Errorf("the filters are set here, but the debuggee was not told: %w", err)
	}
	return nil
}

// namedFilters returns the filters that the argument of catch stands for: all of them if
// it names none, and the one it names otherwise. They are in the order runtime, uncaught,
// throw.
func namedFilters(f cmdlang.ErrorFilter) ([]client.ErrorFilter, error) {
	switch f {
	case cmdlang.FilterAll:
		return client.AllErrorFilters(), nil
	case cmdlang.FilterRuntime:
		return []client.ErrorFilter{client.FilterRuntime}, nil
	case cmdlang.FilterUncaught:
		return []client.ErrorFilter{client.FilterUncaught}, nil
	case cmdlang.FilterThrow:
		return []client.ErrorFilter{client.FilterThrow}, nil
	default:
		return nil, fmt.Errorf("internal error: %v is not an error filter", f)
	}
}

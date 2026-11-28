package cmds

import (
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// This file is the commands of spec 15 "Client" that the executor has anything to say
// about: mode, source, help, and layout and focus, which are the TUI's. stdin is
// the Launch's (launch.go). They work in every state of the program.

func (e *Executor) ui(cmd *cmdlang.Command) (Result, error) {
	switch cmd.Name {
	case "mode":
		args, err := argsOf[cmdlang.ModeArgs](cmd)
		if err != nil {
			return nil, err
		}
		mode := client.ModeSource
		if args.Mode == cmdlang.ModeIL {
			mode = client.ModeIL
		}
		e.sess.SetMode(mode)
		return ModeSet{Mode: mode.String()}, nil

	case "source":
		args, err := argsOf[cmdlang.SourceArgs](cmd)
		if err != nil {
			return nil, err
		}
		return RunScript{File: args.File}, nil

	case "help":
		args, err := argsOf[cmdlang.HelpArgs](cmd)
		if err != nil {
			return nil, err
		}
		if args.Command == "" {
			return Help{Text: cmdlang.HelpText()}, nil
		}
		text, err := cmdlang.HelpFor(args.Command)
		if err != nil {
			return nil, err
		}
		return Help{Command: args.Command, Text: text}, nil

	default: // layout and focus.
		return nil, ErrTUIOnly
	}
}

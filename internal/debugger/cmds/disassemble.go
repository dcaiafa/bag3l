package cmds

import (
	"context"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the disassemble command of spec 15 "Code".

const (
	// disassembleChunk is how many instructions one disassemble request asks for: the
	// most that the debuggee gives (spec 13.5).
	disassembleChunk = 4096

	// maxInstructions is how many instructions of a function disassemble lists at
	// most. No function of a program that anyone wrote has more.
	maxInstructions = 1 << 16
)

// disassemble lists the instructions of a function: the one of the selected frame, or
// the one that the location names or is in. The instruction that the selected frame is at
// and the ones that have an enabled breakpoint are marked. It works in any state of the
// program, but needs a stop to find the function of the selected frame.
func (e *Executor) disassemble(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.DisassembleArgs](cmd)
	if err != nil {
		return nil, err
	}
	fn, err := e.functionToDisassemble(ctx, args.Loc)
	if err != nil {
		return nil, err
	}
	insts, err := disassembled(ctx, e.sess.Conn(), fn, min(fn.InstructionCount, maxInstructions))
	if err != nil {
		return nil, err
	}

	current, isCurrent := e.currentAddress()
	marks := e.breakpointAddresses()
	out := Disassembly{
		Function:     fn.Package + "." + fn.Name,
		Position:     Position{Address: fn.BaseAddress},
		Instructions: make([]Instruction, 0, len(insts)),
		Total:        fn.InstructionCount,
	}
	if fn.Source != nil {
		out.File, out.Line, out.Column = fn.Source.Path, fn.Line, fn.Column
	}
	for _, in := range insts {
		addr, _ := parseAddr(in.Address)
		ins := Instruction{
			Position:    Position{Address: in.Address},
			Text:        in.Instruction,
			Current:     isCurrent && addr == current,
			Breakpoints: marks[addr],
		}
		if in.Location != nil && in.Line > 0 {
			ins.File, ins.Line, ins.Column = in.Location.Path, in.Line, in.Column
		}
		out.Instructions = append(out.Instructions, ins)
	}
	return out, nil
}

// functionToDisassemble finds the function that disassemble is about: the one that the
// selected frame is in, if there is no location; the function that a name stands for;
// and for the other forms of location the function that contains the place.
func (e *Executor) functionToDisassemble(ctx context.Context, loc *cmdlang.Location) (dapwire.FunctionInfo, error) {
	conn := e.sess.Conn()
	if loc == nil {
		_, err := e.needStop()
		if err != nil {
			return dapwire.FunctionInfo{}, err
		}
		frame, ok := e.selectedFrame()
		switch {
		case !ok:
			return dapwire.FunctionInfo{}, errStopNotFetched
		case frame.Native || frame.Address == "":
			return dapwire.FunctionInfo{}, fmt.Errorf("the selected frame (%s) is a native function: it has no instructions", frame.Function)
		}
		return conn.FunctionAt(ctx, dapwire.FunctionAtArguments{Address: frame.Address})
	}

	target, err := e.Resolve(ctx, *loc)
	if err != nil {
		return dapwire.FunctionInfo{}, err
	}
	switch target.Kind {
	case TargetFunction:
		return e.findFunction(ctx, target.Function)
	case TargetInstruction:
		return conn.FunctionAt(ctx, dapwire.FunctionAtArguments{Address: target.Address})
	default:
		return conn.FunctionAt(ctx, dapwire.FunctionAtArguments{
			Source: &dap.Source{Path: target.File},
			Line:   target.Line,
			Column: target.Column,
		})
	}
}

// disassembled reads the first count instructions of a function, which the debuggee
// gives in chunks.
func disassembled(ctx context.Context, conn *client.Conn, fn dapwire.FunctionInfo, count int) ([]dap.DisassembledInstruction, error) {
	var out []dap.DisassembledInstruction
	for len(out) < count {
		n := min(disassembleChunk, count-len(out))
		chunk, err := conn.Disassemble(ctx, dap.DisassembleArguments{
			MemoryReference:   fn.BaseAddress,
			InstructionOffset: len(out),
			InstructionCount:  n,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, chunk...)
		if len(chunk) < n {
			break
		}
	}
	return out, nil
}

// currentAddress returns the address of the instruction that the selected frame is at.
func (e *Executor) currentAddress() (uint64, bool) {
	frame, ok := e.selectedFrame()
	if !ok || frame.Native {
		return 0, false
	}
	return parseAddr(frame.Address)
}

// breakpointAddresses maps the addresses of the instructions that the debuggee bound
// breakpoints to, to the ids of the enabled breakpoints.
func (e *Executor) breakpointAddresses() map[uint64][]int {
	addrs := make(map[uint64][]int)
	for _, b := range e.sess.Breakpoints() {
		if !b.Enabled || !b.Verified {
			continue
		}
		addr, ok := parseAddr(b.Bound.Address)
		if ok {
			addrs[addr] = append(addrs[addr], b.ID)
		}
	}
	return addrs
}

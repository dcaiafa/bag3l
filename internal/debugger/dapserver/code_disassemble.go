package dapserver

import (
	"math"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// invalidInstruction is the text of the instruction that stands for an address
// outside the function (spec 13.3, "invalid" filler instructions).
const invalidInstruction = "invalid"

// disassembledInstruction is dap.DisassembledInstruction with the field that go-dap
// v0.12.0 does not have: the presentationHint of the schema, which a client uses to
// show a filler instruction as one that does not exist. A client that decodes the
// response into go-dap's type ignores it.
type disassembledInstruction struct {
	dap.DisassembledInstruction
	PresentationHint string `json:"presentationHint,omitempty"`
}

type disassembleResponseBody struct {
	Instructions []disassembledInstruction `json:"instructions"`
}

// disassembleResponse is dap.DisassembleResponse with disassembledInstruction.
type disassembleResponse struct {
	dap.Response
	Body disassembleResponseBody `json:"body"`
}

// disassemble answers disassemble (spec 13.3): the instructions of a function from
// the one that memoryReference names, moved by offset and instructionOffset, which
// add up, since an address unit is an instruction. There are exactly
// instructionCount of them. An address outside the function (before its first
// instruction, or after its last) has an "invalid" filler, with the address that
// flat 64-bit arithmetic gives it, so a client that works out addresses itself finds
// them where it expects. An instruction that a breakpoint patched is shown as the
// original.
//
// It reads bytecode that a breakpoint request patches in place, so it does it in a
// safepoint: the program is stopped for an instant if it runs.
func (g *codeGroup) disassemble(rc *RequestContext, req *dap.DisassembleRequest) (*disassembleResponse, error) {
	args := req.Arguments
	if args.InstructionCount < 1 || args.InstructionCount > maxDisassembleCount {
		return nil, requestError("instructionCount %d is out of range 1..%d", args.InstructionCount, maxDisassembleCount)
	}
	ref, err := vm.ParseAddr(args.MemoryReference)
	if err != nil {
		return nil, requestError("memoryReference: %v", err)
	}

	// The function is the one the reference is in, wherever in it: ip 0 is what the
	// index resolves, and the reference's own ip is only where the window is.
	_, _, refIP := vm.DecodeAddr(ref)
	info, err := g.ix.FuncAtAddr(ref &^ (1<<vm.AddrIPBits - 1))
	if err != nil {
		return nil, lookupError(err)
	}

	// An offset that is not within a few billion instructions of the function is
	// all filler, whatever it is: it is cut so that the sums cannot overflow.
	const far = 1 << 32
	delta := min(max(int64(args.Offset), -far), far) + min(max(int64(args.InstructionOffset), -far), far)
	from := int(min(max(int64(refIP)+delta, math.MinInt32), math.MaxInt32))

	var lines []vm.DisasmLine
	err = g.atSafepoint(rc.Context(), func() {
		lines = vm.Disassemble(info.Fn, from, args.InstructionCount, vm.DisasmOptions{Original: g.eng.OriginalInstr})
	})
	if err != nil {
		return nil, err
	}

	sess := rc.Session()
	client := sess.Client()
	insts := make([]disassembledInstruction, len(lines))
	for i, line := range lines {
		addr := vm.FormatAddr(uint64(int64(ref) + delta + int64(i)))
		if !line.Valid {
			insts[i].Address = addr
			insts[i].Instruction = invalidInstruction
			insts[i].PresentationHint = "invalid"
			continue
		}
		inst := &insts[i]
		inst.Address = addr
		inst.Instruction = instructionText(line)
		if line.IP == 0 {
			inst.Symbol = info.QualifiedName()
		}
		if line.HasLoc && line.File != "" {
			inst.Location = g.sourceOf(sess, line.File)
			col := 0 // Only the start of a statement has one.
			if line.Stmt {
				col = line.Col
			}
			inst.Line, inst.Column = g.sources.columns(line.File).clientPos(client, line.Line, col)
		}
	}
	return &disassembleResponse{Body: disassembleResponseBody{Instructions: insts}}, nil
}

// instructionText is what a client shows for an instruction: the mnemonic, the
// operands decoded, and the symbolic reading of them (the name of a variable, the
// value of a literal) after a semicolon.
func instructionText(line vm.DisasmLine) string {
	text := line.Mnemonic
	if line.Operands != "" {
		text += " " + line.Operands
	}
	if line.Comment != "" {
		text += " ; " + line.Comment
	}
	return text
}

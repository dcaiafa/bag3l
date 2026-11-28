package vm

// This file holds accessors that exist only so that tests outside package vm can
// play the part of the debugger engine in an expression evaluation: find a frame
// of the running coroutine and bind the variables the expression names (see
// compiler.CompileEval) without an inspection API, which does not exist yet. They
// are not part of the API for other users of the package.

// FrameForTest is a view of a Bag3l call frame of the running coroutine: the
// registers an evaluation needs to find the variables of the frame. The slots of
// the frame are Stack[BP-ArgSlots+i] for parameter i, Stack[BP+slot] for a local,
// and Caps[i] for a capture.
type FrameForTest struct {
	// Fn is the function the frame executes.
	Fn *Fn

	// IP is where the frame is, as compiler.EvalScope.IP wants it. A frame that is
	// waiting for a call to return, the callee being a native function or not, which
	// is every frame but the top one of the call stack, is at the ip of its call
	// instruction. The top frame of the call stack, which only a hook has to ask
	// about, is at the ip of its next instruction.
	IP int

	// BP is the index in Stack of the first local, and ArgSlots the number of
	// parameter slots, which are the ArgSlots slots below BP. They are only set
	// once the frame has run its prologue (OpInitCallFrame), and the frame has not
	// when IP is before FnDebugInfo.PrologueEnd.
	BP, ArgSlots int

	// Caps are the frame's captures: the boxes of the variables it shares with
	// the functions it was declared in.
	Caps []ValueRef

	// Stack is the operand stack the slots of the frame are in: the live slice,
	// which a call can replace by growing it, so a slot must be found again after
	// anything ran. It is nil for a frame below the body of a generator, which is
	// on the stack of the coroutine that resumed the generator, a stack that
	// FramesForTest cannot reach.
	Stack []Value
}

// FramesForTest returns the Bag3l frames of the running coroutine, innermost
// first. Frames of native functions are not in it, so the caller of a native
// function that calls FramesForTest is the first.
//
// It must be called on the goroutine running the VM, from a native function or a
// hook.
func (m *VM) FramesForTest() []FrameForTest {
	co := m.co

	var frames []FrameForTest
	stack := co.stack
	for i := len(co.callStack) - 1; i >= 0; i-- {
		f := co.callStack[i]
		if f.fn == nil {
			continue
		}

		ip := f.ip
		if f == co.frame {
			ip = co.ip
		}
		frames = append(frames, FrameForTest{
			Fn:       f.fn,
			IP:       ip,
			BP:       f.bp,
			ArgSlots: f.argSlots,
			Caps:     f.caps,
			Stack:    stack,
		})

		if f.iter != nil {
			// The body of a generator runs on the stack of the generator. The
			// frames below it are on the stack of whoever resumed it.
			stack = nil
		}
	}
	return frames
}

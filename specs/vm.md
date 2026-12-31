# Virtual Machine

The Bag3l VM is a stack-based bytecode interpreter implemented in Go in
`internal/vm`. It executes programs produced by `internal/compiler` and
provides the runtime services those programs rely on: values, calls, closures,
iterators, exceptions, `defer`, and cooperative coroutines.

This document describes the runtime architecture: the data structures, the
calling convention, the instruction set, and how the moving parts fit together.

The debugger (`specs/debugger.md`) lives outside the VM, and the VM has what it needs
in the places where it belongs: the host stack links of a generator body's frame under
"Frames", the scheduler's hold under "Hold and exclusive execution", the bits of the
interrupt word, the hooks, `OpBreak`, the inspection API and the evaluation on a scratch
coroutine under "Interrupts and shutdown", and the debug tables, the disassembler and
the instruction addresses after "Stack traces". The file map says which file has what.

## File map

| File | Role |
| --- | --- |
| `vm.go` | `VM` type, the main interpreter loop, call/iter dispatch |
| `coroutine.go` | Per-coroutine state: stack, call stack, frame pool, IP |
| `instr.go` | `Instr` struct, its accessors (`Op`, `Op1`, `Op2`) and the `OpCode` enum |
| `emitter.go` | `Emitter` used by the compiler to produce bytecode |
| `stack_depth.go` | `computeMaxStack` — static operand-stack bound per `Fn` |
| `stack_debug_on.go` / `stack_debug_off.go` | `debugStackCheck` build-tag switch |
| `program.go` | `Program` and `CompiledPackage` containers, and the accessors that walk them (`MainFn`, `Fns`) |
| `fn.go` | `Fn` — a compiled Bag3l function (bytecode + literals + metadata) |
| `closure.go` | `Closure` — `Fn` bound to a captured environment |
| `native_fn.go` | `NativeFn` — Go function exposed as a value of type `Func` |
| `iterator.go` | `Iterator`, `ILIterator` (bytecode generator), `NativeIterator`, and `MakeIterator` |
| `value.go` | `Value` interface, `TypeName`, `ValueRef`, and the operations that go through the table of a type: `EvalOp`, `ToText`, `Index`, `SetIndex`, `Slice` and `CloseValue`. See "Values" |
| `type.go` | `Type`, the type of a value and a value itself; the types of the language; `RootErrorType`, `NewType`, `NewErrorType` and `TypeOf`. See "Values" |
| `traits.go` | `Traits`, the table of the operations of a type, `SetTraits` and the predicates (`IsCallable`, ...) |
| `traits_builtin.go` | The tables of the types of `vm` |
| `program_type.go` | The types that a program creates: `NewProgramType` and `Object`, their values |
| `bool.go` / `int.go` / `float.go` / `string.go` | Primitive value types |
| `list.go` / `object.go` | `List` and `Map` collection types |
| `regex.go` | `Regex` value wrapping `regexp.Regexp` |
| `reader.go` / `writer.go` | `Reader`/`Writer` interfaces used by I/O builtins, `MakeReader`, `MakeWriter`, `CallWriter` (the call of a writer) and `CloseReader` |
| `runtime_error.go` | `RuntimeError` (the one representation of an error and of a fault), `NewError`, `WrapError`, `Recoverable`, `ErrType`, `IsFault` and `CleanupError` (which of two errors goes on when cleanup code fails while an error is leaving), sentinel errors, `wrapRuntimeError` (which calls the `OnError` hook), `RuntimeError.Injected` |
| `try_catch.go` | `tryCatch`, the entry of `frame.tryCatches` that each catch clause of an active `try` pushes; `findCatch`, which finds the clause that catches an error and which `resume` and `DebugWillCatch` share; `findImplicitCatch`, which finds the entry of a `for` loop that `resume` offers a fault; and `tryDepth`. See "Try / catch / throw" |
| `location.go` | Position-table entry (`Location`) for stack traces and statement starts; `(*Fn).Locations()` |
| `debug_info.go` | Function debug table (`FnDebugInfo`): kind, extent, parameters, locals with scope ranges, captures; `(*Fn).DebugInfo()`. Also the catch handlers of the compiler's own try blocks, which `DebugWillCatch` and `resume` read |
| `pkg_debug_info.go` | Package debug table (`PkgDebugInfo`): named globals, imports per file and per package, source files with their SHA-256; `(*CompiledPackage).DebugInfo()` |
| `debug.go` | The `Debugger` hook interface, the bits of the interrupt word, `SetDebugger`, `SetDebugTrap`, `SetNativeCallHook`, `DebugCurrent`, `DebugWillCatch`, and the patching API for breakpoints (`PatchBreak`, `RestoreInstr`, `Instrs`, `InstrAt`) |
| `debug_hold.go` | `DebugHold` and `DebugRelease`: the scheduler's hold, for the debugger engine, which cannot reach the unexported scheduler. See "Hold and exclusive execution" |
| `code_errlogger.go` | `(*VM).SetErrLogger`: replaces the function that logs the error a coroutine ended with (the standard error, by default). It is how the debugger sends what the program reports through the same writers as the rest of its output |
| `inspect.go` | The inspection API of the debugger: the coroutines, frames, slots, variables, captures, globals and generators of a program that is stopped. See "Inspection API" |
| `debug_values.go` | `(*Closure).DebugFn` and `DebugCaptures`: read-only accessors of the inspection API, for the function and the capture boxes of a closure value |
| `debug_eval.go` | `DebugEval`, which runs the debugger's expressions on a scratch coroutine while the program is stopped, `DebugEvaluating`, and the state of an evaluation that its abort shares with the interpreter. See "Debugger evaluation" |
| `eval.go` | What the debugger's expression evaluation needs: `NewClosure` and `(*CompiledPackage).AliasGlobals`. See "Expressions in the scope of a frame" below |
| `disasm.go` | The names of the opcodes and of the operators (`OpCode.String`, `Op.String`) with the shape of each opcode's operands (`opInfos`), and `Disassemble`, which decodes bytecode into `DisasmLine`s. See "Disassembler and instruction addresses" |
| `address.go` | The 64-bit instruction addresses of the debugger protocol: `EncodeAddr`, `DecodeAddr`, `FormatAddr`, `ParseAddr`, `(*Program).AddrOf`, `(*Program).FnAt` |
| `fortest.go`, `debug_eval_fortest.go` | Accessors for tests outside the package (`*ForTest`); `debug_eval_fortest.go` has what a test needs to stop the world and look at a coroutine's pending error to test `DebugEval` |
| `nil.go` | Empty placeholder file |

## Program model

A `Program` is a slice of `*CompiledPackage`, ordered so that
`Program.Packages[len-1]` is the main package
(`Program.MainPackage()`). `cmd/bag3l` constructs a `Program` via the
compiler and hands it to `vm.NewVM(prog).Run(args)`.

A `CompiledPackage` carries everything needed to execute and link a package:

- `Literals` — every constant the package can refer to by index. Functions
  (`*Fn`), strings, ints and floats all live here. The compiler deduplicates
  strings via `Emitter.stringMap`.
- `Deps` — the dependency packages (referenced by index from `OpLoadLiteral` and
  `OpLoadPkgGlobal`).
- `numGlobals` / `globals` — the globals array. `NewVM` allocates one slice
  of size `numGlobals` per package up front.
- `Globals` — the index of each global by name, with which the compiler resolves
  `pkg.name` in the packages that import this one. They can only read it.
- `params` — declared script parameters (`@param`) used by `SetParam`.
- `MainFnNdx` — index in `Literals` of the package's top-level function.
- `Metadata` — `@info` / `@param` / `@flag` annotations consumed by the CLI.
- `debug` — the package debug table: what a debugger needs to name the package's
  globals and imports and to show its source. Written by the emitter, exposed as
  a copy by `(*CompiledPackage).DebugInfo()`, and never read by the interpreter.
  See "Package debug table" below.

To walk a program from outside the package, `Program.Packages` lists the
packages in compilation order, the main one last (`MainPackageIndex()`); `MainFn()` is the
function the VM starts with, `$main` of the main package; and
`(*CompiledPackage).Fns()` lists the package's functions, nested ones included,
with their literal index. `CompiledPackage.Name` is the import path (`//sub`
expands to `<module>/sub`), and `Deps` the packages it can reach.

A `Fn` holds:

- `pkg` — back-pointer to its owning package (used to resolve `Literals` and
  `globals` when a frame is pushed).
- `name` — index into `pkg.Literals` of the function's display name string.
- `instrs` — the function's bytecode.
- `locations` — the position table, sorted ascending by `ip`; each entry says
  "from this `ip` onward, the source position is line X in file Y", and
  flags the first instruction of a source statement. Used by `getLocation`,
  which binary-searches it, to build stack traces. See "Position table"
  below.
- `debug` — the debug table: what a debugger needs to name the function's
  variables (kind, source extent, parent, parameters, locals with the ip ranges
  they are in scope for, captures). Written by the emitter and exposed as a copy by
  `(*Fn).DebugInfo()`. The interpreter reads only the catch handlers of the compiler's
  own try blocks, with which `resume` finds the entries that a fault enters. See
  "Function debug table" below.
- `minArgs` — the declared parameter count. `OpInitCallFrame` uses it to pad
  any parameters the caller omitted with `nil` so every parameter owns a
  stack slot (see "Calling convention" below).
- `maxStack` — the peak operand-stack depth above the frame's locals,
  computed by `computeMaxStack` when the emitter finishes the function
  (`Emitter.PopFn`). See "Stack overflow and growth" below.

A `Closure` is just `{fn, caps}` — an `Fn` plus a list of `ValueRef` captures.

## Coroutine and stack model

Execution state is held in a `coroutine`:

```go
type coroutine struct {
    fiber         *fiber.Fiber
    callStack     []*frame
    frame         *frame              // top of callStack (hot path)
    pkg           *CompiledPackage    // current frame's package
    stack         []Value             // operand stack
    globals       []Value             // current package's globals
    instrs        []Instr             // current frame's bytecode
    sp            int                 // operand stack pointer
    ip            int                 // instruction pointer
    framePool     []*frame            // freelist for frame structs
    pendingErr    error               // error injected by SignalError
    contextStack  []context.Context
    scratch       bool                // the coroutine of a debugger evaluation
    childCtx      context.Context     // what coroutines started by this one inherit, if not nil
}
```

`scratch` and `childCtx` are set only for the scratch coroutine of a debugger
evaluation (see "Debugger evaluation"): the inspection API does not report a scratch
coroutine, and `StartCoroutine` gives a coroutine started by one `childCtx` (through
`StartContext`) instead of its top context, which the end of the evaluation
cancels. They come after the other fields, so that the offsets of the hot ones are
as they were.

The operand stack is unified: arguments, locals, captures, and
temporaries all live on it. No instruction takes a pointer *into* the operand
stack; assignment writes into stack slots by index (see the store opcodes
below), which is what lets the backing array be reallocated when the stack
grows (see "Stack overflow and growth"). The hot fields (`frame`, `pkg`,
`globals`, `instrs`) are cached out of `frame.fn.pkg` and `frame.fn.instrs` whenever a
frame becomes current, so the interpreter loop only touches `co.*` and not
deeper pointer chains.

### Stack overflow and growth

A coroutine's stack starts at `initialStackSize` (256) slots. An
`ILIterator`'s stack starts out `nil` and is allocated on its first call,
sized to exactly what its frame needs. Both grow on demand.

Push opcodes store to `stack[sp]` without checking for room. That is safe
because each frame reserves everything it can need up front:

- **Static bound.** `computeMaxStack` (`stack_depth.go`) walks a function's
  bytecode once at compile time, following every branch, and records the peak
  operand depth above the locals in `fn.maxStack`. Each opcode has a fixed
  pop/push effect; `OpCall` additionally counts a transient peak of `nret`
  slots because results are written before being moved down over the
  callable. Catch handlers are entered at depth 1 (the error value). Where
  paths join with different depths the larger one wins. The pass panics on
  operand underflow or an unknown opcode, both of which are compiler bugs —
  **a new opcode must be added to its switch.** `OpBreak` is the one opcode
  whose case panics on purpose: the compiler never emits it, and a debugger
  patches it in after the bound is computed (see "Breakpoints: `OpBreak`").
- **Prologue reservation.** `OpInitCallFrame` calls
  `co.Reserve(padding + nLocals + fn.maxStack)` before touching the stack.
  In the common case that is one comparison per call and nothing per
  instruction.
- **Dynamic pushes.** The few pushes whose size is only known at run time
  call `co.Reserve(n)` themselves: argument expansion in `OpCall`
  (`f(list...)`), `VM.Call` (native code pushing arguments), `iterNext`, and
  `Run`.

When `Reserve` finds too little room it allocates a new backing array (at
least double, capped at `maxStackSize`), copies the live slots `[0, sp)`
and replaces `co.stack`. Consequences worth knowing:

- Nothing may keep writing through a slice of the stack across a call that
  can reach `Reserve`. The interpreter loop always goes through
  `m.co.stack`. The `args` slice handed to a native function may end up
  aliasing the old array if that function calls back into the VM; it stays
  readable and holds the right values, but it is no longer the live stack.
- While an `ILIterator` runs, `co.stack` *is* the iterator's stack, so growth
  happens there. `resumeILIterator` stores `co.stack` back into the iterator
  before switching to the caller's stack. The caller's stack is held,
  while the body runs, by the frame of the body (`hostStack`, see "Frames"),
  which is how the debugger reaches the frames below it.
- Stacks never shrink.
- Slots above `sp` are not cleared when values are popped, so a stack that
  was once deep keeps those values reachable by the GC until the slots are
  overwritten.

Two limits turn runaway programs into `ErrStackOverflow`:

- `maxStackSize` (2^20 slots, 16 MB) per operand stack.
- `maxCallDepth` (10000 frames) per coroutine, checked in
  `OpInitCallFrame` for a Bag3l function and in `callExtFn` for a native
  one. The slot limit alone does not bound recursion: every call also
  recurses on the Go stack, and each `ILIterator` runs on its own operand
  stack, so a recursive generator would otherwise never run out of slots.
  Natives can call each other without a Bag3l function between them, as
  `sort(l, sort)` does when `l` holds `sort` and itself.

`ErrStackOverflow` is a plain error, so a fault: no `try`/`catch` catches it (see
"Try / catch / throw").

Building with `-tags bag3ldebug` turns on `debugStackCheck`, which asserts
after every instruction that `sp` is within the frame's computed bound. Run
the test suite that way after changing opcodes or `computeMaxStack`;
`make test` runs it both with and without the tag.

### Frames

```go
type frame struct {
    nRet       int
    nArg       int             // arguments the caller actually provided
    argSlots   int             // parameter slots (>= nArg; omitted params padded)
    nLocals    int
    iter       *ILIterator     // non-nil if this frame is an iterator body
    fn         *Fn             // nil if this frame is an external call
    extFn      Value           // non-nil for external function frames
    caps       []ValueRef      // closure / iterator captures
    tryCatches []tryCatch
    defers     []*Closure
    ip         int             // saved across nested PushFrame
    bp         int             // base pointer into the operand stack
    deferring  deferMode       // set while the frame runs its defers; see "Defer"
    hostStack  []Value         // iterator body frames only: where the frames below live
    hostSp     int             // iterator body frames only: the host's sp when it resumed
}
```

Frames are allocated lazily and recycled through `coroutine.framePool`.
`PushFrame` saves the previous frame's `ip` and switches the cached `pkg`,
`globals`, `instrs`, and `ip`; `PopFrame` zeros the frame, returns it to the
pool, and restores the previous frame's view.

`hostStack` and `hostSp` are set by `resumeILIterator`, on the frame it pushes for
the body of a generator, and by nothing else (it is the one place the operand
stack is swapped, apart from growing). The body runs on the generator's own stack,
so the stack of whoever resumed it, the host, is otherwise held only by a Go local of
`resumeILIterator`: the two fields keep it where the debugger can find it, together
with the host's `sp`, which is where the region of the frame below ends. The
interpreter never reads them. A frame is 192 bytes with them, 160 without, and
resuming a generator costs two assignments more. See "Inspection API".

The operand stack layout for a Bag3l function frame at steady state:

```
... | argN-1 | argN-2 | ... | arg0 | local0 | local1 | ... | <temporaries>
    ^                              ^                                       ^
    bp - argSlots                  bp                                      sp
```

`OpInitCallFrame` is emitted as the first instruction of every Bag3l
function. It first **pads omitted parameters**: if the caller provided fewer
arguments than the function declares (`fn.minArgs`), it pushes `nil` for each
missing parameter so every parameter owns a slot, and bumps `argSlots` to the
declared count. It then sets `bp = sp`, advances `sp` by `nLocals`, and zeros
the local slots. Subsequent loads use `bp` as the anchor:

| Opcode | Slot |
| --- | --- |
| `OpLoadArg n` / `OpLoadArgDeref n` | `bp - argSlots + n` |
| `OpLoadLocal n` / `OpLoadLocalDeref n` | `bp + n` |
| `OpLoadGlobal n` | `globals[n]` |
| `OpLoadPkgGlobal n, dep` | `pkg.Deps[dep].globals[n]` |
| `OpLoadCapture n` / `OpLoadCaptureBox n` | `frame.caps[n]` |
| `OpLoadLiteral lit, dep` | `pkg.Deps[dep].Literals[lit]` |

The `*Deref` loads read through a lifted variable's box; `OpLoadCaptureBox`
pushes the raw `ValueRef` box (used to build a nested closure's capture list),
whereas `OpLoadCapture` auto-dereferences it.

Assignment is the mirror image — direct stores by index, each popping the value
on top of the stack:

| Opcode | Effect |
| --- | --- |
| `OpStoreLocal n` / `OpStoreLocalDeref n` | `bp + n` (direct / through box) |
| `OpStoreArg n` / `OpStoreArgDeref n` | `bp - argSlots + n` (direct / through box) |
| `OpStoreGlobal n` | `globals[n]` |
| `OpStoreCapture n` | `*frame.caps[n].Ref` |
| `OpStoreIndex` | `m.SetIndex(container, key, value)`; pops `value, container, key` |

Because omitted parameters are padded to `nil`, a parameter is just a local
that happens to be pre-initialized from the caller's argument: it can always
be read or assigned, whether or not the caller provided it. `nArg` (the count
the caller actually passed) is kept distinct from `argSlots` (the padded width
used for addressing) so that `narg()` / `args()` still report the real
argument count. When the caller passes *more* arguments than the function
declares, `argSlots == nArg` and the extra arguments are reachable only via
`args()`.

## Values

Every runtime value implements `Value`:

```go
type Value interface {
    String() string
    Type() *Type
}
```

`Type()` returns the type of the value, a package variable (`vm.IntType`,
`time.TimeType`), so it does not allocate. `TypeOf(v)` is the same with
`NilType` for nil, which has no methods, and `TypeName(v)` is the text of that
type, which is how a message names the type of a value. `String()` is the text of
a value for Go code: it takes no VM and runs no code of the program. The text that
a program writes is what `(*VM).ToText` gives.

### Traits

What can be done with a value is a property of its type. A `Type` has a table of
functions, `Traits` (`traits.go`), one for each operation: `Str`, `Call`,
`Index`, `SetIndex`, `Slice`, `Len`, `Has`, `Iterate`, `Reader`, `Writer`,
`Close` and `Op`, which evaluates the operators. A nil function is an operation
that the values do not have. `SetTraits` gives a type its table, once: from an
`init` for a type of Go (those of `vm` are in `traits_builtin.go`, and those of
`lib/` in their packages), in `NewErrorType` for an error type, and in
`NewProgramType` for a type of a program.

The VM applies an operation through the table of the value: `EvalOp`, `ToText`,
`Index`, `SetIndex`, `Slice` and `CloseValue`, with `MakeIterator`, `MakeReader`,
`MakeWriter`, `CallWriter` and the predicates `IsCallable`, `IsIterable`,
`IsReadable`, `IsWritable` and `IsIndexable`. A native uses these, and never
asserts a Go interface for what a value can do: a value of a program's type
implements none. `specs/types.md`, sections 11 and 13, has the rules.

### Operators

The operators of a type are one function, `Op`. These types have one:

| Type | Its `Op` takes |
| --- | --- |
| `Bool` | `==` of two `Bool`s |
| `Int`, `Float` | unary minus; of two `Int`s, `+`, `-`, `*`, `/`, `mod`, the comparisons and `==`; of an `Int` with a `Float` in either order, or two `Float`s, the same but `mod` |
| `Str` | `+`, the comparisons and `==` of two `Str`s |
| `time.Time` | `==`, `-` and the comparisons of two times, and `+` of a time and a duration |
| `time.Duration` | unary minus; `+`, `-`, `mod`, `==` and the comparisons of two durations; `*` of a duration and an `Int`, in either order; `/` of a duration by an `Int` or a duration. A zero `Int` is the zero duration for `+`, `-`, `==` and the comparisons, on either side |
| a type of a program | what its functions say (`specs/types.md`, section 11.4) |

`EvalOp` (`value.go`) evaluates a binary operator or a unary minus:

1. `OpMatch` and `OpIs` are decided first, so no `Op` sees them.
2. Two `Int`s, `Float`s, `Str`s or `Bool`s are evaluated in a switch on their Go
   types, which calls the function that their table calls. It is only there for
   speed, and what it does not take goes on.
3. A unary minus asks the `Op` of the type of the operand, with a nil right one.
4. `OpNE` is `OpEq` with the result negated. No `Op` sees `OpNE`.
5. If neither operand is nil, the `Op` of the type of the left one is asked, and
   then, if it refuses the operands and the types differ, that of the right one.
   Both get `(left, right)` as they are written.
6. `==` is then Go interface equality, which is pointer equality for `*Map` and
   `*List`, and any other operator is a fault: `operation not supported between
   Int and Str`.

An `Op` refuses operands with `ErrOperationNotSupported` itself, which the VM
compares with `==` and not with `errors.Is`: an error that wraps it is the failure
of an operator that was evaluated.

`ValueRef` is `struct{ Ref *Value }`. It is a heap-allocated box used to give a
variable a stable storage location independent of the operand stack. A function
argument or local is "lifted" — boxed in a `ValueRef` stored in its slot — when
an inner closure or iterator captures it (so the closure and the outer frame
share one cell). The box is created by `OpInitLiftedLocal` (locals; a captured
`for` variable gets a new one in each iteration) or `OpLiftArg` (args); lifted
slots are read with `OpLoad*Deref`, written with `OpStore*Deref`, and shared
into a closure's `caps` via `OpLoadCaptureBox`. Non-lifted variables live
directly in their stack slot and are read/written without boxing.

Assignment statements never push a pointer into the stack. The right-hand side
is fully evaluated first (leaving `v1..vN` on the stack); the lvalues are then
stored **right-to-left** so that each value is exposed on top of the stack just
as its target's container/key prefix is pushed above it, letting `OpStoreIndex`
find the value directly beneath the `container, key` pair. As a consequence, an
lvalue's container/index subexpressions are evaluated *after* the right-hand
side, and in reverse order.

A compound assignment (`a[i] += v`, `o.k -= v`, `a[i]++`) is the exception, because
it reads the element that it writes: the expressions that name the element are
evaluated once, in the order they are written (the target, then the index), and
before the right-hand side. The compiler rewrites it (`compoundAssign` in
`internal/ast/lvalue.go`) to evaluate them into two variables of its own, which the
read and the store then use:

```
t[i] op= v   =>  { var $target, $index = t, i; $target[$index] = $target[$index] op v }
t.m op= v    =>  { var $target = t; $target.m = $target.m op v }
```

A compound assignment to a variable (`a += v`) has nothing to evaluate, and is
rewritten to `a = a op v`.

The container/collection types:

- `*List` — backed by `[]Value`. Negative indices are supported by `Index`
  and `Slice`, and a nil end of a slice is the end of the list. `SetIndex`
  requires a non-negative in-range `Int` index.
- `*Map` — `map[Value]*mapNode` plus a doubly linked list of `mapNode`s, so
  iteration is in insertion order. `Put`/`SetIndex` insert at the tail
  if the key is new. `mapIter` walks the list using `GetNext`, which silently
  ends iteration if the current key was deleted mid-loop. `ForEach` cannot go on
  from an entry that was deleted.
- `String` — immutable value type wrapping `string`. The table of `Str` has no
  `SetIndex`, so assigning to an element is `Str is read-only`.

A **type** is a `*Type` (`type.go`), and a value: what the builtin `type_of`
returns, and what a program names `Int` or `time.Time`. Types are compared by
pointer, and the table of `Type` has no `Op`, so `==` is pointer identity.
`String()` is the name by which a program knows the type; an error type that a
program created has none, and its text is `error.new("<description>")`. The types
of the language are variables of `type.go`; those of a package are declared by its
generated code.

- **Error types** are `RootErrorType`, which is `error.Error`, and what
  `NewErrorType(name, desc, parent)` returns (a nil parent is the root). Only they
  have a parent, which is fixed when the type is created, so they form a tree.
  `IsA(other)` says whether a type is `other` or descends from it.
- **Capabilities** are `Iter`, `Iterable`, `Reader`, `Writer` and `Callable`. All
  but `Iter` have a test that asks the table of the type of a value: for `Iterate`;
  for `Reader` with `IsReader`, which says that the values are readers themselves;
  for `Writer`; and for `Call`. `IterType`, `ReaderType` and `WriterType` are also
  the types of the iterators, and of the readers and writers that have no type of
  their own. `IterType` has no test, since only its values are iterators. No value
  has `Iterable` or `Callable` as its type. The table of `Type` has `Call`, so
  every type is a `Callable`; `CanBeCalled` says whether a call of one can
  succeed.
- `Is(v)` is the operator `is`: whether the type of `v` is the type or descends
  from it, or the type is a capability that `v` has.

The table of `Type` has `Index` and `Call`:

- `Index` serves the read-only fields `parent` and, for an error type,
  `description`. A type with no parent gives an untyped nil `Value`: a nil `*Type`
  inside the interface would not be the nil of the language, and would not compare
  equal to it. Any other field is an error, and there is no `SetIndex`, so an
  assignment is `Type is read-only`.
- `Call` of an error type creates an error: `T()`, `T(detail)` or
  `T(detail, data)` returns `NewError(T, detail, data)`, where `detail` is a string
  and `data` is any value. A call with other arguments returns a plain error, which
  is a fault: a call that is wrong is a mistake of the program, and no `try`
  catches it.
- `Call` of any other type is that of its constructor, a `NativeFunc` that
  `SetConstructor` sets, once, never on an error type. A type without one cannot be
  called, which is a fault. A Go program that uses `vm` without `lib/global` has
  the types of the language, and cannot call them.

A **type of a program** is what `Type(name, traits)` makes: `NewProgramType`
(`program_type.go`) returns a `*Type` whose table calls the functions of the
program and checks what they return, and whose constructor makes an `*Object`,
which holds the type and a payload. `String()` of an `*Object` is the name of its
type in angle brackets.

Two types never reach a program: `fault`, that of a `*RuntimeError` with no error
type, and `ref`, that of a `ValueRef`.

The specifications are `specs/types.md` and, for errors, `specs/errors.md`.

## Instruction format

```go
type Instr struct {
    opc OpCode
    op2 uint16
    op1 uint32
}
```

A fixed 8-byte triple. Most opcodes use only `op1`; a few pack additional
fields:

- `OpCall`: `op1` packs `(narg | expandFlag)`; `op2` is `nret`.
  Flags: `CallExpandFlag = 0x80000000`, `CallArgCountMask = 0x7FFFFFFF`.
- `OpNewIter`: `op1` packs `fnIndex (24 bits low) | iterNRet (8 bits high)`;
  `op2` is the capture count. `fnIndex` is a literal of the package of the
  function that runs the instruction, not of a `Deps` entry.
- `OpNewClosure`: `op1` is the function literal index, in the package of the
  function that runs the instruction like `OpNewIter`'s; `op2` is the capture
  count.
- `OpLoadIndex`: `op2 & OptionalIndexFlag` (`0x0001`) marks an optional
  index (`?.` / `?[]`) so a missing key yields nil instead of an error.
- `OpLoadLiteral`: `op1` is the literal index; `op2` is the dependency index
  into `pkg.Deps` (allowing cross-package access to constants/functions).
  `Deps[0]` is the package itself, in every package that has code, which is why
  the loads of the package's own string, number and function literals have `op2`
  0.

Every opcode, with what its operands are. An operand that is not listed is 0 and
is not read by the interpreter. The ips of a jump are absolute: the interpreter
sets `ip` to `op1 - 1` and then increments it. `computeMaxStack`'s switch has the
stack effect of each opcode.

| Opcode | `op1` | `op2` | Effect |
| --- | --- | --- | --- |
| `OpNop` | | | Nothing. The compiler does not emit it |
| `OpJump` | target ip | | Jumps |
| `OpJumpIfTrue`, `OpJumpIfFalse` | target ip | | Pops the top; jumps if it is true (false) |
| `OpDup` | | | Pushes a copy of the top |
| `OpPop` | count | | Pops `op1` values |
| `OpCall` | `narg`, with `CallExpandFlag` | `nret` | See "Calling convention" |
| `OpNil` | | | Pushes nil |
| `OpNewClosure` | function literal index | capture count | Pops `op2` boxes, pushes a `*Closure` of the function |
| `OpNewInt` | the value (unsigned 32 bits) | | Pushes an `Int` |
| `OpNewBool` | 0 or 1 (any other number is true) | | Pushes a `Bool` |
| `OpNewMap`, `OpNewArray` | | | Push an empty map (list) |
| `OpLoadGlobal` | global index | | Pushes `globals[op1]` of the package of the running function |
| `OpLoadPkgGlobal` | global index | `Deps` index | Pushes `Deps[op2].globals[op1]`: a variable of an imported package, which has no instruction to store it |
| `OpLoadLocal`, `OpLoadLocalDeref` | local slot | | Pushes the slot (what the box holds) |
| `OpLoadArg`, `OpLoadArgDeref` | argument index | | Pushes the argument (what the box holds) |
| `OpLoadCapture`, `OpLoadCaptureBox` | capture index | | Pushes what the capture's box holds (the box) |
| `OpLoadLiteral` | literal index | `Deps` index | Pushes `Deps[op2].Literals[op1]` |
| `OpEvalBinOp` | an `Op`, the operator | | Pops two operands, pushes the result |
| `OpNot`, `OpUnaryMinus` | | | Replace the top with the result |
| `OpMapPutNoPop` | | | Puts key and value into the map below them, pops both |
| `OpLoadIndex` | | `OptionalIndexFlag` | Pops container and key, pushes the element |
| `OpArrayAppendNoPop` | | | Appends the top to the list below it, pops it |
| `OpArrayExpandElemNoPop` | | | Appends the elements of the top, an iterable, to the list below it, pops it |
| `OpRet` | number of values the `return` lists | | Returns the values above the locals, as many as the caller asked for (`nret`). `op1` is not read |
| `OpStoreLocal`, `OpStoreLocalDeref` | local slot | | Pops into the slot (through the box) |
| `OpStoreArg`, `OpStoreArgDeref` | argument index | | Pops into the argument (through the box) |
| `OpStoreGlobal` | global index | | Pops into `globals[op1]` |
| `OpStoreCapture` | capture index | | Pops into the capture's box |
| `OpStoreIndex` | | | Pops value, container and key; sets the element |
| `OpInitCallFrame` | number of locals | | The prologue; see "Frames" |
| `OpMakeIter` | | | Replaces the top with an iterator over it. The compiler does not emit it |
| `OpBeginTry` | ip of the catch handler | `i`: the entries the same `try` has pushed before this one | Pushes the entry of a catch-all clause, `{handler, nil, len - i}` (`len` before the push). See "Try / catch / throw" |
| `OpBeginTryIs` | ip of the catch handler | `i`, as for `OpBeginTry` | Pops the type of a typed clause, which must be an error type (anything else is a fault, see "Try / catch / throw"), and pushes its entry, `{handler, type, len - i}` |
| `OpEndTry` | ip to continue at | | Truncates `tryCatches` to the `base` of the entry on top, which removes the entries of the `try` being left, and jumps |
| `OpSwap` | distance | | Swaps the top with the value `op1` below it. The compiler does not emit it |
| `OpThrow` | | | Pops and throws an error, or a string as an error of the root type; any other value is a fault (see "Try / catch / throw") |
| `OpDefer` | | | Pops a closure into the frame's defers |
| `OpSlice` | | | Pops begin and end, replaces the target below them with the slice |
| `OpIterYield` | number of values yielded | | Suspends the generator. `op1` is not read by the interpreter, only by `computeMaxStack` |
| `OpIterRet` | number of values (0) | | Ends the generator. `op1` is not read |
| `OpNewIter` | function literal index, with `iterNRet` in the top 8 bits | capture count | Pops `op2` boxes, pushes an `*ILIterator` |
| `OpLiftArg` | argument index | | Boxes the argument in place |
| `OpInitLocal` | local slot | | Sets the slot to nil. Emitted for a variable declared in a loop body |
| `OpInitLiftedLocal` | local slot | | Puts a new box in the slot |
| `OpInitGlobal` | global index | | Sets the global to nil. The compiler does not emit it |
| `OpMatchList` | number of elements `n` | open: 0 or 1 (any other number is 1) | Replaces the top with a `Bool`, whether it is a `*List` with exactly `n` elements, or at least `n` if open. Any other value, nil included, gives false |
| `OpMatchMap` | number of keys `n` | open, as for `OpMatchList` | The same for a `*Map` and its number of keys |
| `OpMatchKey` | | | The key is on top and a `*Map` below it. Replaces the map with a `Bool`, whether it has the key, and the key with the value, nil when there is none. The compiler emits it only after an `OpMatchMap` that gave true, so the type of the map is not checked |
| `OpBreak` | | | A debugger's patch. See "Breakpoints: `OpBreak`" |

The `Op` of an `OpEvalBinOp` is `OpAdd`, `OpSub`, `OpMult`, `OpDiv`, `OpMod`, `OpLT`,
`OpLE`, `OpGT`, `OpGE`, `OpEq`, `OpNE`, `OpMatch` or `OpIs`; `OpUMinus`, the operator of
`OpUnaryMinus`, is not emitted in an `OpEvalBinOp`, and nothing emits `OpMod`: the grammar
has no operator for it (`mod()` is a function). `OpMatch` is the test of a value pattern
(`specs/match.md`, section 4.3), with the value on the left and the pattern on the right:
when the pattern is a `*Type`, it is whether the value is that type or `Is` of it; when the
pattern is a `*Regex` and the value a `String`, whether the regex matches somewhere in the
string; and in every other case it is `OpEq`. `OpIs` is the operator `is`, with the value on
the left and the type on the right: a right operand that is not a `*Type` is a fault.
`v is not T` compiles to `OpIs` and `OpNot`. `EvalOp` decides both before anything else, so
no `Op` of a type sees `OpMatch` or `OpIs`.

`OpEvalBinOp`, `OpUnaryMinus`, `OpLoadIndex`, `OpStoreIndex`, `OpSlice`, `OpMakeIter` and
`OpArrayExpandElemNoPop` go through the table of the type (see "Values"), so they can run
functions of the program, which use the stack above `sp` and can replace it. The operands
that are still needed stay below `sp` until the function has returned, and the result is
written to the stack as it is then. A compiled slice always has both ends: the compiler
pushes 0 for an omitted begin and nil, which is the end of the value, for an omitted end.

The fields are unexported; `Instr.Op()`, `Op1()` and `Op2()` read them, and
`(*Fn).Instrs()` returns a copy of a function's bytecode, for the debugger and
for tests.

A new opcode has a name and a rule for the disassembler as well: an entry in
`opInfos` in `disasm.go`, which `TestOpCodeNamesCoverTheEnum` and
`TestEveryOpcodeHasADisassemblyRule` fail without. A new operator needs its name in
`binOpNames`. See "Disassembler and instruction addresses".

`OpBreak` is the last opcode of the enum, so that no other opcode's number
depends on it. The compiler never emits it. A debugger patches it over an
instruction to get control before that instruction runs, and the interpreter
then executes the original: see "Breakpoints: `OpBreak`".

## Calling convention

`call(callable, narg, nret)` handles all call shapes:

| Callee | Behavior |
| --- | --- |
| `*Closure` | New frame with `fn = callable.fn`, `caps = callable.caps`; `runFrame` |
| `*Fn` | New frame with `fn = callable` |
| `*NativeFn` | `callExtFn`, which calls its Go function |
| `nil` | `ErrCannotCallNil` |
| any other value whose type has `Call` | `callExtFn`, which calls that function: a `*Type`, a writer, a file, a value of a program's type |
| other | error: `cannot call <type>`, an iterator included |

`OpCall` sets up the call from the caller's stack:

1. Decode `narg`/`nret`/`expand`.
2. If `expand` is set, the top-of-stack value is replaced with its contents:
   `nil` is dropped (narg decremented), `*List` is spread, anything else is
   an error.
3. The callable sits at `sp - narg - 1`; the arguments occupy the slots above
   it.
4. `call` runs to completion. On return, `nret` values are copied down to
   `(originalSp - narg - 1)`, overwriting the callable's slot, and `sp` is
   set so that exactly `nret` values sit at the top.

For Bag3l functions, `call → runFrame → resume` runs the callee's bytecode
synchronously; the interpreter loop is re-entered with the new top frame.
This means the Go call stack mirrors the Bag3l call stack — deep Bag3l
recursion consumes Go stack.

`callExtFn` synthesizes a frame whose `extFn` field carries the callee, a
`Value`, so that `GetFrameInfo`/`GetCallerArgs` can still introspect it. The native
function receives an `args []Value` slice that is a *view into the operand
stack*, so mutating the slice's backing array would corrupt the stack. The
function returns `[]Value` rets; they must be at least `nret` long.

Return values for native callables are copied via:

```go
copy(m.co.stack[m.co.sp - narg:], rets[:nret])
m.co.sp = m.co.sp - narg + nret
```

That is, the *callable slot is not overwritten* by `callExtFn`; instead,
`OpCall`'s outer copy moves the rets down by one more slot to consume the
callable too.

## Iterators

There are two iterator implementations behind a common `Iterator` interface:

```go
type Iterator interface {
    Value
    IterNRet() int
    Close(vm *VM) error
    IsClosed() bool
    isIterator()
}
```

### `*ILIterator` — bytecode-defined generators

Created by `OpNewIter` from an `Fn` whose body uses `yield`. The iterator
owns its own private operand stack (allocated lazily, see "Stack overflow and
growth") plus the resume state. Everything the iterator's body calls also
runs on that stack, not on the stack of whoever is consuming the iterator —
which is why iterator stacks have to be able to grow.

```go
type ILIterator struct {
    fn         *Fn
    captures   []ValueRef
    iterNRet   int                 // number of values per yield
    tryCatches []tryCatch
    defers     []*Closure
    stack      []Value
    nlocals    int
    ip         int                 // -1 means finished
    sp         int
    bp         int                 // base pointer, carried across yields
    closed     bool
    running    bool                // body is executing; see below
    resumes    uint64              // times the body has been resumed; see below
}
```

On every `Next()`, the VM:

1. Saves the host coroutine's `stack`/`sp` (`rstack`, `rsp`).
2. Swaps in the iterator's `stack`/`sp` and pushes a frame whose `ip`,
   `bp`, `tryCatches`, `defers`, `nlocals`, and `caps` come from the iterator,
   and which records `rstack` and `rsp` (`hostStack`, `hostSp`: see "Frames").
3. Runs `runFrame` until `OpIterYield` (yield) or `OpIterRet`/`OpRet` (done).
4. Copies the yielded values back to the host stack and restores the host
   `stack`/`sp`.

`OpIterYield` saves `ip`, `bp`, `tryCatches`, `defers`, `nlocals` back onto
the `ILIterator` and returns `nil` from the inner interpreter loop. `OpIterRet`
sets `ip = -1` to mark the generator finished.

`iterNext` (used by `next`, `for` and native code) is how an iterator is
advanced; an iterator cannot be called. For an `ILIterator` it goes through
`resumeILIterator`, which does the steps above and reports whether the body
yielded.

`resumeILIterator` adds one to `resumes` each time it starts the body, the first
time included, and nothing in the VM reads it. It is for the debugger
(`ILIteratorInfo.Resumes`): the saved ip does not say whether a generator ran, since
one that yields in a loop is suspended at the same yield after every resume.

The saved `bp` is in practice always 0: the compiler wraps every yielding
function so that the iterator body itself takes no parameters (see
`Func.RunPass` in `internal/ast/func_base.go`), and it starts on an empty
stack.

An `ILIterator` is not re-entrant. Its saved `ip`/`sp`/`bp` are only
written at a yield, so they are stale for as long as the body runs, and a
second activation started from them would run on the same stack slots as the
first. `resumeILIterator` therefore sets `running` around `runFrame`, and
both it and `Close` fail with `ErrIteratorRunning` (not catchable) when the
flag is set. This is reachable two ways: the body resumes or closes its own
iterator, or the body blocks (`sleep`, I/O, `co.start`) and another coroutine
advances the same iterator. Sharing one generator between coroutines is
therefore an error unless the consumers never overlap.

`Close` marks the iterator closed and runs any pending `defer`s registered
in the iterator body in LIFO order. It is idempotent — calling `Close` again
is a no-op. Defers are cleared once they run, and a defer that errors aborts
the LIFO sweep (remaining defers do not run).

### `*NativeIterator`

Wraps a Go-side `*NativeFn` plus an optional `CloseFn`. Each call to `Next`
invokes the native function; returning an empty slice (`nil, nil`) signals
end-of-iteration and triggers `Close`.

### `OpMakeIter`

Coerces the top of stack into an `Iterator`: pass-through for an `Iterator`; an
empty iterator for `nil`; what `Iterate` of the type gives for a value that has
it; and the fault `cannot iterate over value of type "<type>"` otherwise.

## Try / catch / throw

A `try` has one or more catch clauses. A catch-all clause (`catch e { ... }`)
catches every error that has a type; a fault, which has none, is never offered to a
clause of the program (see "Errors and faults" below). A typed clause
(`catch e is T { ... }`) catches an error whose type is `T` or descends from it
(`Type.IsA`), where `T` is any expression that evaluates to an error type
(`specs/errors.md`, section 4). Each clause of an active `try` is one entry of the
frame's `tryCatches` (`try_catch.go`):

```go
type tryCatch struct {
    CatchAddr int   // the handler of the clause
    typ       *Type // the type it catches; nil for a catch-all
    base      int   // len(frame.tryCatches) before the try pushed its first entry
}
```

- `OpBeginTry addr, i` pushes the entry of a catch-all clause. `OpBeginTryIs addr, i`
  pops the type of a typed clause, which must be an error type, and pushes its
  entry; any other value is a fault (`catch: Int is not an error type` for another
  type, `catch: a value of type Str is not an error type` for a value that is not a
  type), which no `try` catches. `i` is the number of entries that the same `try` has pushed before
  this one, so the entry's `base` is `len(tryCatches) - i`, with `len` taken before the
  push.
- `OpEndTry addr` truncates `tryCatches` to the `base` of the entry on top, which is
  one of its own `try`, and jumps to `addr`: past the catch blocks at the end of a try
  block, and to the next instruction before a `break` or a `continue` (see "Leaving a
  try block" below).
- The entries of a `try` are contiguous and share their `base`. They are pushed in
  reverse clause order, so the first clause is on top, and the entries are tested in
  source order by going down from the top. The compiler evaluates the types of the
  typed clauses first, in source order, before any entry of the `try` is active and
  in the scope that encloses the statement, and the begin instructions pop them in the
  reverse order. `try { B } catch a is T1 { H1 } catch b is T2 { H2 } catch { H3 }`
  compiles to:

  ```
      <T1>
      <T2>
      BeginTry    L3, 0     ; last clause first
      BeginTryIs  L2, 1     ; pops T2
      BeginTryIs  L1, 2     ; pops T1
      <B>
      EndTry      end
  L1: <store a> <H1> Jump end
  L2: <store b> <H2> Jump end
  L3: <pop>     <H3>
  end:
  ```

  A `try` with a single catch-all compiles to `BeginTry handler, 0`, its block,
  `EndTry` and the handler, as it always did. A clause whose variable is `_`, or that
  has none, pops the error instead of storing it. The statement starts at its first
  instruction, which is the first type expression when there is one, and the
  `BeginTryIs` of a clause has the position of the clause, so the fault of a type that
  is not an error type shows the line of its `catch`.
- The entries of a generator body travel with it (`iter.tryCatches`). `base` is an
  index into that same slice, so it stays valid across a yield from inside the `try`
  block.
- `OpThrow` pops the top of stack. If it's already a `*RuntimeError`, throw
  it as-is. A `String` `s` is thrown as `NewError(RootErrorType, s, nil)`, so
  `throw "s"` is `throw error.Error("s")`. Any other value, `nil` included, is a
  fault: `OpThrow` returns a plain `error`, `cannot throw "<type>": throw takes an
  error or a string` (`<type>` is `TypeName` of the value), which `resume` makes a
  fault, so no `try` catches it. To throw a value, throw an error that carries it as
  its data (`throw T("detail", value)`).

When an instruction returns an `error`, `resume` catches it:

1. `wrapRuntimeError(vm, &err)` makes `err` a `*RuntimeError` with `newRuntimeError`:
   the `*RuntimeError` that `err` is or wraps (`errors.As`), as it is, and for any
   other error a new fault around it. A plain Go error is therefore a fault, wherever
   it comes from. The first time it sees an error it also captures the stack trace and
   calls the debugger's `OnError` hook (see "Debugger hooks").
2. The frame's `try` statements are offered the error. For an error that has a type,
   `findCatch(f, n, err)` looks for the clause that catches it among the entries
   `f.tryCatches[:n]` (`n` is all of them here), and returns it with the `base` of its
   `try`. It does not change the frame. It looks at the `try` statements from the
   innermost, the one that has the top entry. Within a statement it tests the clauses in
   source order, from the top entry down: a catch-all matches, and a typed clause matches
   when `err.ErrType().IsA(typ)`; the first that does wins. A statement none of whose
   clauses matches is passed over, and the search goes on with the entries below its
   `base`. A fault is never offered to a clause of the program: `findImplicitCatch(f, n)`
   returns the innermost entry whose handler the function's debug table records as
   implicit (the `try` that the `for` rewrite adds, see below), with the `base` of its
   `try`, and no other entry is tested. It does not change the frame either.
3. If nothing matches, the frame is popped and the error propagates up, after its defers
   run: no clause of the frame catches an error that has a type, or the frame has no
   implicit entry for a fault. It is the same `*RuntimeError` that goes up, with its
   stack, and the `try` statements of the frame that did not catch it go with the frame.
   If a defer fails while the error unwinds the frame, `CleanupError` says which of the
   two goes on (see "Errors and faults").
4. Otherwise, the catch block is entered: `tryCatches` is truncated to the `base` of the
   `try` that caught the error (for a fault, the implicit one), which also drops the
   entries of the statements inside it that did not match, so a `try` of the program
   between the top of `tryCatches` and an implicit entry is left without being entered;
   then `ip = catchAddr`, `sp = bp + nLocals + 1`, and the `*RuntimeError` itself is
   pushed as the single value at the top of stack. The catch block reads its fields via
   `RuntimeError.Index` (see "The error value"). The handler of an implicit entry throws
   the same `*RuntimeError` again, and `resume` offers it to the entries that are left.

`DebugWillCatch` calls `findCatch` as well, so that what the debugger predicts is what
`resume` does for an error that has a type.

**The error value.** `*RuntimeError` is the one representation of an error and of a
fault: the value that an error type creates, the value that a catch block binds, and
the Go `error` that propagates through the frames. Its fields:

- `Err` is the Go error: the one of a fault (what a native function or the
  interpreter returned, an injected error), or the one that a typed error wraps
  (`WrapError`). It is nil for an error that `NewError` created.
- `Stack` is the stack that was captured when the error was first raised (see
  "Stack traces").
- `errType`, `detail` and `data`: `NewError(t, detail, data)` sets all three, the
  type (a nil `t` is `RootErrorType`), the detail and any value that the error
  carries; `WrapError(t, err, data)` sets `Err`, the type and the data, and not the
  detail. They are zero for a fault. `Recoverable()` says whether `try` can catch the
  error: it is true when `errType` is set. Neither constructor sets `Stack`, so
  `wrapRuntimeError` captures the stack and calls `OnError` when the error is first
  thrown, as for every other error.
- `injected` is set by `SignalError`, on the fault that it creates (see
  `RuntimeError.Injected`).

`ErrType()` is the type of the error: the one it was created with, and nil for a
fault, which no type describes. `Data()` is the data, nil if there is none.

`Message()` is the message, without the stack. When `Err` is set it is the text of
`Err`, without the stack of a `*RuntimeError` that `Err` is or wraps (the `Error()` of
a `*RuntimeError` ends with its stack, and a message never has one). Otherwise, for an
error that has a type, it is the description of the type and the detail joined by
`": "`, leaving out whichever is empty, and `<no message>` when both are. `Error()` is
the message followed by the stack.

`Index` serves the read-only fields `message` and `data`. Any other field is a fault.
`Type()` is the type of the error, and `fault` for one that has none. A program never
holds a fault, but a debugger does (`$error`), and `$error is error.Error` is false for
one, which agrees with no clause catching it.

A builtin returns an error with a type by returning `vm.NewError(t, detail, data)`,
`vm.WrapError(t, err, data)` or a helper of `lib/core/errors.go`: `newRuntimeError`
finds the `*RuntimeError` with `errors.As` and uses it as it is, so the error that the
program catches is that one, with its type and data. `WrapError` is for a Go error that
the builtin classifies: the message of the error it creates is the text of `err`, and
`Unwrap` returns `err`, so `errors.Is` and `errors.As` see through it from Go. It always
creates a new error, also when `err` is or wraps a `*RuntimeError`: that one is
replaced, and the program sees the type `t`, the message of the inner error, the stack
of the native that wrapped it, and the debugger is told again. A wrapped fault becomes
catchable.

**Errors and faults.** An error is catchable if and only if it has a type
(`specs/errors.md`, D7). `throw x` is the language's `error`-equivalent: a condition the
program chose to signal, catchable by `try`/`catch` by its type, and defers run before
propagation. A failure of the environment or of input data that a builtin reports (a
missing file, malformed input, a failed command, a deadline) is such an error too, of
one of the library types `error.IO`, `error.NotFound`, `error.Parse`, `error.Exec` and
`error.Timeout`. Everything else is a **fault**, the panic-equivalent: divide by zero,
"type not indexable", stack overflow, a builtin used wrongly. A fault is a bug or an
invariant violation that leaves the program in an undefined state, so `try`/`catch`
deliberately cannot catch it, a catch-all and `catch e is error.Error` included. An
interrupt is a fault as well, so that no clause can swallow it (see "`SignalError`").
The defers of every frame a fault leaves run, the iterator of every `for` loop it leaves
is closed (see "The `for` statement has a try block of its own"), and the fault ends the
coroutine that raised it (`Run` returns the first error that a coroutine ended with).
Missing-data conditions that are *not* bugs have their own non-throwing syntax (`?.`,
`?[]`) so users do not reach for `try` as a substitute.

A plain Go `error` is a fault (D8), wherever Go code gives it to the VM
(`specs/errors.md`, sections 6.7 and 6.8):

- An instruction of the interpreter loop that fails (divide by zero, a call of nil, a
  type error, ...) returns a plain error, and so do the errors of the VM's own API
  (`ErrCannotCallNil`, `cannot call "<type>"`, `ErrIteratorClosed`,
  `ErrIteratorRunning`, `ErrStackOverflow`, the errors of `VM.EvalOp`): they are faults
  wherever they surface, and a native function that gets one back from `VM.Call`,
  `VM.IterNext` or `VM.EvalOp` and returns it as it is passes the fault on. New
  VM-level errors get this behavior by just returning a plain `error`.
- An error returned by a **native function**, or by the `next` function of a native
  iterator, is a fault unless it is or wraps a `*RuntimeError` that has a type:
  `callExtFn` and `iterNext` make a fault of any other (`wrapRuntimeError`). That
  covers the argument errors of the generated stubs (`stub.ErrInsufficientArgs`,
  `stub.ErrTooManyArgs`, `stub.ErrInvalidArg`), every builtin used wrongly, and the
  errors that the VM raises about a native (it returned too few values).
- A builtin makes an error catchable only by giving it a type, with `vm.NewError`,
  `vm.WrapError` or a helper of `lib/core/errors.go` (`IOError`, `ParseError`,
  `ContextError`), and only for a failure that the program could not have ruled out
  beforehand: a failure of the environment or of data that comes from outside.
  `specs/errors.md` section 6.8 lists which builtin raises which library type. A mistake
  of the caller (an argument of the wrong type or value, an object in the wrong state, a
  callback that returns the wrong shape) is a fault.
- An error that Bag3l code raised and a native got back (from a callback, `VM.Call`,
  `VM.IterNext`, a reader backed by `stream()`) passes through the native unchanged when
  it returns it as it is or wraps it with `%w`: the program sees that error, catchable
  if it was and a fault if it was (D11). The helpers of `lib/core` leave such an error
  alone, and a native that rewraps it with `%v` makes a fault of it. A native that also
  fails while it closes an iterator or a reader returns the error of the close when
  nothing else failed, and otherwise combines the two with `vm.CleanupError` (below;
  `core.CloseIter`, `core.CloseReader`; `specs/errors.md` section 6.10).

**Two errors.** Cleanup code can fail while an error is leaving: a defer of the frame that
is being unwound, the close of an iterator, the close of a reader. One error goes on: the
one that was leaving, unless the error of the cleanup is a fault and the one leaving is
not (`specs/errors.md`, D12 and section 6.5). A fault ends the program, so it is never
lost to an error that a caller could catch, and that includes an interrupt that is
delivered while the cleanup runs. `vm.CleanupError(err, cleanupErr)` is the only place
that decides, and every site of cleanup code calls it: with a nil `err` it is
`cleanupErr`, and when both are faults, or both have a type, the first goes on.
`vm.IsFault(err)` is its test: any error that is not nil and is not, or does not wrap, a
`*RuntimeError` that has a type. The one exception is an error with a type that a host
injects (`SignalError`): it replaces the error that a frame is returning, and the one
that the handler of a `for` loop is about to rethrow, without going through it (see
"Bugs and quirks"). The sites are:

- `resume`, for a defer that fails while an error unwinds its frame. When the error that
  was unwinding goes on, the error of the defer is folded into its text (`defer threw
  error: ... while handling error: ...`), and the next frame up collapses the pair back to
  the original. When the fault of the defer goes on, it is the error of the frame as it
  is, with no wrapper: it was raised, and `OnError` was called, in the frame of the defer.
- `iterNext`, for the close of a native iterator whose `next` failed. The error of the
  close, when it goes on, is wrapped (`wrapRuntimeError`) after the close, which is where
  it is raised: the wrap of the error of `next` came before the close, because closing
  runs the defers of a generator.
- `$close_iter`, which the `for` rewrite calls with the error that is leaving the loop.
- `core.CloseIter`, and the natives that close an iterator or a reader while an error of
  their own is leaving: the close in `filter` after its callback failed, the closes in the
  `Next` of `map`, `probe_iter`, `flatten` and `take`, the `Close` of `flatten`, which
  closes two iterators, and the closes of a reader after a failed read (`file.read_all`,
  `file.write_to`, `json.decode`, `buf.read_from`, `core.ReadString`). `Process.closeStdin`
  (`lib/exec`) applies the rule to the error that the `Process` recorded, with `io.EOF`
  counting as none, and returns the error of the close itself: `Process.Close` returns
  it, so that a consumer that stops reading early (a `break`, an error in the loop that
  reads the `Process`, `close(p)`) gets it and applies the rule with the error it has.
  The status of the command is still dropped then.

**`try` assumes an empty operand stack.** Entering the catch block resets
`sp` to `bp + nLocals + 1`, discarding any temporaries the frame had pushed
when the error occurred. That is correct only because `try` is a statement
and statements start with nothing above the locals; nothing enforces it.
`computeMaxStack` makes the same assumption (handlers start at depth 1). The types
of the typed clauses are temporaries too, until the begin instructions pop them. An
error that one of the expressions raises is caught by a `try` outside this one, never
by this one, whose entries are not pushed yet.

**The variables of a `for` are new in each iteration.** The rewrite declares them once,
before the loop, and assigns to them from `$next` in the continue block. That assignment
puts a new box (`OpInitLiftedLocal`) in the slot of each variable that a closure captures,
after `$next` returns and before the store, so a closure keeps the variable of the iteration
that created it (`SimpleRefLValue.Renew`). The last `$next`, which ends the loop, stores nil
in a box that no closure has. Nothing is emitted for a variable that is not captured.

**A `for` does not see the names of the program.** The rewrite calls `$iterate`, `$next`
and `$close_iter`, which a program cannot declare. The first two are aliases of the
builtins `iterate` and `next` (`lib.RegisterAll`), so a program that declares functions
with those names does not change what its loops do.

**The `for` statement has a try block of its own.** `internal/ast/for_stmt.go`
rewrites `for x in e { ... }` into a loop inside
`try { ...; $close_iter($iter, nil) } catch $e { $close_iter($iter, $e); throw $e }`,
which closes the iterator when the loop ends and when an error leaves it. The frame of
a function with a `for` loop therefore has an entry in `tryCatches` for as long as the
loop runs. An error with a type raised in the loop is caught there, the iterator is
closed, and the same `*RuntimeError` is thrown again, which does not call `OnError` a
second time (see "Debugger hooks"). A fault enters it as well, and only this clause
sees it (`findImplicitCatch`): the iterator is closed, the same fault is thrown again,
and no `try` of the program is entered, so the fault closes the iterator of every loop
that it leaves in a frame, innermost first, before the defers of that frame run.

The second argument of `$close_iter` is the error that is leaving the loop: nil when the
loop ended or broke, and the error that the handler caught otherwise. With nil it returns
the error of closing the iterator, so that it leaves the loop. Otherwise it returns that
error only when it goes on instead of the one that is leaving (`CleanupError`: a fault,
while the one leaving has a type), and drops it when it does not: the handler throws `$e`
again. The compiler records the handler of such a block as implicit in the function's
debug table (`Emitter.DeclareImplicitCatch`, the `ast.NewImplicitTryCatchStmt` of the
`for` rewrite), which is how `DebugWillCatch` tells it from a `try` that the user wrote
and how `resume` finds the entries that a fault enters. The code emitted is the same as
for a `try` of the user's.

**Leaving a try block.** A `break` or a `continue` emits, before its jump, an
`OpEndTry` that goes on with the next instruction for each `try` whose try block it
leaves, innermost first. A `try` whose catch clause the statement is in has none: the
unwinder removed its entries. Nothing is emitted for the `try` of the `for` rewrite,
which is around the loop. A `return` emits nothing either: its entries stay on a frame
that ends, and the frame's `try` blocks are not consulted for an error that its defers
raise.

Defers run on the panic path as well: when a fault escapes a frame, the frame's
`defers` are invoked LIFO before propagation continues. This preserves the "bugs can't
be caught by `try`/`catch`" stance — only the cleanup side runs, not user error-handling
logic. If a deferred closure itself fails, `CleanupError` decides which of the two errors
goes on: the propagating one, unless the error of the defer is a fault and it is not. The
error of the defer is wrapped onto the propagating one when that goes on (`defer threw
error: … while handling error: …`), and the next frame up collapses it back to the
original `*RuntimeError`, so the error of the defer is lost (see "Bugs and quirks"). When
the fault of the defer goes on, it is the error of the frame as it is.

## Defer

`OpDefer` pops a `*Closure` and appends it to `frame.defers`. Anything else on top
of the stack, a `*Fn` or a `*NativeFn` for one, is a runtime error (`cannot defer
"<type>"`, not catchable). The compiler emits it right after the `OpNewClosure` of the
`defer` statement's thunk.

On normal frame return (`OpRet`), `resume` invokes `runDefers`, which calls
each deferred closure in LIFO order. On any error that escapes the frame — a
fault that no implicit entry of the frame takes (see "The `for` statement has a try block
of its own"), or an error with a type that no clause of the frame catches — `runDefers`
also runs. A defer that fails then does not replace the propagating error: its error is
wrapped onto the message of that one, which goes on, unless the error of the defer is a
fault and the propagating error is not (`CleanupError`), in which case the fault goes on.
On the catch path (an error with a type that a clause of the frame catches, or a fault that
the implicit entry of a `for` loop takes: `findCatch` or `findImplicitCatch` finds one),
defers do *not* run; they remain on the frame and run when it later
returns or unwinds. An error with a type that no clause of the frame catches,
because every active `try` has only typed clauses of other types, escapes the
frame like any other.

While `runDefers` calls the defers of a frame it marks the frame
(`frame.deferring`) with why: `deferringOnReturn` after a normal return,
`deferringOnError` when an error is unwinding the frame. A frame with no defers
is not marked, and the mark is never cleared: the frame is popped as soon as
`runDefers` returns. Only `DebugWillCatch` reads it. A frame that runs its
defers is leaving, so its `tryCatches` are not consulted for an error that
escapes one of the defers, whatever is left on its list. After a normal return
that error goes on to the frames below, as itself. On an error path it does not:
`resume` folds its message into the error that is unwinding the frame, which goes
on instead, so the error from the defer is never caught. The exception is a fault from
the defer while the error that is unwinding has a type: the fault goes on in its place
(`CleanupError`), and no clause catches it either.

## Coroutines and the fiber scheduler

`VM` is backed by a `fiber.Scheduler`. Each Bag3l coroutine corresponds to
one `*fiber.Fiber` which in turn owns a real goroutine. The scheduler is
*cooperative*: at most one fiber runs logical code at a time; fibers yield
by calling `Block` or `SwitchToNew`.

- `VM.Run(args)` creates the initial coroutine, starts the main function, and
  blocks until the scheduler drains, that is, until every coroutine has
  exited. It then runs `shutdown` and returns the first error a coroutine
  ended with.
- `VM.StartCoroutine(callable)` creates a new coroutine and uses
  `Scheduler.SwitchToNew` to run it immediately, parking the current fiber. The new
  coroutine's base context is the starter's `StartContext()`: its top context, except
  for a scratch coroutine, whose children get `childCtx` (see "Debugger evaluation").
- `VM.Block(f)` is the bridge for blocking native operations. The active
  fiber goes into the `blocked` queue while `f(ctx)` runs concurrently on
  this fiber's goroutine; other ready fibers can be scheduled in the
  meantime.

The single `VM.co` pointer always points to the *currently active* coroutine.
Each entry point that may change which fiber is running is responsible for
re-establishing `m.co`:

- `newCoroutine`'s startup closure assigns `m.co = co` before it begins
  executing. It runs on the new fiber's goroutine, and it is where the
  debugger hooks `OnCoroutineStart` and `OnCoroutineExit` are called (see
  "Debugger hooks" below).
- `StartCoroutine` saves `prev := m.co`, switches, then restores
  `m.co = prev` after coming back.
- `Block` does the same with `self := m.co`.
- `DebugEval` sets `m.co` to its scratch coroutine inside the scratch fiber's
  function, and restores what it found in a `defer` of that function, before the
  fiber terminates and the scheduler hands the active slot back (see "Debugger
  evaluation").

The interpreter loop itself never reschedules implicitly — only operations
that go through `Block`/`StartCoroutine`/`SwitchToNew` can move execution to
a different fiber. The loop has no preemption point of its own (apart from
`processInterrupt` checks).

### Hold and exclusive execution

For the debugger (`specs/debugger.md` section 7.5) `fiber.Scheduler` can stop
the world and run code of its own on the stopped program. The VM passes `Hold`
and `Release` on to the debugger engine as `VM.DebugHold` and `VM.DebugRelease`
(`debug_hold.go`, whose doc comments restate what the caller has to know).
`VM.DebugEval` runs the debugger's expressions under `RunExclusive`, with the
scheduler held by its caller (see "Debugger evaluation"); the inspection API
lists coroutines with `Snapshot`.
The invariants are the doc comments on `Hold`, `Release` and `RunExclusive` in
`internal/fiber/scheduler.go`; in short:

- `Hold() (idle <-chan struct{})` stops the scheduler from dispatching until
  the matching `Release()`. It never waits and it nests. A fiber that finishes
  `Block` while held queues as ready, in completion order, and resumes in that
  order after the last `Release`. The active fiber is not interrupted: it runs
  until it blocks, terminates or parks (the debugger parks it inside a hook).
  `SwitchToNew` by it still starts the new fiber at once, since that is a
  hand-off and not a dispatch; the debugger's trap flag (spec 7.1) is what
  stops that fiber at its first instruction.
  `idle` is closed as soon as the scheduler is held and no fiber is active
  (immediately if none is), and never while one is. Nested holds share it.
  `Release` without a `Hold` panics. A hold taken before `Run` does not delay
  the first fiber.
- `RunExclusive(f *Fiber) (ran bool)` runs the debugger-owned fiber `f` as the
  active fiber, while the scheduler is held and the world is stopped: no fiber
  is executing (none is active, or the active one is parked in a hook). `f` may
  `Block` and `SwitchToNew`; nothing else is dispatched meanwhile, and fibers it
  starts are held afterwards like the others. The fiber that was active stays
  visible to `ForEachFiber`, and gets the active slot back in the same critical
  section as `f`'s termination, so `Run` never sees an empty scheduler. It
  returns `false` without running `f` if `Run` is not live (the program has
  exited), and panics if it is not held or another `RunExclusive` is running.
  That the world is stopped cannot be detected: calling it while a fiber
  executes deadlocks the program. `Release` panics if it would drop the last
  hold while `f` runs.
- `Snapshot() []Status` lists the fibers that `ForEachFiber` visits, each with its
  `State`, read in one critical section: `Running` (the active fiber, and the one
  parked underneath a `RunExclusive`), `Ready` (in the ready queue, whether it
  called `SwitchToNew` or finished its `Block`) or `Blocked` (inside `Block`). The
  inspection API builds the state of a coroutine on it. A fiber is not `Blocked`
  for the whole of a stop: it becomes `Ready` when its blocking function returns,
  which a hold does not prevent. Unlike `ForEachFiber`, whose callback runs with
  the scheduler's mutex held and so may not call the scheduler, it takes the mutex
  itself and returns a copy.

`RunExclusive` hands control back to the parked fiber when `f` terminates, so
VM code run under it shares `m.co` with that fiber and must restore it before
the fiber ends, as `Block` does; `DebugEval` does.

## Interrupts and shutdown

### The interrupt word

`VM.interrupt` is an `int32` that the interpreter loads atomically before
every instruction. It is a bitmask (the constants are in `debug.go`):

| Bit | Set by | Meaning |
| --- | --- | --- |
| `intrError` | `SignalError`, the abort of an evaluation | An error was injected and has not been taken yet: by `SignalError`, for every coroutine, or by the abort of a debugger evaluation, for its scratch coroutine alone (see "Debugger evaluation"). One-shot: cleared when the errors are handed to the coroutines. |
| `intrDebug` | `SetDebugTrap(true)` | The debugger wants control before the next instruction. Sticky: only `SetDebugTrap(false)` clears it. |

Zero, the common case, means "keep going". Every writer changes only its own
bit, with an atomic OR (set) or an atomic AND with the complement (clear).
Storing a whole word would erase the other bit: `SignalError` would drop the
sticky debug bit, and `SetDebugTrap` would drop an error that was injected but
not taken yet.

### `SignalError`

`VM.SignalError(err)` is thread-safe and is the public way to push an error
into the running program from outside the interpreter (e.g. Ctrl-C). It applies the
rule that every error from Go code follows (see "Try / catch / throw"), with
`newInjectedRuntimeError`: an `err` that is or wraps a `*RuntimeError` is delivered as
it is, so one that has a type is caught by its type like a thrown error, and any other
`err` is delivered as a fault, marked as injected (`RuntimeError.Injected()`). An
interrupt is therefore a fault: `cmd/bag3l` injects `errors.New("SIGINT")` for SIGINT
and SIGTERM, no clause catches it, a catch-all included, the defers of every frame it
leaves run, the iterator of every `for` loop it leaves is closed, and `Run` returns it.

Only the fault that `SignalError` creates is marked: it runs on any goroutine and must
not write to an error that the program may be reading. The VM takes over a
`*RuntimeError` that it is given, though: it sets its stack when a coroutine raises it,
so a host injects a new error each time and does not read the value afterwards.
`SignalError` stores the result in `m.injectedErr`, ORs `intrError` into `interrupt`,
and cancels every blocked fiber's context via `Scheduler.CancelBlocked`. Only one
injected error is kept: a second call before the first is taken replaces it.

`SignalError` does not capture a stack trace. Doing it on the signalling
goroutine read the running coroutine's state (`m.co`, its call stack) from
another goroutine, a data race. The stack is captured where the interpreter
raises the error, on the VM's goroutine (see "Stack traces"), so it is the
stack of the coroutine that raises the error first, at the point where the
error is delivered. If that coroutine was blocked in a native function, the
function's frame is already gone.

#### A fiber that blocks after `SignalError`

`CancelBlocked` is a pulse: it reaches the fibers that are blocked when it runs. A
fiber that enters `Block` afterwards, and before the error is delivered to it, would
block for as long as its operation lasts, with the error pending. The case that
matters is a coroutine that is stopped in a debugger hook when the program is
terminated (`OnTrap` or `OnBreak` before the call of `sleep(3600)`, `OnNativeCall`
for `sleep`): the hook returns, the instruction it stopped before runs, and the
native function blocks. `VM.Block` therefore looks for such an error itself, after
the fiber has joined the blocked list, and if there is one it hands `f` a context
that is already cancelled, so that the native function returns at once and the
interpreter replaces what it returns with the injected error. Two places hold the
error, and `Block` looks in both:

- `injectedErr`, where `SignalError` published it and no coroutine has taken it
  (`injectedErrorPending`, under `VM.mu`). `SignalError` publishes the error and calls
  `CancelBlocked` inside one critical section of `VM.mu`, and `Block` asks, under
  `VM.mu`, after it has joined the blocked list, so the two are ordered one way or the
  other. If `Block` asks first, the fiber is in the list when `CancelBlocked` runs, and
  is cancelled by it. If it asks after, it finds the error, unless a coroutine has taken
  it meanwhile. That coroutine ran after the fiber blocked (the fiber was the active one
  until then), and `takeInjectedError` calls `CancelBlocked` when it takes an error, so
  it cancels the fiber, which is in the list. No order loses the wake-up.
- `pendingErr` of the coroutine, where a coroutine that ran while this one was not
  running left the error it took for every coroutine. It is read before the fiber
  blocks, while it is still the active one, which is when no other fiber writes the
  field. It matters for a native function that blocks twice in a row (a read in
  chunks): the first operation is cancelled, the error is taken for it by another
  coroutine, and when it goes on the second one has nothing else to cancel it.

Nothing of this is on a hot path: `Block` is a blocking operation, which costs a
goroutine switch anyway, and the interpreter loop is not touched. The scratch
coroutine of an evaluation is not a special case: a global error reaches it like any
coroutine, and its own abort needs no check, because its blocking context is
cancelled once and for all (see "Debugger evaluation").

### `processInterrupt`

`resumeWithoutRecovery` calls `processInterrupt` before every instruction. It
is split in two so that the check is one atomic load and one compare with zero,
inlined into the loop:

- `processInterrupt`, the fast path: `if atomic.LoadInt32(&m.interrupt) != 0 {
  m.processInterruptSlow() }`. When it was a single function it cost 262
  against the inliner's budget of 80, so every instruction paid for a call. Now
  it costs 67 (Go 1.27). `TestProcessInterruptFastPathInlines`
  (`internal/vm/zero_cost_test.go`) compiles the package with
  `-gcflags=-m=2` and fails if it stops being inlinable or stops being inlined,
  so nothing may be added to it.
- `processInterruptSlow`, out of line. It delivers `intrError` first:
  `takeInjectedError` clears the bit and copies the injected error to *every*
  coroutine's `pendingErr`, so that whichever fiber resumes next surfaces it, and
  cancels the blocked fibers (see "A fiber that blocks after `SignalError`"). If the
  abort of a debugger evaluation is pending it hands that to the scratch coroutine
  only, after the other, so that the abort, which no `try` can catch, is what the
  scratch coroutine surfaces when both are there. Then, if `intrDebug` is set, a
  debugger is attached, no error is pending for the running coroutine and no debugger
  evaluation is running (`DebugEvaluating`), it calls `Debugger.OnTrap`. When an error
  is pending the loop returns it instead of executing the instruction, so there is
  nothing to trap before.

The loop's `defer`, which runs whenever the loop ends, calls
`takeInterruptError` instead, which only delivers an error. No instruction
follows, and `co.ip` is still the ip of the instruction that just ran, so a trap
there would report that instruction a second time, at the end of every call.

### Debugger hooks

`debug.go` declares the `Debugger` interface that the debugger engine
implements, `VM.SetDebugger(d)` (call it before `Run`; nil detaches) and
`VM.SetDebugTrap(on)` (any goroutine, any time). `VM.dbg` is `nil` without a
debugger, and every hook call except `OnBreak` is behind a `m.dbg != nil`
check (an `OpBreak` can only be in the bytecode if a debugger patched it in; see
"Breakpoints: `OpBreak`"; `OnNativeCall` is behind its own flag first, see
"`OnNativeCall` and `SetNativeCallHook`"). `dbg` is the last field of `VM`, so
that `co` and `interrupt`, which the loop reads on every instruction, keep their
offsets; a test checks it.

A hook is called synchronously on the goroutine that was running the VM, and
the VM goes on when it returns, so a hook stops the world by not returning.
Hooks never run concurrently with each other. The implementation of the interface
is the debugger engine (`internal/debugger`): its package documentation describes
how it stops and resumes the world from these hooks (the states, the stop protocol,
safepoints, events and the locks), and what it does with each of them.

| Hook | Called | On |
| --- | --- | --- |
| `OnTrap(m)` | Before the instruction at `co.ip`, once per instruction while `intrDebug` is set. Not when an injected error is about to be delivered, not where the loop ends, and not during a debugger evaluation. The hook can clear the bit. | The running coroutine's fiber |
| `OnCoroutineStart(m, id)` | Once per coroutine, the main one included, from `newCoroutine`'s startup closure: `m.co` is the coroutine and it has run no instruction. A coroutine started by `StartCoroutine` runs at once, so this is before its starter continues. Not for the scratch coroutine of an evaluation, but for the coroutines the evaluation starts, with `DebugEvaluating()` true. | The coroutine's fiber |
| `OnCoroutineExit(m, id, err)` | Once per coroutine that started, when its function has finished: all frames are gone and the error is logged. `err` is the error it ended with, nil if none. Not for a scratch coroutine; for one that an evaluation started, with `DebugEvaluating()` true if it finishes during the evaluation. | The coroutine's fiber |
| `OnExit(m, err)` | Once per `Run`, as the last thing before it returns: every coroutine has exited and `shutdown` has run. `err` is what `Run` returns, the first error a coroutine ended with. `m.co` is stale. Also called when `Run` fails before it starts (more arguments than an operand stack holds), with that error: no coroutine started and `shutdown` did not run. Not affected by evaluations. | The goroutine that called `Run`, which is no fiber's |
| `OnBreak(m)` | When the interpreter reaches an `OpBreak`: `co.ip` is the patched instruction, which has not executed. It returns the original instruction, which then executes without being fetched again, so it must never return `OpBreak`. When `intrDebug` is set, `OnTrap` for the same ip comes first. Also called during an evaluation, because only the debugger knows the original: the hook must see `DebugEvaluating()` and return it at once, without stopping. | The running coroutine's fiber |
| `OnError(m, err)` | The first time an error is raised: `wrapRuntimeError` calls it at the point where it first captures the error's stack trace (`err.Stack == nil`), once `err.Stack` is set, before defers run and before any frame is popped. Not for the later wraps of the same error, and not during a debugger evaluation. See "`OnError`". | The raising coroutine's fiber |
| `OnNativeCall(m, fn)` | Before a native function runs, when `SetNativeCallHook(true)` was called and a debugger is attached: `callExtFn` calls it with the native frame on the call stack, before it reads the arguments. Not for the `next` function of a native iterator, which `iterNext` calls directly, and not during a debugger evaluation. See "`OnNativeCall` and `SetNativeCallHook`". | The calling coroutine's fiber |

`id` is the id of the coroutine's fiber (`fiber.Fiber.ID`), which is the
debugger's thread id: positive, unique, never reused, not necessarily
consecutive. The main coroutine is 1. A coroutine that cannot start (the
callable of `co.start` is a native function) still takes an id. A value
that is not callable at all is rejected before `StartCoroutine` runs, as an
argument error, and takes none.

**During a debugger evaluation** (`DebugEval`; `VM.DebugEvaluating()` is true) the
debugger is using the stopped program and the hooks hold off, for the scratch
coroutine and for the program coroutines that the evaluation starts and that run
meanwhile ("Breakpoints, watchpoints, stepping and error stops are disabled",
`specs/debugger.md` section 11.2): `OnTrap`, `OnError` and `OnNativeCall` are not
called, `OnBreak` is, and has to return the original instruction without stopping,
and `OnCoroutineStart` and `OnCoroutineExit` are called for the coroutines the
evaluation starts and not for the scratch one. The checks are in the paths that are
already out of line (`processInterruptSlow`, `wrapRuntimeError`,
`callNativeCallHook`), not in the interpreter loop: the debug bit and the native
call flag can stay set through an evaluation, and then every instruction of it takes
the slow path, which tests `DebugEvaluating` and returns. The VM cannot make
`OnBreak` follow its rule; `DebugEvaluating` is how the hook knows it must. See
"Debugger evaluation".

After a stop in a hook, an error injected while the world was stopped is delivered
at the next instruction boundary, so the instruction the stop was before runs first:
after `OnTrap`, the one the trap was before, after `OnNativeCall` the native function.
If that instruction blocks in a native function the error still interrupts it: `Block`
cancels a fiber that blocks while an error is pending (see "A fiber that blocks after
`SignalError`"), so `sleep(3600)` returns at once, and the program ends without the
hour. A coroutine that was stopped in `OnCoroutineStart` meets the error at its first
instruction boundary, before any instruction runs.

`VM.DebugCurrent()` returns the function the running coroutine is executing and
the ip of its next instruction: in `OnTrap` and `OnBreak` the instruction about to
execute, in `OnCoroutineStart` the first one of the coroutine's function, in
`OnError` the instruction that failed. `fn` is nil in `OnCoroutineExit` and
`OnExit`, where there is no frame, and in `OnNativeCall` and `OnError` for an
error that a native function returned, where the top frame is the native
function's (ip is then not meaningful). It reads the running coroutine's state
without locking, so it is for the hooks, on the goroutine they run on.

#### `OnError`

`wrapRuntimeError` calls the hook when it sees an error whose `Stack` is nil, which
is the first time: it makes `*err` the `*RuntimeError`, captures the stack
(`GetStackInfo`, innermost frame first) and calls `OnError(m, rerr)`, so the hook
finds `err.Stack` set. Every later wrap of the same `*RuntimeError` finds the stack
and does nothing, which is what makes the call once per error. Where an error is
first seen:

| Site | What raised it | Top frame in the hook |
| --- | --- | --- |
| `resume`, after `resumeWithoutRecovery` returned an error | An instruction that failed (divide by zero, a call of nil, a stack overflow in `OpInitCallFrame`, ...); an `OpThrow` of a string, which makes a new error of the root type, or of a value that is neither an error nor a string, which is a fault; an error injected by `SignalError`. Also every error that comes up from a callee, which is a re-wrap and does nothing | The failing Bag3l frame. `DebugCurrent` is its function and the ip of the instruction that failed |
| `callExtFn`, native function returned an error | A native function: an error with a type if it returned one (`NewError`, `WrapError`, a helper of `lib/core`), a fault otherwise | The native frame, still pushed. `DebugCurrent` has no function |
| `callExtFn`, native function returned too few values | The VM; a fault | The native frame |
| `iterNext`, native iterator returned an error | The `next` function of a native iterator: an error with a type or a fault, as for a native function | The native frame |
| `iterNext`, native iterator returned too few values | The VM; a fault. The wrap comes before `iter.Close`, which can run defers (closing the iterator of `map` closes the generator it maps) | The native frame |
| `iterNext`, the close of a native iterator whose `next` failed returned an error that goes on instead | The close function of the iterator, when it fails with a plain error (a fault) while the error of `next` has a type (`CleanupError`). It is wrapped after the close, which is where it is raised. An error of the close that Bag3l code raised was wrapped already, in the frame where it was raised | The frame that called `iterNext`: the native frame of `next` is popped |

The same error goes on through the places that wrap it again without the hook: the
`resume` of every frame it leaves; `callExtFn` and `iterNext` for the native
functions that return it, also when they called back into the VM (`VM.Call`,
`IterNext`), as `map` does; a catch block that rethrows it (`catch e { throw e }`:
`OpThrow` throws a `*RuntimeError` as it is, with its stack); the implicit catch of a
`for` loop, which a fault enters as well; and the composite that `resume` makes when a
defer fails while an error unwinds, which `errors.As` collapses back to the original at
the next frame.
So the hook's `err` is the pointer a catch block receives and `Run` returns.
`throw e.message` throws the error's message anew, which is a new error, and so is an
error raised in a catch block or in a defer: each calls the hook.

An error injected with `SignalError` has no stack until the interpreter raises it,
so the hook is called for it too: once, in the first coroutine that raises it,
with that coroutine's stack. The other coroutines get the same `*RuntimeError`,
which has its stack by then. `err.Injected()` is true for the fault that `SignalError`
makes of a plain error (an interrupt, the debugger's termination), which is how a
debugger tells it from a fault of the program; a `*RuntimeError` that `SignalError`
is given is delivered as it is, and is not marked. A coroutine that is blocked in a
native function when `SignalError` is called is cancelled, and the function
usually returns an error of its own (`sleep` returns `context.Canceled`). That
one is raised first, by the native function, with `Injected()` false, and the
injected error replaces it when the interpreter delivers it a moment later, so
the hook is called twice for that coroutine. An injected error is also raised, in
the frame that is returning, when it arrives just before a function's return.

A hook may read the VM and `err` (which is shared with the program and must not be
changed) and may stop the world by not returning. It must not run Bag3l code on
the coroutine (`Call`, `IterNext`, `IterClose`, `StartCoroutine`), which would
run on top of the failing frame in the middle of an unwind. When it returns the
error goes on as it would have without a debugger.

#### `OnNativeCall` and `SetNativeCallHook`

`SetNativeCallHook(on)` sets `VM.nativeCallHook`, which `callExtFn` tests before it
reads the arguments of a native call. When it is set, `callExtFn` calls
`callNativeCallHook` (out of line, `go:noinline`), which calls `OnNativeCall(m, fn)`
if a debugger is attached; `fn` is the callee, a `Value`: a `*NativeFn` for a
builtin (`Name()` is the name of its Go function, as in a stack trace) or another
value that can be called, such as a writer or a value of a program's type. The
native frame is on the call stack, on top, and the arguments are on the operand
stack, which the function sees as the hook leaves them: the hook runs before `args`
is taken.

The cost of the debugger to a native call that is not being debugged is one load of
`m.nativeCallHook` and one branch, which is never taken: the flag is false unless a
debugger asked for the hook, and `callExtFn` tests nothing else, with the call
sequence in a function of its own so that `callExtFn` does not grow one. The
`m.dbg != nil` test is inside that function, because the flag can be set before
`SetDebugger`. The flag is plain state, not an atomic: set it before `Run` or while
the world is stopped. A change from inside a hook takes effect for the next native
call.

The calls it covers are the ones that go through `callExtFn`, which `call` reaches
for every value that can be called and is not a Bag3l function: a call instruction
(`OpCall`, which a pipeline also compiles to), `VM.Call` from native code, and a
`defer` (its thunk makes the call). Two paths call native functions without it:

- `iterNext`, for a `*NativeIterator`, calls `iter.extFn.Call` directly. It is how
  `next`, a `for` loop and `VM.IterNext` advance a native iterator (`range`, `map`
  and the like), so a breakpoint on the `next` function of a native iterator
  cannot stop there. The calls of `next` and `iterate` themselves are hooked,
  and so are those that a `for` makes, whose callees are `$next` and `$iterate`: a
  breakpoint on `next` does not stop at a loop.
- The close function of a native iterator (`CloseFn`) and the `Close` of a `Closer`
  at `shutdown`.

Neither is hooked. They would need the same test in `iterNext` and in
`NativeIterator.Close`.

#### `DebugWillCatch`

`DebugWillCatch(err)` is the engine's answer to "will a catch block of the program
catch this error?", asked from `OnError` for the `uncaught` filter. It is false for
`nil` and for a fault (`Recoverable()` is false): a fault enters the implicit `try` of
the `for` loops it leaves, which throws it again without calling `OnError`, and no
other catch block gets it. Otherwise it follows what `resume`
does with an error that has a type, from the top frame of the running coroutine's
`callStack` down: a Bag3l frame in which `findCatch` finds a clause that catches the
error, a catch-all or a typed clause of the type of the error or of one of its
ancestors, catches it, and the answer is true; the frame that raised the error counts;
native frames do not catch it, they are skipped; and the answer is false when the
bottom of the stack is reached, where the coroutine ends. `resume` and
`DebugWillCatch` use the same function on the same entries, so they cannot disagree
about a stack of Bag3l code. Details:

- The `tryCatches` list is the set of clauses of the try blocks that are active. Its
  entries go away when `OpEndTry` leaves the block and when the unwinder enters a catch
  block, so an error raised in a catch block is not caught by its own `try`, only by the
  ones around it, and a `try` none of whose clauses matches the error does not count.
- The frames below a running generator body are on the call stack with their try
  blocks: `resumeILIterator` pushes the body's frame on top of the host's, and the
  body's own entries are restored into that frame. A suspended generator's entries
  are saved on the `ILIterator` and not on a frame, so they do not count.
- Only the running coroutine's frames count: a `try` in the coroutine that started
  this one is not on its stack.
- The `try` that the `for` rewrite puts around a loop does not count: its handler is in the
  function's debug table as implicit (`fnDebug.implicitCatches`), and it catches an
  error to throw it again. Counting it would make every error raised in a loop
  "caught". When `findCatch` finds that entry, the search goes on with the entries below
  its `base`, in the same frame, which is where the error goes when the handler throws
  it again, and any other entry it finds answers true.
- A frame that is running its defers does not count for an error raised in them
  (`frame.deferring`, see "Defer"). After a normal return the error goes on to the
  frames below. On an error path it is folded into the error that is unwinding the
  frame, so the answer is false.
- A `try` that catches an error and rethrows it counts as catching it: the error is
  caught, and the rethrow does not call `OnError` again.

The answer is exact for programs whose stack has no native function between the
raise and the `try`, which the tests in `tests/debugger_will_catch_test.go` check
against what happens (every catch block of their programs records what it
received). It is a best effort across native functions, which are assumed to pass
the error on: one that swallows it or replaces it makes the answer wrong.
`$close_iter` is one that does: the implicit catch of a `for` loop calls it with the
error that is leaving the loop, so it drops an error with a type from a defer of the
generator being closed, and returns a fault from it, which goes on instead of the error
that is leaving (`CleanupError`).

### Breakpoints: `OpBreak`

A debugger sets a breakpoint by patching. `(*Fn).PatchBreak(ip)` overwrites the
instruction at `ip` with `OpBreak` and returns the original, which the debugger
keeps in its own table; `(*Fn).RestoreInstr(ip, orig)` puts it back. The patch is
made in place, in the backing array that `fn.instrs` and the running frames'
cached `co.instrs` share, so a frame that is executing the function sees it at
once.

The interpreter handles `OpBreak` with a `goto` to a label placed before the
opcode `switch`:

```go
instr := m.co.instrs[m.co.ip]

dispatch:
	switch instr.opc {
	...
	case OpBreak:
		instr = m.dbg.OnBreak(m)
		goto dispatch
```

`OnBreak` returns the original instruction and the loop dispatches it without
fetching it again, so resuming from a breakpoint needs no unpatching and no
single-step. Nothing else is added to the loop: a program with no patches never
looks for a breakpoint. `co.ip` is not
touched, so `DebugCurrent()` in `OnBreak` is the patched instruction, and an
error raised by the original instruction has the stack trace it has without the
patch.

The rules, which the debugger has to keep:

- Patch only while the world is stopped: from a hook, or before `Run`.
- A VM that runs a patched function must have a debugger attached for as long as
  the patch is in place. The `OpBreak` case does not check `m.dbg`.
- `OnBreak` must never return `OpBreak`: the loop would call it again for the
  same instruction, forever. `PatchBreak` panics for an ip that already holds
  `OpBreak`, so the table of originals cannot hold one, and for an ip that is
  out of range.
- `PatchBreak` overwrites the whole instruction, operands included. `Instrs()`
  shows `OpBreak` at a patched ip; the original is only in the debugger's table,
  so a disassembly has to put the originals back: `Disassemble` asks for them
  through `DisasmOptions.Original` (see "Disassembler and instruction addresses").
  `InstrAt(ip)` is `Instrs()` for one instruction, without the copy: the engine
  looks at the instruction a coroutine is about to execute at every instruction
  while it steps (to see an `OpRet`), and takes the original from its table when it
  finds an `OpBreak`.
- `computeMaxStack` panics on `OpBreak`: a patch comes after the stack bound is
  computed. The `bag3ldebug` stack check runs after the instruction `OnBreak`
  returned, like for any other.
- The trap is taken before the instruction is fetched. With `intrDebug` set, a
  stop in `OnTrap` at an ip that holds `OpBreak` is followed on resume by
  `OnBreak` for the same ip. The VM does nothing about it; the debugger keeps a
  skip-once mark per coroutine and ip to avoid reporting two stops for one
  instruction.

### Inspection API

`inspect.go` is how the debugger engine looks at and changes the program it has
stopped: the coroutines and their frames, the slots of the operand stack, the
variables, the captures, the globals and the generators. Every exported function and
type has a doc comment that says when it is valid and what it returns for native
frames, indices out of range and variables that are not initialized yet; this is the
shape of it.

**The world is stopped.** All of it is valid only then, which is when no goroutine
executes Bag3l code: inside a `Debugger` hook, on the hook's own goroutine (the
coroutine that hit the stop); on another goroutine while that coroutine is parked in
its hook; and on any goroutine while the scheduler is held and no fiber is active, with
every coroutine blocked in a native function. In the second and third mode something
has to order the calls after the park, and the resumption after the calls: a channel
operation, a mutex, and for the engine `Hold`'s idle channel and `Release`. Nothing
here locks except `DebugCoroutines`, which takes the scheduler's mutex to list the
fibers. A handle (`DebugCoroutine`, `DebugFrame`) is good until the program runs again.
The API cannot tell that it is not: it checks only that what it was asked for exists.

**Coroutines are explicit.** No function reads `VM.co` but `DebugCurrentCoroutine`,
whose job is to report it: during an evaluation `VM.co` is the scratch coroutine and
when the world is idle it is stale. Everything else takes a `DebugCoroutine`, or a
`DebugFrame` of one. The one place of the API that knows a fiber's `Data` is a program
coroutine is `programCoroutine`, where the scratch coroutines of evaluations are told
apart (`coroutine.scratch`): `DebugCoroutines` does not list one, while the evaluation
runs, and `DebugCurrentCoroutine` reports none (`ok` is false) in a hook that runs on
one, `OnBreak` at a site the expression reached, so that no handle to a coroutine the
program does not have gets out. In a hook that runs on a program coroutine that the
evaluation started it is that coroutine.

| Call | Gives |
| --- | --- |
| `(*VM).DebugCoroutines() []DebugCoroutine` | Every live coroutine, by id. Not the one inside `OnCoroutineExit`, which has no frames, nor a scratch coroutine |
| `(*VM).DebugCurrentCoroutine() (DebugCoroutine, bool)` | The coroutine of the running hook, as running; none when it is a scratch coroutine |
| `DebugCoroutine.ID()`, `Info()`, `NumFrames()`, `Frame(i)`, `Frames()` | Id (the fiber's, which the hooks report), a `DebugCoroutineInfo`, the call depth, a frame |

`DebugCoroutineInfo` has the `ID`, the `State`, the `Entry` function (the outermost
frame's), `BlockedIn` and `NumFrames`. The state is the scheduler's (`Snapshot`):

| State | The fiber is | `BlockedIn` |
| --- | --- | --- |
| `CoroutineRunning` | the active fiber, which is parked in the hook; or the one parked under a `RunExclusive` | nil |
| `CoroutineReady` | in the ready queue: it called `SwitchToNew` (it is inside `co.start`), or its native function has returned | nil |
| `CoroutineBlocked` | inside `Block`, in a native function that has not returned | that function, a `Value`: a `*NativeFn` has a `Name` |

A coroutine can only be ready or blocked inside a native function, so the innermost
frame of those is the native frame. A blocked coroutine becomes ready, while the world
is stopped, when its native function returns, so the state is the one the handle was
made with.

**Frames.** `Frame(i)` counts from the innermost frame, which is 0, as a stack trace
does (`GetFrameCrumb`, `RuntimeError.Stack`); the outermost is `NumFrames()-1`. A
`DebugFrame` is a handle, `(coroutine, index)`, and `Info()` returns a
`DebugFrameInfo` snapshot, which costs as much as the index, since `sp` is known only for
the innermost frame. It has `Fn` for a Bag3l frame (the generator body, for a
generator) or `Native` for a native one, `Iter`, `IP`, `BP`, `SP`, `NArg`, `ArgSlots`,
`NLocals`, `NRet`, `NCaptures`, `TryDepth` and `PendingDefers`.

- **ip.** The innermost frame's is the coroutine's `co.ip`; every other frame's is the
  saved call-site ip, the call instruction (and not the one the call returns to). A
  native frame has none, and says -1.

  | Stop | Frame 0 | Its `IP` |
  | --- | --- | --- |
  | `OnTrap`, `OnBreak` | the running function | the instruction about to execute; at `OnBreak`, the patched site |
  | `OnError`, an instruction failed | the failing function | the instruction that failed |
  | `OnError`, a native function failed; `OnNativeCall` | the native frame | -1; frame 1 is the caller, at its call |
  | `OnCoroutineStart` | the coroutine's function | 0: it has run nothing |
  | a ready or blocked coroutine | the native frame it is inside | -1 |

- **sp.** The innermost frame's is `co.sp`. A frame's region of the operand stack
  is `[bp-argSlots, sp)`, so the one below ends where the frame above begins: for a
  function above, at its first argument slot (the callable that the call pushed is
  the last slot of the caller's region, a temporary; the arguments are the callee's),
  and for a generator body above, at the host's `sp` that it recorded when it
  resumed the generator.
- **bp.** The register, except for the innermost frame of a Bag3l function that has
  not run its first instruction, `OpInitCallFrame`, which sets it: at ip 0, in
  `OnTrap`, `OnBreak`, `OnCoroutineStart` or an `OnError` of the prologue (a stack
  overflow). There the register is stale, and `BP` is `SP`, where the first local will
  be: the arguments, which are all the frame has, are the slots below it, `ArgSlots` is
  `NArg` (the omitted parameters are not padded yet) and `NLocals` is 0.
- A frame that is not a generator body has no `Iter`; a native frame has no locals, no
  variables, no captures and no try blocks.

**Slots.** A frame's region has three kinds of slot, `SlotArg` (`[bp-argSlots, bp)`:
declared parameters, padded ones, and extra arguments beyond them), `SlotLocal`
(`[bp, bp+nLocals)`, numbered like `LocalInfo.Slot`, compiler temporaries included) and
`SlotTemp` (from `bp+nLocals` to `sp`: operands, the callable and arguments of a call
being made). `Slot` and `SetSlot` are the raw view, with an index of a kind, and `Slots()`
lists every slot of the region with its kind, as the IL stack shows them. A native
frame's arguments are its slots, and what a hook leaves in them is what the function
gets.

`Var` and `SetVar` are the variable view, by `VarOrigin` (a parameter index, a local
slot or a capture index, as in the debug table): the value, which for a variable the
debug table says is lifted is read through the box in its slot. The raw view shows the
box.

- A raw write to a slot that holds a box is refused (`ErrSlotIsBox`: it would cut the
  variable off from the closures that share it); a write of the variable goes through
  the box. Raw writes to temporaries are not checked, and a value of the wrong type for
  the instruction that will use it crashes the VM.
- A lifted local holds nil, not a box, until its declaration runs
  (`OpInitLiftedLocal`): `Var` and `SetVar` return `ErrUninitialized`. A lifted
  parameter is not boxed until `OpLiftArg` runs, at the end of the prologue: until
  then it is read and written as the slot.
- Scopes are the caller's: a local is read whether or not the ip is in its scope.
- Indices out of range, an unknown kind, and a local or variable of a native frame are
  errors (`ErrNoSuchSlot`, `ErrNoSuchVariable`, `ErrNativeFrame`), never panics.

**Which operand stack.** The slots of a frame live on an operand stack, which the VM
replaces when it grows, and which is not the coroutine's for every frame: the body of a
generator runs on the generator's stack. `viewOf` resolves a frame by walking down the
call stack from the innermost, keeping the stack and the `sp` of the frame it is at:

| Frame | Its slots are on | Its region ends at |
| --- | --- | --- |
| the innermost | `co.stack` | `co.sp` |
| below an ordinary frame `f` | the stack of `f` | `f.bp - f.argSlots` |
| below the body of a generator `f` | `f.hostStack` | `f.hostSp` |
| a suspended generator | `iter.stack` | `iter.sp` |

This covers a frame under one generator body, under two nested ones (a generator that
consumes another), under a native function that resumed a generator (`map` over a
generator), and a function that a generator body called, which runs on the generator's
stack like the body. The operand stack is swapped only in `resumeILIterator`; native
frames and `VM.Call` push on whatever stack is current, and `StartCoroutine` makes a
coroutine of its own with its own stack. No function returns or keeps a slice or pointer
into a stack: they read and write by index on the stack that is current when they are
called, so a handle taken before a call that grew the stack still writes where the
program reads.

**Captures, boxes and globals.** `Capture(i)` and `SetCapture(i, v)` read and write
through the box of capture `i` (`Captures()` copies the boxes, which are heap cells, so
they stay good); `ValueRef.DebugGet` and `DebugSet` are the box itself. Globals are
stored on the package, not the VM: `NewVM` allocates them for every package of its
program, so `(*CompiledPackage).DebugGlobal(i)` and `DebugSetGlobal(i, v)` take the
package (a frame's is `Fn.Pkg()`), by the index of `GlobalInfo.Index`, and until a VM exists
every index is out of range.

**Generators.** `(*ILIterator).DebugInfo()` gives an `ILIteratorInfo`: the state, `Fn`
(the `iterBody`; the function the user wrote is its `Parent`), `NRet`, `Closed`,
`Resumes` (how many times the body has been resumed, in every state: a generator that
has the same count in two infos was not resumed in between), a copy of the captures, and,
for a suspended generator, the saved ip (where it continues, so the yield is the
instruction before) and the pending defers. The state is told from the fields the
iterator has:

| State | When |
| --- | --- |
| `ILIteratorNotStarted` | not running, not closed, saved ip 0 |
| `ILIteratorSuspended` | not running, not closed, saved ip after a yield |
| `ILIteratorRunning` | `running`: the body is a frame of the coroutine that runs it |
| `ILIteratorFinished` | not running, saved ip -1 or closed |

The spec's "finished" and "closed" are one state: the VM sets the ip to -1 and the closed
flag in a generator that ran to its end, one that failed, and one that was closed
early, so they cannot be told apart. `(*ILIterator).DebugFrame()` is the frame of a
suspended generator, with the methods of a frame (`Index` -1, no arguments, its locals
and operand stack from the iterator's stack, which the saved registers describe) and
`ErrNotSuspended` for the other states. A running generator has no such frame: its body
is a frame of some coroutine, found by looking in the frames of every coroutine for the
one whose `Info().Iter` is the generator, and its locals are on that coroutine's stack;
the iterator's saved state is stale while it runs, so `DebugInfo` leaves it out. A native
iterator has what the `Iterator` interface has: `Type`, `IterNRet` and `IsClosed`.

### Debugger evaluation

`debug_eval.go` runs the expressions of the debugger (`specs/debugger.md` section 11.2).
The engine compiles the text with `compiler.CompileEval`, binds the variables it names
to boxes, builds the closure with `NewClosure` and calls

```go
func (m *VM) DebugEval(ctx context.Context, callable Value, args []Value, nret int) ([]Value, error)
```

which runs `callable(args...)` on a scratch coroutine while the world is stopped and
returns its `nret` results (as `VM.Call` does: a nil slice for 0, an error if the function
returns fewer) or the error it ended with. `DebugEvaluating()` is true from the moment
the call begins until it returns; the hooks read it (see "Debugger hooks"). The doc
comment of `DebugEval` is the contract; this is the shape of it.

**Who calls it, and what it needs.** The world is stopped and the caller holds it:
`DebugEval` takes no hold of the scheduler and releases none, and without one it panics
(`RunExclusive`'s precondition). The caller is the parked coroutine's own goroutine, from
inside its hook, or any other goroutine that is ordered after the park (a channel, a
mutex), or, with every coroutine blocked, after the receive from the `idle` channel of
`Hold`. The engine must not drop the last hold before `DebugEval` returns: `Release`
panics when it would, so a `continue` during an evaluation fails loudly instead of
running a fiber next to the exclusive one. To resume, it cancels the evaluation's context
and waits for the call first. One evaluation runs at a time: a second call, from another
goroutine or from a native function the evaluation called, returns `ErrEvalInProgress`.
`ErrNotRunning` is what it returns when `Run` has not started, has returned or is about
to (`RunExclusive` returns false). Both are errors of the call and run nothing. A `ctx` that
is already done does not run anything either.

**The scratch coroutine** is new for every call, with its own operand stack
(`initialStackSize`) and call stack, and its own fiber, which `RunExclusive` runs as the
active fiber while the parked one stays visible to `ForEachFiber`. It needs a fiber of its
own because `Scheduler.Block` and `SwitchToNew` find the calling fiber through `s.active`,
because there is no fiber to borrow when the world is idle, because `Fiber.Data` of the
parked fiber has to keep pointing at the parked coroutine (`takeInjectedError` reaches
every coroutine through it), and because it gets a goroutine of its own, so the deep
recursion of an evaluation does not land on the parked fiber's. The fiber's function is
the only code that touches `m.co`:

```go
saved := m.co
m.co = co
defer func() { m.co = saved }()
```

It runs before the fiber's termination hands the active slot back, which is the rule
`Block` follows too. The fiber takes an id from the scheduler like any fiber, so the ids
of the coroutines that start afterwards skip it. Everything the evaluation runs acts on
the scratch coroutine through `m.co`: `Context`, `Block`, `StartCoroutine`, `Call`, the
stack traces of its errors. The inspection API takes coroutines explicitly, so the
parked one is inspected as usual while the evaluation runs, and does not list the
scratch one.

**What it does to the program.** The program's coroutines stay held. If the expression
blocks (`sleep`, I/O) the call waits, and the coroutines whose own operations finish
meanwhile queue as ready. A coroutine the expression starts (`co.start`) runs until it
first blocks or finishes, because `SwitchToNew` is a hand-off, and is held afterwards like
any other. It belongs to the program: `OnCoroutineStart` and `OnCoroutineExit` are called
for it, and it goes on after `Release`. It must not inherit the evaluation's context.
`StartCoroutine` takes the base context of a new coroutine from its starter, and the
evaluation's blocking context is cancelled when the evaluation ends or is aborted, which
would fail the child's next `sleep`. A scratch coroutine therefore has `childCtx`, the
values of `ctx` without its cancellation (`context.WithoutCancel`), and
`coroutine.StartContext()` returns it. If a child never blocks and never finishes, the
evaluation does not return: nothing preempts it, and the abort addresses the scratch
coroutine alone.

**Errors.** A failure of the callable is a `*RuntimeError` with the scratch coroutine's
stack (`errors.As`): a runtime fault, a stack overflow (the trace is the evaluation's
10001 frames, not the parked coroutine's), a `throw`. A callable that cannot be called
(nil, an int) gets the same type. Nothing goes to the error logger (the fiber's function
is not `newCoroutine`'s, which logs and sets `firstErr`), the program's exit status is
not touched, and the program's coroutines are as they were: the same frames, slots,
registers and states, and no error pending for any of them. The only changes are the
expression's own side effects, and what time did to the operations that were in flight.

An error that is raised for the first time during an evaluation is raised as a copy
(`wrapRuntimeError`). The error may be a value that the program holds and has not
thrown (`var e = T("detail")`); the copy keeps the evaluation's stack off it, so that
when the program throws it, it gets the program's stack and `OnError` is called. Inside
the evaluation, the error that a `catch` binds is therefore not the value that was
thrown (`==` is false), though its type, message and data are the same.
A Go panic in the expression, in a native function it reached, is recovered where the
fiber begins and returned as a plain error, not a `*RuntimeError`; the fiber ends
through its usual handler, so the scheduler is consistent. (A panic inside the function
a native passes to `VM.Block` leaves that fiber in the blocked list: it is not
contained.) A callable that is native, which never runs the interpreter loop, gets an
error addressed to it from `DebugEval` itself, after the call.

**Cancellation.** `ctx` is the engine's pause request or timeout (`watch` and `hover`: 1 s,
`repl`: none). `context.AfterFunc(ctx, ...)` runs `abortEval` on a goroutine of its own
when it ends, which does, in this order:

1. *publish* the error: `debugEval.Publish` stores a `*RuntimeError` for the scratch
   coroutine, a fault so that a `try` in the expression cannot swallow it, with no
   stack so that nothing reads `m.co` from the wrong goroutine (`resume` captures it where
   the interpreter raises it), and `abortEval` ORs `intrError` into the interrupt word;
2. *cancel* the blocking context of the scratch coroutine.

A cancelled native such as `sleep` returns an error of its own (`context.Canceled`), and
the evaluation must fail with the abort and not with that. With the abort published
first, it is already pending when the native returns, and the deferred check at the end
of the interpreter loop replaces the native's error with it. In the other order there is
a window where it is not. The scratch coroutine's blocking context is deliberately not a
child of `ctx`: the `context` package cancels a child before `abortEval` publishes
anything. It is `WithCancel(WithoutCancel(ctx))`, which has no parent registration and
no goroutine.

The abort is not `SignalError`, which injects into every coroutine, cancels every blocked
fiber's operation and would fail the debuggee. It has a slot of its own, on the
`debugEval` that `VM.eval` points at, which `takeInjectedError` hands to the scratch
coroutine alone, as a plain field write on the interpreter's goroutine. The program's
coroutines keep their pending errors, their contexts and their blocked operations. A
coroutine that is about to block needs no extra care, unlike for `SignalError`: the
blocking context is cancelled once and for all and every blocking operation of the scratch
coroutine derives from it, so one that starts after the cancel starts cancelled.

An abort leaves nothing behind. The slot is per evaluation, so an error published for
one cannot be delivered to the next, nor to the program. `Finish` marks the evaluation as
over (an abort that arrives after that does nothing) and drops what nobody took; the
interrupt bit it may have set is taken by the next boundary, which finds nothing. An
abort that races with completion gives either the results or the abort error, never both,
and never a half of each: the abort error satisfies `errors.Is` for `ErrEvalAborted` and
for what `ctx` says (`context.Canceled`, `context.DeadlineExceeded`, the cause), and a
`ctx` that is already done fails the call before it runs.

`SignalError` during an evaluation, the engine's terminate, fails the evaluation with the
error injected, which reaches every coroutine, the scratch one included, and the program's
coroutines get it too. If both an abort and an injected error are pending the scratch
coroutine surfaces the abort. The error's stack, set by whichever coroutine raises it
first, is then the scratch coroutine's.

**Not covered.** An evaluation that advances a generator whose slots the engine bound
boxes into leaves those boxes pointing into the old stack (`resumeILIterator` replaces
`iter.stack`): the engine binds a generator's variables through the iterator or forbids
advancing it. `DebugEval` does not know. The tests are in
`tests/debugger_eval_test.go` and `tests/debugger_eval_synctest_test.go`, with the
`*ForTest` accessors of `debug_eval_fortest.go` to stop the world and to see the error
pending for a coroutine.

### Shutdown

`VM.shutdown` runs once after the scheduler has drained in `Run`. It sets
`shuttingDown = true` (visible via `VM.ShuttingDown()`) and calls `Close()` on
every `Closer` that registered itself via `RegisterCloser`. `RegisterCloser`,
`UnregisterCloser`, and `shutdown`'s iteration over the closer set are all
guarded by `VM.mu`; `shutdown` snapshots the set under the lock and calls
`Close()` outside it, so a `Close` that re-enters `UnregisterCloser` does not
deadlock.

## Stack traces

`GetStackInfo()` snapshots the current `callStack` into `[]FrameInfo`
records. For Bag3l frames, the source file/line is reconstructed by
`getLocation(fn, ip)`, which binary-searches `fn.locations` for the largest
entry with `ip <= currentIp` (none if `ip` is before the first entry or the
function has no entries). The frame of a callee that is not Bag3l code is
`<builtin>` with a name: that of a `NativeFn`, the text of a type for the call
of that type (`Int`, `buf.Buffer`), and otherwise the type of the callee, such as
a writer or a type of a program. `wrapRuntimeError` captures a stack trace the first
time a runtime error is wrapped and reuses it on every re-wrap so the trace
reflects the throw site, not propagation sites; that first time is also when it
calls the debugger's `OnError` hook (see "Debugger hooks"). An error injected by
`SignalError` has no stack until then: the interpreter captures it when it
raises the error, so the trace shows where the interrupted coroutine was when
the error was delivered (see "Interrupts and shutdown").

`RuntimeError.Error()` prints at most 20 frames; for deeper stacks (runaway
recursion) it keeps the innermost and outermost 10 and reports how many were
omitted.

## Position table

Each `Fn` carries a position table, `fn.locations`, that maps instruction
addresses back to source. An entry is

```go
type Location struct {
    ip       int   // first instruction the entry covers
    filename int   // literal index
    lineNum  int
    col      int   // 1-based byte offset; recorded for statement starts only
    fn       int   // literal index of the function's name
    stmt     bool  // ip is the first instruction of a statement
}
```

and covers the instructions from `ip` up to the next entry. The first entry of
a non-empty function is at ip 0, the `OpInitCallFrame` prologue, which is never
a statement start. Nothing reads the table on the interpreter's hot path; it
serves stack traces and, through `(*Fn).Locations()` (a copy as
`[]LocationInfo`, with the file name resolved), the debugger.

`Emitter.Emit` appends an entry when the file or line differs from the last
entry's, and around every statement start: a statement start always gets an
entry (`break; break` has two, on one line), and so does the instruction after
it. So an entry with `stmt` set covers exactly one instruction, and the entry
that covers an ip says whether that ip is a statement start. Instructions the
compiler synthesizes have a zero position and are recorded with an empty file
and line 0, which `FrameInfo.String` renders as `<builtin>`.

Statement starts come from `Emitter.MarkStmt(pos)`, which the AST statement
nodes call at the start of their `Emit` pass:

- The next instruction emitted **into the same `Fn`** is flagged, and its entry
  takes file, line and column from `pos`, not from the instruction. A
  statement can contain a function literal (a nested `func`, a lambda, a
  `defer`) that is emitted into its own `Fn` before the statement's first
  instruction. The pending mark belongs to the enclosing `Fn`, so the
  literal's own prologue is not flagged.
- A zero `pos` (a statement the compiler synthesized) cancels the pending mark
  and records nothing. So does the end of every `StmtBlock`: a mark still
  pending there belongs to a statement that emitted nothing, such as `var x`
  without an initializer, which therefore has no statement start.
- Every statement node calls it at the start of its Emit pass. A package-level
  `func` is not a statement; `if` is marked through its
  `IfSection` (so `else if` starts at its `else`), `var` through `VarDeclInit`,
  and `a += b` and `a++` through the `AssignStmt` they are rewritten to. When the
  target is an element (`a[i] += b`, `o.k++`), the rewrite is a block of two
  statements, the `var` of its temporaries and the assignment, and the statement
  starts at the first. The assignment has no position, so it is not a statement
  start of its own.
- A `match` is a statement start at its subject, and each of its clauses at the
  first instruction of the clause, so that a step goes from clause to clause until
  one matches. A clause `_` with no guard emits nothing before its block, whose
  first statement replaces the pending mark.
- Loop headers: a `while` is a statement start at the first instruction of
  its predicate, where the loop jumps back to, so it is reached on every
  iteration. A `for` has one on entry (the `$iterate` call) and one at the
  `$next` call of its continue block, where `continue` lands, so a loop over N
  elements reaches its header N+1 times. The `for` rewrite (`for_stmt.go`)
  gives the position of the `for` to the continue block's `$next` statement
  and to the calls it synthesizes (`$iterate`, `$next`, `$close_iter`), so they
  show the `for` line in a stack trace. The rethrow in its catch block has no
  position, so that an exception unwinding a loop does not stop at the `for`.

## Function debug table

Each `Fn` also records what a debugger needs to name its variables. The
compiler writes it through `Emitter` methods as it emits the function (none of
them emits an instruction), and `(*Fn).DebugInfo()` returns a copy as a
`FnDebugInfo` (types in `debug_info.go`, whose doc comments define each field):

- `Kind` — `func`, `closure`, `iterBody`, `deferThunk` or `pkgMain`, set by the
  AST node that creates the function (`ast.Func.Kind`). A function containing
  `yield` is compiled as an outer function, which keeps the parameters and
  returns the iterator, and an `iterBody`, which holds the statements and
  reaches the parameters it uses as captures. `defer` wraps its call in a
  `deferThunk`. Their names stay `$anon` and `$defer`.
- `DeclPos`, `EndPos`, `Parent` — where the function is declared and where its
  closing token is (the parser records that on `ast.Func`; synthesized
  functions have none), and the function it is declared in.
- `Params`, `Locals`, `Captures` — each with its name, index or slot, and
  whether it is lifted. A capture also has an `Origin`, relative to `Parent`,
  which can itself be a capture; `CaptureInfo` says how to follow the chain to
  the variable the user sees. A local is in scope for the half-open ip range
  `[ScopeStart, ScopeEnd)`: from the instruction after the last store of its
  declaration to the end of the enclosing block, or, for the function body, to
  the end of the function, so the `OpRet` the compiler adds is covered.
  `PrologueEnd` is the ip after `OpInitCallFrame` and the `OpLiftArg`s, from
  where parameters can be read.
- It depends on the compiler never reusing a local slot within a function: a
  slot is one variable. The compiler's temporaries (`$arr`, `$obj`, the
  `$iter`, `$ok` and `$e` of a `for`, the `$match` of a `match`, and the `$target`
  and `$index` of a compound assignment) have names starting with `$`, which no
  identifier can, so they are left out of `Locals` and only counted in
  `NumLocals`.
- The catch handlers of the compiler's own try blocks, the one around a `for`
  loop's body, are recorded too (`Emitter.DeclareImplicitCatch`). They are not part
  of `FnDebugInfo`: `VM.DebugWillCatch` reads them to leave those blocks out when it
  looks for a `try` that will catch an error, and `resume` reads them to find the
  entries that a fault is offered (`findImplicitCatch`), which is the one thing the
  interpreter reads of the table (see "Try / catch / throw" and "Debugger hooks").

## Package debug table

Each `CompiledPackage` also records what a debugger needs to resolve names and
show source. `(*CompiledPackage).DebugInfo()` returns a copy as a `PkgDebugInfo`
(types in `pkg_debug_info.go`, whose doc comments define each field):

- `Globals` — the named globals, sorted by index, with where each is declared.
  `!param` / `!flag` parameters are globals; the blank identifier `_` is not (it
  has no slot). In a script without `func main` the compiler wraps the whole
  script in a synthesized `main`, so the script's variables are locals of `main`
  and its functions are closures of `main`: such a package has no globals other
  than the parameters it declares.
- `Functions` — package-level function name to literal index. It is
  `CompiledPackage.Symbols`, copied, and includes `$init`, `$main` and the
  synthesized `main` of a script; functions nested in other functions are not in
  it. For a builtin package it is the list of its exports. A builtin package has
  nothing else: no globals, imports or sources.
- `PkgImports`, `FileImports` — imports are scoped, and both map a name to an
  index into `Deps`. An `import` statement is in scope in its own file only (two
  files of a package can bind one alias to different packages), so `FileImports`
  is keyed by file, by the name the position table records, and has an entry for
  every file. The main package's automatic imports, one per builtin package
  (`$global` included), are in scope in every file and are in `PkgImports`. Past
  a function's own variables, the compiler looks a name up in the file's
  imports, then in the package scope (globals, functions and `PkgImports`), then
  in `$global`. The file an instruction belongs to comes from the position
  table, not from the function's `DeclPos`: `$init` runs the initializers of
  every file of the package.
- `Sources` — the files compiled into the package, in compilation order. `Path`
  is exactly the name the compiler was given, which is also the file name in
  positions: the program path verbatim, `<inline>` for `-c`, the package
  directory joined with the file name for an imported package. `SHA256` is the
  hash of the file's bytes and is always there. `Text` is there, and `HasText`
  set, only when `Compiler.SetRetainSources(true)` was called, which both
  `packageCompiler` construction sites in `compiler.go` pass on.

The compiler records the table once the passes are over, in
`packageCompiler.describePackage`: it reads the globals and automatic imports
from the package scope and the imports of each file from the scope of its unit,
and hands them to the `Emitter` (`DeclareGlobal`, `DeclarePackageImport`,
`DeclareFileImport`, `AddSource`). No AST node takes part, and nothing is emitted:
the instructions and literals of a package are the same with and without the
table.

## Disassembler and instruction addresses

`Disassemble(fn, from, count, opts)` (`disasm.go`) decodes the bytecode of a function
into `DisasmLine`s for the debugger: the Disassembly pane and DAP's `disassemble`
request (`specs/debugger.md`, "Instruction addresses" and section 16.1). It reads what
`Fn` and `CompiledPackage` export: the bytecode, the position table and the debug
tables.

- **The window.** It returns exactly `count` lines, for the ips `from` to
  `from+count-1`, at most `MaxDisasmCount` of them: a larger window is cut. An ip below
  0 or past the last instruction has a line with `Valid` false, which the protocol
  layer turns into DAP's "invalid" filler. A `count` of 0 or less is an empty slice.
  Nothing panics: not any `from` or `count`, a nil function, a function without a debug
  table, or an operand that indexes nothing, which is printed as the number with the
  comment `?`.
- **The line.** `Mnemonic` is the name of the opcode's constant without `Op`
  (`OpLoadLocal` is `LoadLocal`, which `OpCode.String` gives). `Operands` is the
  operands decoded as the interpreter reads them, which the table in "Instruction
  format" lists, and `Comment` their symbolic reading. `HasLoc`, `File`, `Line`, `Col`
  and `Stmt` are those of the entry of the position table that starts at the ip, if
  there is one, which most ips do not have. `DisasmLine.String` is the layout of the
  mockup, `0014  LoadLocal     0        ; n`, with the ip in lowercase hex.
- **Operands.** A jump (`Jump`, `JumpIfTrue`, `JumpIfFalse`, `EndTry`) shows its absolute
  target in the format of the ip column, `-> 0042`, with the comment `?` if that is not an
  ip of the function. `BeginTry` and `BeginTryIs` show the ip of their handler the same
  way and then their second operand, the number of entries that the `try` pushed before
  this one: `-> 0042, 1`. A call shows `narg, nret`, then `expand` when
  `CallExpandFlag` is set. `NewClosure` shows `function literal, captures`, `NewIter`
  `function literal, captures, values per yield`, and `LoadLiteral` `literal, dep` as they
  are encoded. `EvalBinOp` shows the name of the operator (`Add`, `LT`, ...; `Op.String`),
  `LoadIndex` shows `optional` for `OptionalIndexFlag`, and `NewBool` its 0 or 1 with
  `true` or `false` as the comment. `MatchList` and `MatchMap` show the number of elements,
  then `open` when `op2` is not 0: `2, open`. `Ret`, `IterRet`, `IterYield`, `Pop`,
  `Swap`, `NewInt` and `InitCallFrame` show their number. The rest show an index (a local
  slot, an argument, a capture, a global), or nothing.
- **Variables.** A local is named by the variable of its slot in the function's debug
  table. The compiler never reuses a slot, so a slot has at most one variable, and the
  store that declares it is named as well, though its scope starts at the next ip. (Were
  there two for a slot, the one in scope at the ip would win, then the one that comes into
  scope next.) A slot with no variable is a temporary of the compiler, `$local<N>`. An
  argument is named by the parameter with that index; an index past the declared
  parameters is one of the extra arguments of a call, `args[N]`. A capture is named by its
  entry in the captures, and a global by the package's table. Anything else is `?`.
  `LoadLocal` and `LoadArg` of a lifted variable push its box, which is what the closure
  that captures it takes, and are named like the loads that read through it.
- **Literals.** `LoadLiteral` is commented with the value of `Deps[dep].Literals[lit]`,
  looked up through the `Deps` of the function's own package, by object: the `Deps` of a
  package that is not the main one are in another order every time. A string is quoted and
  escaped, and cut at 40 characters with an ellipsis after the closing quote; a number, a
  boolean and nil are as written; a function of Bag3l is its name (`$anon` for a function
  literal, `$defer` for the thunk of a `defer`); a native function is the name its package
  exports it under, which is what a program calls it (`str.fields`, `len` for `$global`),
  or the name of its Go function if the package does not export it; any other value is
  `<Type>`. A function of another package than the running one's is qualified with the
  last element of its package's path (`greet.hello`, `hex.encode`), unless it is in
  `$global`. `NewClosure` and `NewIter` are commented with the name of the function, a
  literal of the function's own package.
- **Patched sites.** An `OpBreak` that a debugger patched in is shown as the original when
  `DisasmOptions.Original`, the debugger's table of breakpoints, knows it: `Instr` is the
  original and `Patched` is set. It is asked only for ips that hold an `OpBreak`. Without
  it, or when it does not know the site, the line is a `Break`.
- **Concurrency.** `Disassemble` reads the current bytecode (`Fn.Instrs`), which
  `PatchBreak` and `RestoreInstr` change in place, and tables that never change after
  compilation. Call it with the world stopped, from a hook, or before `Run`, when
  breakpoints can be patched.

An opcode has a name and a shape for its operands in `opInfos`, and an operator has a name
in `binOpNames`. An opcode without a complete entry is disassembled as `OpCode(n)` with the
comment `unknown opcode`. The tests read the source of the two enums, so an opcode or an
operator that is added anywhere in them, without a name, fails them.

### Instruction addresses

The `memoryReference` and `instructionPointerReference` of the debugger protocol are 64-bit
addresses (`address.go`):

```
bits 63..48  package index
bits 47..24  function literal index within the package (24 bits, like OpNewIter's)
bits 23..0   ip
```

One address unit is one instruction, so the offsets of the protocol add to an address.
`EncodeAddr(pkg, fn, ip)` fails for a field that is negative or does not fit; `DecodeAddr`
takes any 64 bits; `FormatAddr` is `0x` and 16 lowercase hex digits; `ParseAddr` requires
that prefix (DAP reads an address without it as decimal) and at most 16 digits.

`(*Program).AddrOf(fn, ip)` and `(*Program).FnAt(addr)` convert between an address and a
function with an ip. The package index is the **position of the package in
`Program.Packages`**, never `CompiledPackage.Index`, which is 0 for every builtin package.
The function index is the function's index in its package's `Literals`. Only the ip of an
instruction is addressable, `[0, number of instructions)`: the ip past the last is not, so
that an address that either function accepts can be patched (`PatchBreak` panics for any
other). `FnAt` fails too for a package that is not in the program and for a literal that is
out of range or is not a `*Fn`, which every literal of a builtin package is.

## Compilation entry points

The compiler talks to the runtime only through `Emitter`:

- `NewFn`, `PushFn`, `PopFn`, `SetFuncMinArgs` — define functions and push
  them as the current emit target.
- `NewLabel`, `ResolveLabel`, `EmitJump` — backward/forward jumps. A
  forward-referenced label collects every `instr.op1` slot that needs to be
  patched and writes the resolved address into all of them when
  `ResolveLabel` is called. `EmitJump` panics if asked to jump across
  function boundaries.
- `Emit(pos, op, op1, op2)` — append an instruction. Each emit also updates
  the position table (see "Position table" below); if `pos.Filename` changed,
  a new filename literal is added.
- `MarkStmt(pos)` — flag the next instruction emitted into the current `Fn`
  as the first instruction of the statement at `pos`.
- `DescribeFn`, `DeclareParam`, `DeclareCapture`, `EndPrologue`, `BeginBlock`,
  `EndBlock`, `DeclareLocal`, `DeclareImplicitCatch` — record the debug table of
  the current `Fn`
  (see "Function debug table"). They note the instruction count at the time of
  the call, so they must be called in emission order.
- `DeclareGlobal`, `DeclareFileImport`, `DeclarePackageImport`, `AddSource` —
  record the package debug table (see "Package debug table"). Unlike the
  function table they are not tied to a function being emitted.
- `AddLiteral` — append to the package's literal pool, deduplicating strings.
- `SetGlobalCount`, `AddGlobalParam` — declare the package's global slots
  and named parameters.
- `ToCompiledPackage` — finalize and hand back the `*CompiledPackage`.

The resulting `Program` carries one `CompiledPackage` per imported module
plus the main package. `VM.NewVM` allocates per-package `globals` slices
before `Run` begins.

`compiler.Compiler` is configured with `SetFS` (the file system the sources are
read from) and `SetRetainSources` (keep the text of the sources in the package
debug table; off by default).

### Expressions in the scope of a frame

The debugger compiles the text a user types in the scope of a stopped frame with
`compiler.CompileEval(scope, text)` (`internal/compiler/eval.go`; see also
`specs/debugger.md` section 11). It does not use
`Compiler` or the scopes of the program's own compilation, which are gone: it
parses the text as a unit (`parser.ParseEvalUnit`), accepts one expression or one
assignment, and compiles it as the body of a function of a new package, the *eval
package*, with the same passes and AST nodes a program goes through. The names the
function does not declare are resolved by a scope of its own, which reads the
function and package debug tables (see "Function debug table" and "Package debug
table") in the order of the language itself: pseudo-variables, the locals,
parameters and captures of the frame at its ip, the imports of the file the ip is
in, the globals and functions of the frame's package, its package-scope imports,
`$global`.

- A variable of the frame is a **capture** of the function, and `EvalProgram.Captures`
  lists them in capture order. The caller binds each to a `ValueRef`, builds the
  closure with `vm.NewClosure(fn, boxes)` and calls it: it has no frame of its own to
  run in, so the closure cannot be made by `OpNewClosure`. The engine runs the closure
  with `VM.DebugEval`, on a scratch coroutine (see "Debugger evaluation").
- The eval package's `Deps` are `[itself, frame.Deps[1:]..., frame]`: an import of the
  frame's package keeps the index it has in the frame's package, and a function of
  the frame's package is `OpLoadLiteral idx, len(frame.Deps)`. The package's
  `globals` is the frame package's slice (`(*CompiledPackage).AliasGlobals`): globals
  are owned by the package, and `NewVM` allocates them once and never replaces
  them, so one slice is one set of variables. It follows that the program's VM must
  exist before an expression is compiled in it.
- Nothing of the frame's package is written, so compiling is safe while the program
  runs and from any goroutine, and the code of an evaluation is garbage once the
  closure is gone. Errors are `*compiler.EvalError` values with the positions
  within the text; nothing is logged.
- `$ret` and `$error` can be typed because the lexer's grammar lets an identifier
  start with `$`. The lexer wrapper (`internal/parser/lexer.go`) keeps `$name` an
  identifier only in a debugger expression (`ParseEvalUnit`) and only for the
  pseudo-variables of the stop; any other is an error, and in a program every
  `$name` is the lexical error `unexpected character '$'`.

## Bugs and quirks

This section catalogues current rough edges discovered while documenting the
VM. They are observable behaviors, not design decisions; treat them as
candidates for fixing rather than as contracts to rely on.

### Sub-optimal / fragile patterns

- **An error with a type raised by cleanup code while another error unwinds is lost.**
  `resume` folds the error of a failing defer into the error that unwinds the frame
  (`defer threw error: ... while handling error: ...`), unless the error of the defer is
  a fault and the one unwinding is not (`CleanupError`), and the next frame up collapses
  the pair back to the original error: the text of the defer's error survives only when
  the frame is the last of its coroutine. The error of a close that a native drops
  because another error is leaving is lost the same way. A fault of the cleanup is lost
  in the same way when the error that is leaving is a fault too: the program ends with
  the first one. See `specs/errors.md` section 9.

- **`return` in a `for` body, and closing a generator that is suspended in a `for` loop,
  do not close the loop's iterator.** `return` leaves the loop without running its
  cleanup (it does not pop the `try` blocks it leaves either, see "Try / catch /
  throw"), and closing a generator runs its defers but not the cleanup of the loops it
  is suspended in. So an error or a fault that closes a generator does not close the
  iterators that the generator itself was reading. Both are older than typed errors. See
  `specs/errors.md` section 9.

- **An error with a type that a host injects is delivered wherever the coroutine is.**
  `SignalError` with an error that has a type can deliver it between the instructions
  that push the clauses of one `try` (`OpBeginTry`, `OpBeginTryIs`). Only the clauses
  pushed so far are tested, and the last clause is pushed first, so a later clause (a
  catch-all, for one) can catch an error that an earlier clause should have. It also
  replaces the error that a frame is returning when it is delivered, and the one that
  the handler of a `for` loop is about to rethrow, a fault included, without going
  through `CleanupError`, against D12. Only a host that injects errors with a type can
  see either: `cmd/bag3l` and the debugger inject plain errors, which are faults. See
  `specs/errors.md` section 9.

- **An interrupt that arrives as the handler of a `for` loop starts leaves that loop's
  iterator open.** `resume` removes the entry of the loop when it enters the handler,
  and the handler closes the iterator a few instructions later. An error that is
  injected in between goes to the next entry, so that one iterator is not closed. The
  same holds for a second interrupt while a first one unwinds. See `specs/errors.md`
  section 9.

- **A `Process` keeps its first error also against a fault of its stdin reader's
  `Read`.** `Process.setError` keeps the first error, so a fault that the stdin reader
  raises after the `Process` recorded an error with a type is dropped; only the close of
  the stdin reader follows D12. See `specs/errors.md` sections 6.10 and 9.

- **`wrapRuntimeError` allocates a stack trace on every error**, including
  errors that will be caught by a nearby `try`. `GetStackInfo` allocates a
  `[]FrameInfo` proportional to `callStack` depth.

- **`coroutine.framePool` is per-coroutine.** Each spawned coroutine
  allocates its own pool, so coroutine-heavy workloads re-pay frame
  allocation costs per fiber.

- **`RuntimeError.Index` errors on unknown fields** instead of returning
  `(nil, false, nil)`. That means `err?.unknown` (optional access) still
  throws, defeating the point of the optional-index flag for this type.

- **`args()` and `narg()` report nothing inside iterator bodies and `defer`
  statements.** Both are compiled as closures: an iterator function becomes
  an outer function that returns the iterator, and a `defer` wraps its
  statement. The parameters are reached as captures, so the frame that
  `GetCallerArgs`/`GetCallerNArg` inspect has `nArg == 0` and
  `func it(a, b) { print(args()); yield a }` prints `[]`. Likewise, when a
  native function calls `args` as a callback, the frame inspected is the
  native's own.

  `GetCallerArgs` itself is sound: it indexes `co.stack` with the `bp` of the
  frame below the native one, and that frame is always on the current operand
  stack. Native frames are pushed without switching stacks, and
  `resumeILIterator` switches `co.stack` only together with pushing the
  iterator's frame.

### Things that are not obvious from the code

- `OpIterYield`'s `op1` (the number of yielded values) is ignored by the
  interpreter, which derives the count from `sp`. It is read only by
  `computeMaxStack`, so emitting a wrong count would not fail at run time —
  it would silently skew the function's stack bound. The `op1` of `OpRet` and
  `OpIterRet` (the number of values the `return` lists) is not read at all: the
  interpreter takes the values above the locals. The disassembler shows all three
  as the compiler emitted them.

- The exact contract between `runDefers` and the frame error path: defers
  run on `OpRet`, on propagation of any error, a fault or not, and at
  iterator end-of-life via `Close`. They do *not* run when an iterator
  yields (`OpIterYield` migrates the defers list from frame to iterator
  instead), nor on the catch path itself (defers stay on the frame and run
  when it later returns or unwinds). None of this is documented in code
  comments.

- `Closure.Call` panics ("not called"): `call` runs a closure itself, and nothing
  uses the method. What says that a function can be called is the table of
  `Func`.

- A trait function can be one of a program, so a native that applies an operation
  to a value it did not make has to expect that it blocks while another coroutine
  runs, that it fails with an error or a fault, which is returned as it is, that it
  grows the operand stack, which leaves `args` a slice of the old one, and that it
  changes a list or a map that the native is reading. `specs/types.md`, section
  13.7.

- `OpLoadCapture` vs `OpLoadCaptureBox`: the difference (auto-deref vs.
  raw `ValueRef` box) is only clear from the compiler emit sites —
  `OpLoadCaptureBox` is used solely to build a nested closure's capture list.

- `ILIterator.iterNRet` (declared yield arity) vs. the `nret` requested by the
  caller (passed into `iterNext` at the call site) are tracked separately and
  no opcode enforces consistency between them.

- `CompiledPackage.Index` is set by the compiler for source packages only: every
  builtin package has `Index` 0. The position in `Program.Packages` is the
  reliable package index.

- The `Deps` of a package that is not the main one come out in a different order
  on every compilation: `packageCompiler.processImports` builds them by ranging
  over a map. Only the main package has a stable `Deps` (the package itself, then
  every package compiled before it in compilation order, so `Deps[k]` is
  `Packages[k-1]`). Dependency indices (the operand of `OpLoadLiteral`, the
  values of the import tables of the package debug table) are therefore only
  meaningful together with that package's `Deps`: compare packages by
  `Deps[i].Name`, never by index, across compilations.

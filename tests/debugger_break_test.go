package tests

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// This file tests OpBreak: the opcode that a debugger patches over an
// instruction (Fn.PatchBreak) to get control before that instruction runs. The
// tests patch through the fake Debugger of debugger_hooks_test.go, which keeps
// the instructions it replaced and returns them from OnBreak, as the engine's
// breakpoint table will.

// execResult is what a program did: what it wrote and the error Run returned.
type execResult struct {
	out string
	err error
}

// execute runs prog in a VM with d attached and the debug bit set or clear.
func execute(prog *vm.Program, d vm.Debugger, trap bool) execResult {
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(trap)
	err := m.Run(nil)
	return execResult{out: strings.TrimSpace(out.String()), err: err}
}

// mainFns returns the functions of the main package of prog.
func mainFns(prog *vm.Program) []*vm.Fn {
	var fns []*vm.Fn
	for _, lit := range prog.MainPackage().Fns() {
		fns = append(fns, lit.Fn)
	}
	return fns
}

// namedFn returns the one function of the main package called name.
func namedFn(t *testing.T, prog *vm.Program, name string) *vm.Fn {
	t.Helper()
	return fnNamed(t, mainFns(prog), name)
}

// onlyIP returns the ip of the one instruction of fn that satisfies pred. what
// describes the instruction, for the failure message.
func onlyIP(t *testing.T, fn *vm.Fn, what string, pred func(ip int, in vm.Instr) bool) int {
	t.Helper()
	var ips []int
	for ip, in := range fn.Instrs() {
		if pred(ip, in) {
			ips = append(ips, ip)
		}
	}
	require.Len(t, ips, 1, "instructions of %s that are %s", fn.NameForTest(), what)
	return ips[0]
}

// opIP returns the ip of the one instruction of fn that has the opcode op.
func opIP(t *testing.T, fn *vm.Fn, op vm.OpCode) int {
	t.Helper()
	return onlyIP(t, fn, fmt.Sprintf("opcode %d", op), func(ip int, in vm.Instr) bool {
		return in.Op() == op
	})
}

// eventsOfKind returns the events of the given kind.
func eventsOfKind(events []hookEvent, kind hookKind) []hookEvent {
	var of []hookEvent
	for _, e := range events {
		if e.kind == kind {
			of = append(of, e)
		}
	}
	return of
}

// traceOf describes the events of the given kind in order: the coroutine, the
// function and the ip of each. Two runs that executed the same instructions in
// the same order have the same trace of traps.
func traceOf(events []hookEvent, kind hookKind) []string {
	var trace []string
	for _, e := range eventsOfKind(events, kind) {
		trace = append(trace, fmt.Sprintf("%d %s@%d", e.id, e.fn, e.ip))
	}
	return trace
}

// hitsBySite counts the events of the given kind at each site.
func hitsBySite(events []hookEvent, kind hookKind) map[site]int {
	hits := map[site]int{}
	for _, e := range eventsOfKind(events, kind) {
		hits[site{e.at, e.ip}]++
	}
	return hits
}

// patchEverything patches every instruction of every function of every package
// of prog through d, and returns the bytecode as it was, by function.
func patchEverything(d *recordingDebugger, prog *vm.Program) map[*vm.Fn][]vm.Instr {
	pristine := map[*vm.Fn][]vm.Instr{}
	for _, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			instrs := lit.Fn.Instrs()
			pristine[lit.Fn] = instrs
			for ip := range instrs {
				d.patch(lit.Fn, ip)
			}
		}
	}
	return pristine
}

// unpatchEverything removes every patch that d made.
func unpatchEverything(d *recordingDebugger) {
	d.mu.Lock()
	var sites []site
	for s := range d.saved {
		sites = append(sites, s)
	}
	d.mu.Unlock()

	for _, s := range sites {
		d.unpatch(s.fn, s.ip)
	}
}

// requireBytecode checks that every function is as it was.
func requireBytecode(t *testing.T, want map[*vm.Fn][]vm.Instr) {
	t.Helper()
	for fn, instrs := range want {
		require.Equal(t, instrs, fn.Instrs(), "bytecode of %s", fn.NameForTest())
	}
}

// A program with a loop and a function that it calls, whose result is 1+2+3.
const loopProgram = `
	func f(a) {
		return a + 1
	}
	var s = 0
	var i = 0
	while i < 3 {
		s = s + f(i)
		i = i + 1
	}
	print(s)
`

// A generator that yields three values.
const generatorProgram = `
	func gen(n) {
		var i = 0
		while i < n {
			yield i
			i = i + 1
		}
	}
	var s = 0
	for v in gen(3) {
		s = s + v
	}
	print(s)
`

// A function that throws, called twice from inside a try, once without
// throwing, and a throw directly inside a try.
const tryProgram = `
	func g(n) {
		if n > 2 {
			throw "too big"
		}
		return n
	}
	func f(n) {
		try {
			print("got", g(n))
		} catch e {
			print("caught", e.message)
		}
	}
	f(1)
	f(3)
	try {
		throw "direct"
	} catch e {
		print("caught", e.message)
	}
`

// breakSite is an instruction to patch and what is expected to happen when the
// program runs: the hook is called at the instruction hits times.
type breakSite struct {
	name string
	fn   *vm.Fn
	ip   int
	hits int
}

// breakSiteCases are programs and, for each, the sites to patch one at a time.
// sites is called with a compiled program and returns its sites.
var breakSiteCases = []struct {
	name  string
	code  string
	want  string // The output of the program.
	sites func(t *testing.T, prog *vm.Program) []breakSite
}{
	{
		name: "loop",
		code: loopProgram,
		want: "6",
		sites: func(t *testing.T, prog *vm.Program) []breakSite {
			main := namedFn(t, prog, "main")
			f := namedFn(t, prog, "f")
			return []breakSite{
				// The first instruction of a function is OpInitCallFrame. The first
				// one of the program is $main's.
				{"first instruction of f", f, 0, 3},
				{"first instruction of main", main, 0, 1},
				{"first instruction of $main", namedFn(t, prog, "$main"), 0, 1},

				{"backward jump", main, onlyIP(t, main, "a backward jump",
					func(ip int, in vm.Instr) bool {
						return in.Op() == vm.OpJump && int(in.Op1()) < ip
					}), 3},

				// The condition is false the fourth time, and the jump is taken.
				{"conditional jump", main, opIP(t, main, vm.OpJumpIfFalse), 4},

				// A call of a Bag3l function, which is not patched, and one of a
				// native function. The first returns one value and the other none.
				{"call of a function", main, onlyIP(t, main, "a call with a result",
					func(ip int, in vm.Instr) bool {
						return in.Op() == vm.OpCall && in.Op2() == 1
					}), 3},
				{"call of a native function", main, onlyIP(t, main, "a call with no result",
					func(ip int, in vm.Instr) bool {
						return in.Op() == vm.OpCall && in.Op2() == 0
					}), 1},

				{"return from f", f, opIP(t, f, vm.OpRet), 3},
				{"return from main", main, opIP(t, main, vm.OpRet), 1},
			}
		},
	},
	{
		name: "generator",
		code: generatorProgram,
		want: "3",
		sites: func(t *testing.T, prog *vm.Program) []breakSite {
			body := fnOfKind(t, mainFns(prog), vm.FnKindIterBody)
			yield := opIP(t, body, vm.OpIterYield)
			return []breakSite{
				// The body starts when the first value is asked for.
				{"first instruction of the body", body, 0, 1},

				{"yield", body, yield, 3},

				// The body resumes at the instruction after the yield, which is the
				// first one it executes in a frame the VM has just pushed.
				{"after the yield", body, yield + 1, 3},

				{"conditional jump in the body", body, opIP(t, body, vm.OpJumpIfFalse), 4},
				{"end of the body", body, opIP(t, body, vm.OpIterRet), 1},
			}
		},
	},
	{
		name: "try",
		code: tryProgram,
		want: "got 1\ncaught too big\ncaught direct",
		sites: func(t *testing.T, prog *vm.Program) []breakSite {
			main := namedFn(t, prog, "main")
			f := namedFn(t, prog, "f")
			g := namedFn(t, prog, "g")
			begin := opIP(t, f, vm.OpBeginTry)
			mainBegin := opIP(t, main, vm.OpBeginTry)
			return []breakSite{
				{"begin try", f, begin, 2},
				{"end try", f, opIP(t, f, vm.OpEndTry), 1},

				// The catch block starts at the address that OpBeginTry carries,
				// and the VM jumps to it when the throw unwinds g.
				{"first instruction of the catch block", f, int(f.Instrs()[begin].Op1()), 1},

				{"call inside the try", f, onlyIP(t, f, "the call of g",
					func(ip int, in vm.Instr) bool {
						return in.Op() == vm.OpCall && in.Op2() == 1
					}), 2},

				{"throw", g, opIP(t, g, vm.OpThrow), 1},

				// A throw directly in the try is caught by the frame that throws it.
				{"throw in the try of the same frame", main, opIP(t, main, vm.OpThrow), 1},
				{"first instruction of that catch block", main, int(main.Instrs()[mainBegin].Op1()), 1},
			}
		},
	},
}

// A patched instruction calls OnBreak, and then executes as if it was not
// patched: the output is that of the program with no patch. The hook is called
// at the instruction as many times as the instruction executes, with the debug
// bit set or clear, which does not change what the program does.
func TestBreakSites(t *testing.T) {
	for _, tc := range breakSiteCases {
		t.Run(tc.name, func(t *testing.T) {
			// What the program does with no patch, and how many instructions it
			// executes.
			want, err := run(tc.code, nil)
			require.NoError(t, err)
			require.Equal(t, tc.want, want)

			ref := &recordingDebugger{}
			require.NoError(t, execute(compileOrFail(t, tc.code), ref, true).err)
			instrs := ref.traps.Load()
			require.Greater(t, instrs, int64(0))

			sites := tc.sites(t, compileOrFail(t, tc.code))
			for i, s := range sites {
				t.Run(s.name, func(t *testing.T) {
					for _, trap := range []bool{false, true} {
						t.Run(fmt.Sprintf("trap=%v", trap), func(t *testing.T) {
							prog := compileOrFail(t, tc.code)
							s := tc.sites(t, prog)[i]
							before := s.fn.Instrs()

							d := &recordingDebugger{recordTraps: true, recordBreaks: true}
							d.patch(s.fn, s.ip)
							require.Equal(t, vm.OpBreak, s.fn.Instrs()[s.ip].Op())

							res := execute(prog, d, trap)
							require.NoError(t, res.err)
							require.Equal(t, want, res.out, "output of the patched program")
							require.Empty(t, d.problemList())

							// The hook was called at the site, and only there.
							events := d.snapshot()
							breaks := eventsOfKind(events, hookBreak)
							require.Len(t, breaks, s.hits)
							require.Equal(t, int64(s.hits), d.breaks.Load())
							for _, e := range breaks {
								require.Same(t, s.fn, e.at)
								require.Equal(t, s.ip, e.ip)
								require.Equal(t, uint32(1), e.id)
								require.Equal(t, e.id, e.cur)
							}

							// The patch is still there, and nothing else was touched.
							after := s.fn.Instrs()
							require.Equal(t, vm.OpBreak, after[s.ip].Op())
							after[s.ip] = before[s.ip]
							require.Equal(t, before, after)

							if !trap {
								require.Zero(t, d.traps.Load())
								return
							}

							// Patching does not change how many instructions run, and
							// the trap, which comes first, is for the same instruction
							// as the break that follows it.
							require.Equal(t, instrs, d.traps.Load())
							for i, e := range events {
								if e.kind != hookBreak {
									continue
								}
								require.Greater(t, i, 0)
								prev := events[i-1]
								require.Equal(t, hookTrap, prev.kind)
								require.Same(t, e.at, prev.at)
								require.Equal(t, e.ip, prev.ip)
							}
						})
					}
				})
			}
		})
	}
}

// The programs that patch every instruction, with what they do.
var breakEveryInstructionPrograms = []struct {
	name    string
	code    string
	want    string // The output of the program.
	wantErr string // A part of the error that Run returns, if it returns one.
}{
	{
		name: "closures",
		code: `
			func counter() {
				var n = 0
				return func() {
					n = n + 1
					return n
				}
			}
			var c = counter()
			c()
			c()
			print(c())
			var add = func(a, b) {
				return a + b
			}
			print(add(1, 2))
		`,
		want: "3\n3",
	},
	{
		name: "generators",
		code: `
			func gen(n) {
				var i = 0
				while i < n {
					yield i
					i = i + 1
				}
			}
			var s = 0
			for v in gen(5) {
				s = s + v
			}
			print(s)
			func it() {
				defer print("cleanup")
				yield 1
				yield 2
			}
			for v in it() {
				print(v)
			}
		`,
		want: "10\n1\n2\ncleanup",
	},
	{
		name: "defer",
		code: `
			func f() {
				var x = 1
				defer print("bye", x)
				defer func() {
					print("deferred closure", x)
				}()
				x = x + 1
				print(x)
			}
			f()
		`,
		want: "2\ndeferred closure 2\nbye 2",
	},
	{
		name: "try",
		code: tryProgram + `
			try {
				print("no throw")
			} catch e {
				print("not reached")
			}
		`,
		want: "got 1\ncaught too big\ncaught direct\nno throw",
	},
	{
		name: "coroutines",
		code: `
			import "co"
			func ok() {
				print("ok")
			}
			co.start(ok)
			co.start(func() {
				print("lambda")
			})
			print("main done")
		`,
		want: "ok\nlambda\nmain done",
	},
	{
		name: "pipelines",
		code: `
			func add(x, y) {
				return x + y
			}
			(1 + 2) | add(10) | (&x->x-1) | print("yeah")
			range(0, 6) | map(&x -> x * x) | filter(&x -> x > 3) | sum() | print()
		`,
		want: "12 yeah\n54",
	},
	{
		name: "values",
		code: `
			var a = [1, 2, 3]
			var m = {x: 1, y: 2}
			a[0] = 10
			m["z"] = 3
			var b = [a..., 4]
			print(a, b, m.z, b[1:3])
			print(m.w?, a[7]?)
			var s = "hello"
			print(s[1:3], len(s))
			func fib(n) {
				if n <= 1 {
					return 1
				}
				return fib(n-2) + fib(n-1)
			}
			print(fib(10))
			var i = 0
			var total = 0
			while true {
				i = i + 1
				if i > 5 {
					break
				}
				if i == 3 {
					continue
				}
				total = total + i
			}
			print(total, -total, not true)
		`,
		want: "[10 2 3] [10 2 3 4] 3 [2 3]\n<nil> <nil>\nel 5\n89\n12 -12 false",
	},
	{
		name: "uncaught throw",
		code: `
			func g() {
				defer print("g deferred")
				throw "uncaught"
			}
			print("start")
			g()
			print("not reached")
		`,
		want:    "start\ng deferred",
		wantErr: "uncaught",
	},
	{
		name: "division by zero",
		code: `
			func f(a, b) {
				return a / b
			}
			print(f(6, 3))
			print(f(1, 0))
			print("not reached")
		`,
		want:    "2",
		wantErr: "divide by zero",
	},
	{
		name: "coroutine error",
		code: `
			import "co"
			func bad() {
				throw "boom"
			}
			co.start(func() {
				print("first")
			})
			co.start(bad)
			print("main done")
		`,
		want:    "first\nmain done",
		wantErr: "boom",
	},
	// The first list fails the first clause in the middle of its nested list,
	// and the guard of the second clause is false for it.
	{
		name: "match",
		code: `
			var limit = 10
			func describe(v) {
				match v {
					[1, [2, 9], _] {
						print("not reached")
					}
					[1, [2, 3], var x] when x > 5 {
						print("big", x)
					}
					[1, [_, var y], var x] {
						print("nested", y, x)
					}
					limit, -1, "one" {
						print("value", v)
					}
					r` + "`^ab+$`" + ` {
						print("regex", v)
					}
					[var first, ..., 9] {
						print("ignored rest", first)
					}
					[var head, var tail...] {
						print("collected rest", head, tail)
					}
					{kind: "point", var x} {
						print("closed map", x)
					}
					{kind: _, var x, ...} {
						print("open map", x)
					}
					_ {
						print("other")
					}
				}
			}
			describe([1, [2, 3], 4])
			describe([1, [2, 3], 6])
			describe(10)
			describe("one")
			describe("abbb")
			describe([7, 8, 9])
			describe([7, 8, 6])
			describe({kind: "point", x: 1})
			describe({kind: "line", x: 2, y: 3})
			describe(nil)
		`,
		want: "nested 3 4\nbig 6\nvalue 10\nvalue one\nregex abbb\n" +
			"ignored rest 7\ncollected rest 7 [8 6]\nclosed map 1\nopen map 2\nother",
	},
}

// With every instruction of every function patched, a program does what it does
// with none: the same output, the same error with the same stack trace, and the
// same instructions in the same order. The hook is called once for each
// instruction that executes, which the trap bit counts independently.
func TestBreakEveryInstruction(t *testing.T) {
	for _, tc := range breakEveryInstructionPrograms {
		t.Run(tc.name, func(t *testing.T) {
			// With no patch, and the trap bit set: the instructions that execute.
			ref := &recordingDebugger{recordTraps: true}
			want := execute(compileOrFail(t, tc.code), ref, true)
			require.Equal(t, tc.want, want.out)
			if tc.wantErr == "" {
				require.NoError(t, want.err)
			} else {
				require.ErrorContains(t, want.err, tc.wantErr)
			}
			instrs := ref.traps.Load()
			require.Greater(t, instrs, int64(0))
			wantTrace := traceOf(ref.snapshot(), hookTrap)

			// Every instruction patched, trap bit set. The VM calls OnTrap first,
			// so the traps are the same ones, and each is followed by the break
			// for the same instruction.
			t.Run("trap set", func(t *testing.T) {
				prog := compileOrFail(t, tc.code)
				d := &recordingDebugger{recordTraps: true, recordBreaks: true}
				pristine := patchEverything(d, prog)

				got := execute(prog, d, true)
				require.Equal(t, want.out, got.out)
				requireSameError(t, want.err, got.err)
				require.Empty(t, d.problemList())

				require.Equal(t, instrs, d.traps.Load())
				require.Equal(t, instrs, d.breaks.Load(), "one break for each instruction executed")
				events := d.snapshot()
				require.Equal(t, wantTrace, traceOf(events, hookTrap))
				require.Equal(t, wantTrace, traceOf(events, hookBreak))
				require.Equal(t, hitsBySite(events, hookTrap), hitsBySite(events, hookBreak))

				var pairs []hookEvent
				for _, e := range events {
					if e.kind == hookTrap || e.kind == hookBreak {
						pairs = append(pairs, e)
					}
				}
				require.Len(t, pairs, 2*int(instrs))
				for i := 0; i < len(pairs); i += 2 {
					trap, brk := pairs[i], pairs[i+1]
					require.Equal(t, hookTrap, trap.kind)
					require.Equal(t, hookBreak, brk.kind)
					require.Equal(t, trap.id, brk.id)
					require.Same(t, trap.at, brk.at)
					require.Equal(t, trap.ip, brk.ip)
				}

				// Taking the patches back leaves the bytecode as it was.
				unpatchEverything(d)
				requireBytecode(t, pristine)
			})

			// Every instruction patched, trap bit clear.
			t.Run("trap clear", func(t *testing.T) {
				prog := compileOrFail(t, tc.code)
				d := &recordingDebugger{}
				pristine := patchEverything(d, prog)

				got := execute(prog, d, false)
				require.Equal(t, want.out, got.out)
				requireSameError(t, want.err, got.err)
				require.Empty(t, d.problemList())
				require.Equal(t, instrs, d.breaks.Load(), "one break for each instruction executed")
				require.Zero(t, d.traps.Load())

				// A program whose patches were taken back runs as before, and
				// calls no hook.
				unpatchEverything(d)
				requireBytecode(t, pristine)
				d2 := &recordingDebugger{}
				again := execute(prog, d2, true)
				require.Equal(t, want.out, again.out)
				requireSameError(t, want.err, again.err)
				require.Equal(t, instrs, d2.traps.Load())
				require.Zero(t, d2.breaks.Load())
			})
		})
	}
}

// requireSameError checks that two runs ended with the same error, stack trace
// included.
func requireSameError(t *testing.T, want, got error) {
	t.Helper()
	if want == nil {
		require.NoError(t, got)
		return
	}
	require.Error(t, got)
	require.Equal(t, want.Error(), got.Error())

	var wantErr, gotErr *vm.RuntimeError
	require.ErrorAs(t, want, &wantErr)
	require.ErrorAs(t, got, &gotErr)
	require.Equal(t, wantErr.Stack, gotErr.Stack)
	require.Equal(t, wantErr.Recoverable(), gotErr.Recoverable())
}

// An error that the original instruction raises at a patched site is the error
// of the program with no patch, with the same stack trace: the location of an
// error is the ip of the instruction, which the hook does not change.
func TestBreakRuntimeErrorAtPatchedSite(t *testing.T) {
	code := `
		func f(a, b) {
			return a / b
		}
		print(f(6, 3))
		print(f(1, 0))
	`

	want := execute(compileOrFail(t, code), &recordingDebugger{}, false)
	require.Equal(t, "2", want.out)
	require.ErrorIs(t, want.err, vm.ErrDivideByZero)
	var wantErr *vm.RuntimeError
	require.ErrorAs(t, want.err, &wantErr)
	require.False(t, wantErr.Recoverable())
	require.Equal(t, []vm.FrameInfo{
		{Filename: "main.b3", Line: 3, Func: "f"},
		{Filename: "main.b3", Line: 6, Func: "main"},
		{Func: "$main"},
	}, wantErr.Stack)

	for _, tc := range []struct {
		name  string
		sites func(t *testing.T, prog *vm.Program) []site
		hits  int64
	}{
		{"the division", func(t *testing.T, prog *vm.Program) []site {
			f := namedFn(t, prog, "f")
			return []site{{f, onlyIP(t, f, "the division", func(ip int, in vm.Instr) bool {
				return in.Op() == vm.OpEvalBinOp && in.Op1() == uint32(vm.OpDiv)
			})}}
		}, 2},
		{"the return after the division", func(t *testing.T, prog *vm.Program) []site {
			f := namedFn(t, prog, "f")
			return []site{{f, opIP(t, f, vm.OpRet)}}
		}, 1},
		{"the call that fails", func(t *testing.T, prog *vm.Program) []site {
			main := namedFn(t, prog, "main")
			var calls []int
			for ip, in := range main.Instrs() {
				if in.Op() == vm.OpCall && in.Op2() == 1 {
					calls = append(calls, ip)
				}
			}
			require.Len(t, calls, 2)
			return []site{{main, calls[1]}}
		}, 1},
		{"the first instruction of f", func(t *testing.T, prog *vm.Program) []site {
			return []site{{namedFn(t, prog, "f"), 0}}
		}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, code)
			d := &recordingDebugger{}
			for _, s := range tc.sites(t, prog) {
				d.patch(s.fn, s.ip)
			}

			got := execute(prog, d, false)
			require.Equal(t, tc.hits, d.breaks.Load())
			require.Equal(t, want.out, got.out)
			requireSameError(t, want.err, got.err)
			require.ErrorIs(t, got.err, vm.ErrDivideByZero)
			require.Empty(t, d.problemList())
		})
	}
}

// The hook of a coroutine runs on that coroutine's fiber: it is the coroutine the
// VM reports as running, and the goroutine is the one that runs the coroutine's
// start hook.
func TestBreakRunsOnTheCoroutinesFiber(t *testing.T) {
	prog := compileOrFail(t, `
		import "co"
		func work(name) {
			print(name)
		}
		co.start(func() {
			work("a")
		})
		co.start(func() {
			work("b")
		})
		work("main")
	`)
	work := namedFn(t, prog, "work")
	d := &recordingDebugger{recordBreaks: true}
	d.patch(work, 0)

	res := execute(prog, d, false)
	require.NoError(t, res.err)
	require.Equal(t, "a\nb\nmain", res.out)
	require.Empty(t, d.problemList())

	events := d.snapshot()
	gidOf := map[uint32]uint64{}
	for _, e := range eventsOfKind(events, hookStart) {
		gidOf[e.id] = e.gid
	}
	require.Len(t, gidOf, 3)

	// co.start runs the new coroutine at once, so main is the last to call work.
	breaks := eventsOfKind(events, hookBreak)
	var ids []uint32
	for _, e := range breaks {
		ids = append(ids, e.id)
		require.Same(t, work, e.at)
		require.Equal(t, 0, e.ip)
		require.Equal(t, e.id, e.cur)
		require.Equal(t, gidOf[e.id], e.gid, "goroutine of the hook for coroutine %d", e.id)
	}
	require.Equal(t, []uint32{2, 3, 1}, ids)
}

// A patch can be made, and taken back, while the world is stopped in a hook, even
// in the function that is running. The running frame reads the patched bytecode.
func TestBreakPatchedFromHook(t *testing.T) {
	// The program has no jumps: $main runs its 6 instructions in order.
	const code = `print("a")`

	t.Run("patch the next instruction", func(t *testing.T) {
		prog := compileOrFail(t, code)
		main := namedFn(t, prog, "$main")
		n := len(main.Instrs())

		d := &recordingDebugger{recordBreaks: true}
		d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
			// Move the breakpoint forward, like a debugger stepping.
			d.unpatch(fn, ip)
			if ip+1 < n {
				d.patch(fn, ip+1)
			}
		}
		d.patch(main, 0)

		res := execute(prog, d, false)
		require.NoError(t, res.err)
		require.Equal(t, "a", res.out)
		require.Empty(t, d.problemList())

		var ips []int
		for _, e := range eventsOfKind(d.snapshot(), hookBreak) {
			require.Same(t, main, e.at)
			ips = append(ips, e.ip)
		}
		require.Equal(t, []int{0, 1, 2, 3, 4, 5}, ips, "every instruction of $main, once")
		for ip, in := range main.Instrs() {
			require.NotEqual(t, vm.OpBreak, in.Op(), "ip %d", ip)
		}
	})

	t.Run("patch another site", func(t *testing.T) {
		prog := compileOrFail(t, loopProgram)
		main := namedFn(t, prog, "main")
		jump := onlyIP(t, main, "a backward jump", func(ip int, in vm.Instr) bool {
			return in.Op() == vm.OpJump && int(in.Op1()) < ip
		})
		call := onlyIP(t, main, "a call with no result", func(ip int, in vm.Instr) bool {
			return in.Op() == vm.OpCall && in.Op2() == 0
		})

		// The first time the loop's jump is reached, the call after the loop gets a
		// breakpoint.
		d := &recordingDebugger{recordBreaks: true}
		patched := false
		d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
			if ip == jump && !patched {
				patched = true
				d.patch(main, call)
			}
		}
		d.patch(main, jump)

		res := execute(prog, d, false)
		require.NoError(t, res.err)
		require.Equal(t, "6", res.out)
		require.Empty(t, d.problemList())

		hits := hitsBySite(d.snapshot(), hookBreak)
		require.Equal(t, map[site]int{{main, jump}: 3, {main, call}: 1}, hits)
	})
}

// Restoring an instruction removes the hook, whether it is done before the
// program runs or by the hook itself, and the program is as it was.
func TestBreakRestoreRemovesTheHook(t *testing.T) {
	t.Run("before the program runs", func(t *testing.T) {
		prog := compileOrFail(t, loopProgram)
		f := namedFn(t, prog, "f")
		before := f.Instrs()

		d := &recordingDebugger{recordBreaks: true}
		d.patch(f, 0)
		require.NotEqual(t, before, f.Instrs())
		d.unpatch(f, 0)
		require.Equal(t, before, f.Instrs())

		res := execute(prog, d, true)
		require.NoError(t, res.err)
		require.Equal(t, "6", res.out)
		require.Zero(t, d.breaks.Load())
		require.Empty(t, eventsOfKind(d.snapshot(), hookBreak))
		require.NotZero(t, d.traps.Load())
	})

	t.Run("by the hook", func(t *testing.T) {
		prog := compileOrFail(t, loopProgram)
		f := namedFn(t, prog, "f")
		before := f.Instrs()

		// f is called three times, and the hook takes the patch back at the first.
		d := &recordingDebugger{recordBreaks: true}
		d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) { d.unpatch(fn, ip) }
		d.patch(f, 0)

		res := execute(prog, d, false)
		require.NoError(t, res.err)
		require.Equal(t, "6", res.out)
		require.Equal(t, int64(1), d.breaks.Load())
		require.Empty(t, d.problemList())
		require.Equal(t, before, f.Instrs())
	})

	t.Run("patched again", func(t *testing.T) {
		prog := compileOrFail(t, loopProgram)
		f := namedFn(t, prog, "f")

		d := &recordingDebugger{}
		d.patch(f, 0)
		d.unpatch(f, 0)
		d.patch(f, 0)

		res := execute(prog, d, false)
		require.NoError(t, res.err)
		require.Equal(t, "6", res.out)
		require.Equal(t, int64(3), d.breaks.Load())
		require.Empty(t, d.problemList())
	})
}

// substituteDebugger returns, from OnBreak, an instruction of the test's choice
// instead of the one that was patched.
type substituteDebugger struct {
	*recordingDebugger
	instead vm.Instr
}

var _ vm.Debugger = (*substituteDebugger)(nil)

func (d *substituteDebugger) OnBreak(m *vm.VM) vm.Instr {
	d.breaks.Add(1)
	return d.instead
}

// The interpreter executes the instruction that OnBreak returns, and only that
// one: it does not execute the patched one, and it does not look at the patched
// one again. That is what lets a debugger resume from a breakpoint with no
// unpatching.
func TestBreakExecutesWhatOnBreakReturns(t *testing.T) {
	prog := compileOrFail(t, `print(1 + 2)`)
	main := namedFn(t, prog, "main")

	// print(1 + 2) with the 1 replaced by the 2: print(2 + 2).
	var ones, twos []int
	for ip, in := range main.Instrs() {
		if in.Op() != vm.OpNewInt {
			continue
		}
		switch in.Op1() {
		case 1:
			ones = append(ones, ip)
		case 2:
			twos = append(twos, ip)
		}
	}
	require.Len(t, ones, 1)
	require.Len(t, twos, 1)

	d := &substituteDebugger{
		recordingDebugger: &recordingDebugger{},
		instead:           main.Instrs()[twos[0]],
	}
	main.PatchBreak(ones[0])

	res := execute(prog, d, false)
	require.NoError(t, res.err)
	require.Equal(t, "4", res.out)
	require.Equal(t, int64(1), d.breaks.Load())
}

// Nothing is wrong with a function that has a patched instruction being
// inspected: Instrs reports OpBreak where the patch is, and PatchBreak returns
// the instruction it replaced, operands and all.
func TestPatchBreakReturnsTheOriginal(t *testing.T) {
	prog := compileOrFail(t, loopProgram)
	main := namedFn(t, prog, "main")
	before := main.Instrs()

	// f(i): a call with one argument and one result.
	call := onlyIP(t, main, "a call with a result", func(ip int, in vm.Instr) bool {
		return in.Op() == vm.OpCall && in.Op2() == 1
	})

	orig := main.PatchBreak(call)
	require.Equal(t, before[call], orig)
	require.Equal(t, vm.OpCall, orig.Op())
	require.Equal(t, uint32(1), orig.Op1())
	require.Equal(t, uint16(1), orig.Op2())

	patched := main.Instrs()
	require.Equal(t, vm.OpBreak, patched[call].Op())
	for ip := range before {
		if ip != call {
			require.Equal(t, before[ip], patched[ip], "ip %d", ip)
		}
	}

	main.RestoreInstr(call, orig)
	require.Equal(t, before, main.Instrs())

	// Patching an instruction again after it was restored is not patching it
	// twice.
	require.Equal(t, orig, main.PatchBreak(call))
}

// Instrs returns a copy: changing it does not change the function, and a patch
// made later does not change a copy taken before.
func TestFnInstrsIsACopy(t *testing.T) {
	prog := compileOrFail(t, loopProgram)
	f := namedFn(t, prog, "f")

	snapshot := f.Instrs()
	require.NotEmpty(t, snapshot)

	scribbled := f.Instrs()
	for i := range scribbled {
		scribbled[i] = vm.Instr{}
	}
	require.NotEqual(t, snapshot, scribbled)
	require.Equal(t, snapshot, f.Instrs())

	f.PatchBreak(0)
	require.Equal(t, vm.OpInitCallFrame, snapshot[0].Op())
	require.Equal(t, vm.OpBreak, f.Instrs()[0].Op())
}

// PatchBreak panics for an ip that is out of range and for one that is already
// patched: the caller would be left with an OpBreak to return from OnBreak, which
// the VM would call again for ever. RestoreInstr panics for an ip out of range. A
// panic leaves the function as it was.
func TestPatchBreakPanics(t *testing.T) {
	prog := compileOrFail(t, loopProgram)
	f := namedFn(t, prog, "f")
	before := f.Instrs()
	n := len(before)

	for _, ip := range []int{-1, n, n + 100} {
		require.Panics(t, func() { f.PatchBreak(ip) }, "PatchBreak(%d)", ip)
		require.Panics(t, func() { f.RestoreInstr(ip, before[0]) }, "RestoreInstr(%d)", ip)
		require.Equal(t, before, f.Instrs())
	}

	orig := f.PatchBreak(1)
	patched := f.Instrs()
	require.Panics(t, func() { f.PatchBreak(1) }, "PatchBreak of a patched instruction")
	require.Equal(t, patched, f.Instrs())

	f.RestoreInstr(1, orig)
	require.Equal(t, before, f.Instrs())
}

// computeMaxStack panics on an OpBreak: a patch is made after the stack bound is
// computed, so it can never be what the function was compiled to. It computes the
// bound again when the instruction is back.
func TestComputeMaxStackPanicsOnOpBreak(t *testing.T) {
	prog := compileOrFail(t, loopProgram)

	// Every instruction of these functions is reachable, so computeMaxStack sees
	// whichever one is patched.
	for _, name := range []string{"f", "main"} {
		fn := namedFn(t, prog, name)
		want := fn.ComputeMaxStackForTest()

		for ip := range fn.Instrs() {
			orig := fn.PatchBreak(ip)
			msg := panicMessage(func() { fn.ComputeMaxStackForTest() })
			require.Contains(t, msg, "OpBreak", "%s@%d", name, ip)
			require.Contains(t, msg, fmt.Sprintf("ip %d", ip), "%s@%d", name, ip)

			fn.RestoreInstr(ip, orig)
			require.Equal(t, want, fn.ComputeMaxStackForTest(), "%s@%d", name, ip)
		}
	}
}

// panicMessage returns what f panics with, as text, or "" if it does not.
func panicMessage(f func()) (msg string) {
	defer func() {
		r := recover()
		if r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

// exitProbe records the function that DebugCurrent reports in OnExit.
type exitProbe struct {
	*recordingDebugger
	called bool
	fn     *vm.Fn
}

var _ vm.Debugger = (*exitProbe)(nil)

func (p *exitProbe) OnExit(m *vm.VM, err error) {
	p.called = true
	p.fn, _ = m.DebugCurrent()
	p.recordingDebugger.OnExit(m, err)
}

// DebugCurrent reports the function and the ip that the hooks are about:
// OnCoroutineStart is at the first instruction of the coroutine's function, and
// OnCoroutineExit has no function. In OnExit there is no running coroutine, which
// DebugCurrent copes with, also when Run did not start one.
func TestDebugCurrentInHooks(t *testing.T) {
	t.Run("program", func(t *testing.T) {
		prog := compileOrFail(t, `print(1)`)
		d := &exitProbe{recordingDebugger: &recordingDebugger{}}
		res := execute(prog, d, false)
		require.NoError(t, res.err)

		events := d.snapshot()
		starts := eventsOfKind(events, hookStart)
		require.Len(t, starts, 1)
		require.Equal(t, "$main", starts[0].fn)
		require.Equal(t, 0, starts[0].ip)
		require.Same(t, prog.MainFn(), starts[0].at)

		exits := eventsOfKind(events, hookCoExit)
		require.Len(t, exits, 1)
		require.Nil(t, exits[0].at)

		require.True(t, d.called)
		require.Nil(t, d.fn)
	})

	t.Run("Run cannot start", func(t *testing.T) {
		prog := compileOrFail(t, `print(1)`)
		d := &exitProbe{recordingDebugger: &recordingDebugger{}}
		m := newHookVM(prog, &strings.Builder{}, d)

		err := m.Run(make([]vm.Value, 1<<20+1))
		require.True(t, errors.Is(err, vm.ErrStackOverflow))
		require.True(t, d.called)
		require.Nil(t, d.fn)
	})
}

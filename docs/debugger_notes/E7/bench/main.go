// Command bench is the interleaved benchmark harness of evaluation E1.
//
//	bench run    -script S -expect OUT -runs N -cpu C -bin name=path ... -out raw.jsonl
//	bench report -in raw.jsonl -ref NAME [-ga GROUP -gb GROUP]
//
// run executes every binary once per round, in an order that rotates from round
// to round, pinned to one CPU, and records wall time, rusage and user-mode
// hardware counters (cycles, instructions, branches, branch misses) of each
// run. A run during which other tasks used the pinned CPU or its hyperthread
// sibling is discarded and repeated; the decision looks at the CPUs' busy
// time only, never at the measurements.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func init() {
	// Counters and the CPU affinity belong to the OS thread: the harness must
	// stay on one thread, the one that forks the children.
	runtime.LockOSThread()
}

type binSpec struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type runResult struct {
	Round     int    `json:"round"`
	Pos       int    `json:"pos"`
	Attempt   int    `json:"attempt"`
	Bin       string `json:"bin"`
	WallNs    int64  `json:"wall_ns"`
	UserNs    int64  `json:"user_ns"`
	SysNs     int64  `json:"sys_ns"`
	MaxRSSKB  int64  `json:"maxrss_kb"`
	Cycles    uint64 `json:"cycles"`
	Instr     uint64 `json:"instr"`
	Branches  uint64 `json:"branches"`
	BrMiss    uint64 `json:"brmiss"`
	Mux       bool   `json:"mux,omitempty"`
	ForeignP  int64  `json:"foreign_pin_ns"`
	ForeignS  int64  `json:"foreign_sib_ns"`
	Nivcsw    int64  `json:"nivcsw"`
	Discarded bool   `json:"discarded,omitempty"`
	Forced    bool   `json:"forced,omitempty"`
	Out       string `json:"out,omitempty"`
	CPU       int    `json:"cpu"`
	Sib       int    `json:"sib"`
}

type runMeta struct {
	Script       string    `json:"script"`
	Expect       string    `json:"expect"`
	Env          []string  `json:"env"`
	CPU          int       `json:"cpu"`
	Sibling      int       `json:"sibling"`
	Bins         []binSpec `json:"bins"`
	Runs         int       `json:"runs"`
	MaxForeignNs int64     `json:"max_foreign_ns"`
	FracPin      float64   `json:"frac_pin"`
	FracSib      float64   `json:"frac_sib"`
	Started      string    `json:"started"`
}

// record is one line of the raw data file.
type record struct {
	Meta *runMeta   `json:"meta,omitempty"`
	Run  *runResult `json:"run,omitempty"`
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: bench run|report [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

type harness struct {
	meta     runMeta
	args     []string
	env      []string
	counters *counterSet
	stdout   *os.File
	stderr   *os.File
	pinned   bool
	keepOut  bool
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	script := fs.String("script", "", "script passed as the only argument to every binary")
	expect := fs.String("expect", "", "expected stdout (trimmed); empty: not checked")
	runs := fs.Int("runs", 10, "number of rounds")
	cpu := fs.Int("cpu", 3, "CPU to pin to; -1: do not pin")
	sibling := fs.Int("sibling", -2, "hyperthread sibling to watch; -2: autodetect")
	maxForeign := fs.Duration("maxforeign", time.Millisecond,
		"floor of the foreign-load threshold: other tasks may always run this long on the pinned CPU or its sibling")
	fracPin := fs.Float64("fracpin", 0.01,
		"discard a run if other tasks ran longer than this fraction of its wall time on the pinned CPU")
	fracSib := fs.Float64("fracsib", 0.02,
		"discard a run if other tasks ran longer than this fraction of its wall time on the sibling CPU")
	maxAttempts := fs.Int("maxattempts", 300,
		"attempts per run: when the last one is still disturbed, the quietest of them is kept and flagged")
	gate := fs.Duration("gate", 0, "before every attempt wait (up to 3 s) until the pinned CPU and its sibling "+
		"were idle for this long (0: do not)")
	retrySleep := fs.Duration("retrysleep", time.Second, "pause before repeating a discarded run")
	out := fs.String("out", "", "raw data file (JSON lines)")
	quiet := fs.Bool("q", false, "no per-round output")
	keepOut := fs.Bool("keepout", false, "store the stdout of every run in the raw data")
	resume := fs.Bool("resume", false, "continue the study in -out at its first incomplete round, appending to it")
	maxStall := fs.Int("maxstall", 0, "exit with status 3 after this many discarded runs in a row (0: never); "+
		"the caller picks another CPU pair and resumes")
	var envs, bins, extra multiFlag
	fs.Var(&extra, "arg", "extra argument for every run, after the script (repeatable)")
	fs.Var(&envs, "env", "K=V added to the environment of the runs (repeatable)")
	fs.Var(&bins, "bin", "name=path of a binary (repeatable); the first is the reference")
	err := fs.Parse(args)
	if err != nil {
		return err
	}

	h := &harness{}
	h.meta = runMeta{
		Script:       *script,
		Expect:       *expect,
		Env:          envs,
		CPU:          *cpu,
		Runs:         *runs,
		MaxForeignNs: maxForeign.Nanoseconds(),
		FracPin:      *fracPin,
		FracSib:      *fracSib,
		Started:      time.Now().Format(time.RFC3339),
	}
	for _, b := range bins {
		name, path, ok := strings.Cut(b, "=")
		if !ok {
			return fmt.Errorf("bad -bin %q", b)
		}
		h.meta.Bins = append(h.meta.Bins, binSpec{Name: name, Path: path})
	}
	if len(h.meta.Bins) == 0 {
		return fmt.Errorf("no -bin")
	}
	if *script != "" {
		h.args = []string{*script}
	}
	h.args = append(h.args, extra...)
	h.keepOut = *keepOut
	h.env = append(os.Environ(), envs...)

	h.meta.Sibling = -1
	if *cpu >= 0 {
		h.pinned = true
		err = pinThread(*cpu)
		if err != nil {
			return err
		}
		h.meta.Sibling = *sibling
		if *sibling == -2 {
			h.meta.Sibling = siblingOf(*cpu)
		}
	}

	h.counters, err = openCounters()
	if err != nil {
		return err
	}

	h.stdout, err = os.CreateTemp("", "e1bench-out")
	if err != nil {
		return err
	}
	defer os.Remove(h.stdout.Name())
	h.stderr, err = os.CreateTemp("", "e1bench-err")
	if err != nil {
		return err
	}
	defer os.Remove(h.stderr.Name())

	startRound := 0
	if *resume {
		prev, err := loadStudy(*out)
		if err != nil {
			return err
		}
		startRound = len(prev.rounds)
		for i, round := range prev.rounds {
			if round != i {
				return fmt.Errorf("cannot resume: round %d is incomplete but %d is complete", i, round)
			}
		}
	}

	var rawOut *bufio.Writer
	if *out != "" {
		flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		if *resume {
			flags = os.O_WRONLY | os.O_APPEND
		}
		f, err := os.OpenFile(*out, flags, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		rawOut = bufio.NewWriter(f)
		defer rawOut.Flush()
	}
	emit := func(r record) {
		if rawOut == nil {
			return
		}
		line, err := json.Marshal(r)
		if err != nil {
			panic(err)
		}
		rawOut.Write(line)
		rawOut.WriteByte('\n')
		rawOut.Flush()
	}
	emit(record{Meta: &h.meta})

	// One unrecorded run of every binary: page cache, and a check that each
	// prints the expected result.
	for _, b := range h.meta.Bins {
		_, err = h.runOnce(b)
		if err != nil {
			return fmt.Errorf("warm-up of %s: %w", b.Name, err)
		}
	}

	n := len(h.meta.Bins)
	discards, disturbedRounds, forced, stall := 0, 0, 0, 0
	for round := startRound; round < *runs; round++ {
		roundDisturbed := false
		line := make([]string, n)
		for pos := 0; pos < n; pos++ {
			bi := (round + pos) % n // the start of the round rotates
			b := h.meta.Bins[bi]
			// The attempts at this run, written once it is settled: all discarded
			// but the one that is kept, the first that is quiet enough or, when the
			// retry limit is reached, the quietest.
			var attempts []*runResult
			bestIdx, bestScore := -1, 0.0
			flush := func(keep int) {
				for i, a := range attempts {
					a.Discarded = i != keep
					emit(record{Run: a})
				}
			}
			for attempt := 0; ; attempt++ {
				if *gate > 0 && h.pinned {
					h.waitQuiet(*gate)
				}
				res, err := h.runOnce(b)
				if err != nil {
					return fmt.Errorf("%s: %w", b.Name, err)
				}
				res.Round, res.Pos, res.Attempt = round, pos, attempt
				attempts = append(attempts, res)
				limP := max(h.meta.MaxForeignNs, int64(h.meta.FracPin*float64(res.WallNs)))
				limS := max(h.meta.MaxForeignNs, int64(h.meta.FracSib*float64(res.WallNs)))
				// how far over its threshold the foreign load of the run is (1: at it)
				score := max(float64(res.ForeignP)/float64(limP), float64(res.ForeignS)/float64(limS))
				if score <= 1 {
					stall = 0
					flush(attempt)
					line[bi] = fmt.Sprintf("%s %.3f", b.Name, float64(res.WallNs)/1e9)
					break
				}
				discards++
				stall++
				roundDisturbed = true
				if bestIdx < 0 || score < bestScore {
					bestIdx, bestScore = attempt, score
				}
				if attempt+1 >= *maxAttempts {
					// Retry limit. The decision looks at the foreign load only.
					stall = 0
					forced++
					attempts[bestIdx].Forced = true
					flush(bestIdx)
					line[bi] = fmt.Sprintf("%s %.3f*", b.Name, float64(attempts[bestIdx].WallNs)/1e9)
					break
				}
				if *maxStall > 0 && stall >= *maxStall {
					flush(-1)
					if rawOut != nil {
						rawOut.Flush()
					}
					fmt.Fprintf(os.Stderr, "stalled: %d discarded runs in a row on CPU %d (sibling %d)\n",
						stall, h.meta.CPU, h.meta.Sibling)
					os.Exit(3)
				}
				time.Sleep(*retrySleep)
			}
		}
		if roundDisturbed {
			disturbedRounds++
		}
		if !*quiet {
			fmt.Fprintf(os.Stderr, "round %2d/%d  %s  [discards so far %d]\n",
				round+1, *runs, strings.Join(line, " | "), discards)
		}
	}
	fmt.Fprintf(os.Stderr, "done: %d rounds, %d discarded runs, %d rounds with a discard, %d forced runs\n",
		*runs, discards, disturbedRounds, forced)
	return nil
}

// runOnce runs b once and measures it.
func (h *harness) runOnce(b binSpec) (*runResult, error) {
	h.stdout.Truncate(0)
	h.stdout.Seek(0, 0)
	h.stderr.Truncate(0)
	h.stderr.Seek(0, 0)

	cmd := exec.Command(b.Path, h.args...)
	cmd.Env = h.env
	cmd.Stdout = h.stdout
	cmd.Stderr = h.stderr

	var t0, t1 map[int]int64
	var err error
	if h.pinned {
		t0, err = readRunTimes()
		if err != nil {
			return nil, err
		}
	}
	c0, err := h.counters.Read()
	if err != nil {
		return nil, err
	}
	start := time.Now()
	runErr := cmd.Run()
	wall := time.Since(start)
	c1, err := h.counters.Read()
	if err != nil {
		return nil, err
	}
	if h.pinned {
		t1, err = readRunTimes()
		if err != nil {
			return nil, err
		}
	}
	if runErr != nil {
		stderr, _ := os.ReadFile(h.stderr.Name())
		return nil, fmt.Errorf("run failed: %v\n%s", runErr, stderr)
	}

	got, err := os.ReadFile(h.stdout.Name())
	if err != nil {
		return nil, err
	}
	if h.meta.Expect != "" && string(bytes.TrimSpace(got)) != h.meta.Expect {
		return nil, fmt.Errorf("unexpected output %q, want %q", bytes.TrimSpace(got), h.meta.Expect)
	}

	ru := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	var kept string
	if h.keepOut {
		kept = string(got)
	}
	res := &runResult{
		CPU:      h.meta.CPU,
		Sib:      h.meta.Sibling,
		Bin:      b.Name,
		WallNs:   wall.Nanoseconds(),
		UserNs:   ru.Utime.Nano(),
		SysNs:    ru.Stime.Nano(),
		MaxRSSKB: ru.Maxrss,
		Nivcsw:   ru.Nivcsw,
		Cycles:   c1[0].Value - c0[0].Value,
		Instr:    c1[1].Value - c0[1].Value,
		Branches: c1[2].Value - c0[2].Value,
		BrMiss:   c1[3].Value - c0[3].Value,
		Out:      kept,
	}
	for i := range c0 {
		if c1[i].Enabled-c0[i].Enabled != c1[i].Running-c0[i].Running {
			res.Mux = true
		}
	}
	if h.pinned {
		own := res.UserNs + res.SysNs
		res.ForeignP = max(0, t1[h.meta.CPU]-t0[h.meta.CPU]-own)
		if h.meta.Sibling >= 0 {
			res.ForeignS = t1[h.meta.Sibling] - t0[h.meta.Sibling]
		}
	}
	return res, nil
}

// waitQuiet returns when the pinned CPU and its sibling have run (almost) nothing
// but the harness for a window of the given length, or after about three
// seconds, whichever comes first.
func (h *harness) waitQuiet(window time.Duration) {
	for i := 0; i < 10; i++ {
		t0, err := readRunTimes()
		if err != nil {
			return
		}
		time.Sleep(window)
		t1, err := readRunTimes()
		if err != nil {
			return
		}
		busy := t1[h.meta.CPU] - t0[h.meta.CPU]
		if h.meta.Sibling >= 0 {
			busy += t1[h.meta.Sibling] - t0[h.meta.Sibling]
		}
		if busy < 500_000 { // 0.5 ms in the window, harness included
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

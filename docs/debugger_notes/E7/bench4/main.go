// Command bench is the interleaved benchmark harness of evaluation E4. It is the harness of
// E1 (docs/debugger_notes/E1.md, appendix B) with two changes of kind: a configuration is a
// command line of its own (a binary and its arguments), and what is measured is a window of
// the run, which starts when the harness sees a marker line on the standard output of the
// configuration (and, if the configuration says so, writes a line to its standard input at
// that moment) and ends at a second marker line. That is how the start-up of a debugged
// program (the debuggee's compile, the connection, the commands that set the watchpoint)
// is left out of the measurement, and how the end of the program is told apart from the
// end of the debugger that shows it.
//
//	bench run    -config study.json -out raw.jsonl -runs N -cpu C
//	bench report -in raw.jsonl -pair NUM/DEN ...
//
// run executes every configuration once per round, in an order that rotates from round to
// round, pinned to one CPU (the children inherit it, the debuggee included), and records
// wall time, rusage and user-mode hardware counters (cycles, instructions, branches,
// branch misses) of the window and of the whole process tree of each run. A run during which
// other tasks used the pinned CPU or its hyperthread sibling is discarded and repeated; the
// decision looks at the CPUs' busy time only, never at the measurements.
//
// The counters are read with read(2) on the perf_event_open file descriptors, which are
// opened with inherit on the harness thread: a read adds up the thread, the children that
// have exited and the children that are alive, so reading at the two markers gives the
// work of the whole tree between them.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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

// configSpec is one configuration of a study: a command line, and where its window is.
type configSpec struct {
	Name string   `json:"name"`
	Path string   `json:"path"`
	Args []string `json:"args"`

	// Ready is a regular expression: the window starts when a line of the standard
	// output matches it. If Send is not empty it is written to the standard input of the
	// process at that moment, and the window starts before it is written.
	Ready string `json:"ready"`
	Send  string `json:"send"`

	// Until is a regular expression: the window ends when a line that follows the one
	// that started it matches it. The standard input is closed then.
	Until string `json:"until"`

	ready, until *regexp.Regexp
}

// studyFile is the input of run.
type studyFile struct {
	Script  string        `json:"script"`
	Expect  string        `json:"expect"` // the result line the program must print (also as out|RESULT)
	Env     []string      `json:"env"`
	Configs []*configSpec `json:"configs"`
}

type runResult struct {
	Round   int    `json:"round"`
	Pos     int    `json:"pos"`
	Attempt int    `json:"attempt"`
	Bin     string `json:"bin"`

	// The window: from the first marker to the second.
	WallNs   int64  `json:"wall_ns"`
	Cycles   uint64 `json:"cycles"`
	Instr    uint64 `json:"instr"`
	Branches uint64 `json:"branches"`
	BrMiss   uint64 `json:"brmiss"`

	// The whole run, from the start of the process to its exit, and the two parts of it
	// that are not the window.
	TotalWallNs   int64  `json:"total_wall_ns"`
	TotalCycles   uint64 `json:"total_cycles"`
	TotalInstr    uint64 `json:"total_instr"`
	StartupNs     int64  `json:"startup_ns"`
	TeardownNs    int64  `json:"teardown_ns"`
	UserNs        int64  `json:"user_ns"`
	SysNs         int64  `json:"sys_ns"`
	MaxRSSKB      int64  `json:"maxrss_kb"`
	Mux           bool   `json:"mux,omitempty"`
	ForeignP      int64  `json:"foreign_pin_ns"`
	ForeignS      int64  `json:"foreign_sib_ns"`
	Nivcsw        int64  `json:"nivcsw"`
	Discarded     bool   `json:"discarded,omitempty"`
	Forced        bool   `json:"forced,omitempty"`
	CPU           int    `json:"cpu"`
	Sib           int    `json:"sib"`
	OutputPreview string `json:"output_preview,omitempty"`
}

type runMeta struct {
	Study        studyFile `json:"study"`
	CPU          int       `json:"cpu"`
	Sibling      int       `json:"sibling"`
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
	env      []string
	counters *counterSet
	stderr   *os.File
	pinned   bool
	hcpu     int // where the harness thread waits while a run goes on; -1: where it is
	timeout  time.Duration
}

func loadStudyFile(path string) (*studyFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sf studyFile
	err = json.Unmarshal(data, &sf)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(sf.Configs) == 0 {
		return nil, fmt.Errorf("%s: no configurations", path)
	}
	for _, c := range sf.Configs {
		c.ready, err = regexp.Compile(c.Ready)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: ready: %w", path, c.Name, err)
		}
		c.until, err = regexp.Compile(c.Until)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: until: %w", path, c.Name, err)
		}
	}
	return &sf, nil
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	config := fs.String("config", "", "study file (JSON)")
	runs := fs.Int("runs", 10, "number of rounds")
	cpu := fs.Int("cpu", 3, "CPU to pin to; -1: do not pin")
	sibling := fs.Int("sibling", -2, "hyperthread sibling to watch; -2: autodetect")
	hcpu := fs.Int("hcpu", -1, "CPU the harness itself runs on while a configuration runs (-1: the pinned CPU, as in E1). "+
		"On the pinned CPU the harness thread that is woken by a marker waits for the time slice of the process it is "+
		"measuring to end (about 3 ms), which moves the start of a window; on another CPU it does not")
	maxForeign := fs.Duration("maxforeign", time.Millisecond,
		"floor of the foreign-load threshold: other tasks may always run this long on the pinned CPU or its sibling")
	fracPin := fs.Float64("fracpin", 0.01,
		"discard a run if other tasks ran longer than this fraction of its wall time on the pinned CPU")
	fracSib := fs.Float64("fracsib", 0.02,
		"discard a run if other tasks ran longer than this fraction of its wall time on the sibling CPU")
	maxAttempts := fs.Int("maxattempts", 300,
		"attempts per run: when the last one is still disturbed, the quietest of them is kept and flagged")
	retrySleep := fs.Duration("retrysleep", time.Second, "pause before repeating a discarded run")
	timeout := fs.Duration("timeout", 5*time.Minute, "longest a run may take before it is killed and the study fails")
	out := fs.String("out", "", "raw data file (JSON lines)")
	quiet := fs.Bool("q", false, "no per-round output")
	resume := fs.Bool("resume", false, "continue the study in -out at its first incomplete round, appending to it")
	var envs multiFlag
	fs.Var(&envs, "env", "K=V added to the environment of the runs (repeatable)")
	err := fs.Parse(args)
	if err != nil {
		return err
	}

	sf, err := loadStudyFile(*config)
	if err != nil {
		return err
	}
	sf.Env = append(sf.Env, envs...)

	h := &harness{timeout: *timeout, hcpu: *hcpu}
	h.meta = runMeta{
		Study:        *sf,
		CPU:          *cpu,
		Runs:         *runs,
		MaxForeignNs: maxForeign.Nanoseconds(),
		FracPin:      *fracPin,
		FracSib:      *fracSib,
		Started:      time.Now().Format(time.RFC3339),
	}
	h.env = append(os.Environ(), sf.Env...)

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

	h.stderr, err = os.CreateTemp("", "e4bench-err")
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

	// One unrecorded run of every configuration: page cache, and a check that each
	// prints the expected result and has its two markers.
	for _, c := range sf.Configs {
		_, err = h.runOnce(c)
		if err != nil {
			return fmt.Errorf("warm-up of %s: %w", c.Name, err)
		}
	}

	n := len(sf.Configs)
	discards, disturbedRounds, forced := 0, 0, 0
	for round := startRound; round < *runs; round++ {
		roundDisturbed := false
		line := make([]string, n)
		for pos := 0; pos < n; pos++ {
			bi := (round + pos) % n // the start of the round rotates
			c := sf.Configs[bi]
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
				res, err := h.runOnce(c)
				if err != nil {
					return fmt.Errorf("%s: %w", c.Name, err)
				}
				res.Round, res.Pos, res.Attempt = round, pos, attempt
				attempts = append(attempts, res)
				limP := max(h.meta.MaxForeignNs, int64(h.meta.FracPin*float64(res.TotalWallNs)))
				limS := max(h.meta.MaxForeignNs, int64(h.meta.FracSib*float64(res.TotalWallNs)))
				// how far over its threshold the foreign load of the run is (1: at it)
				score := max(float64(res.ForeignP)/float64(limP), float64(res.ForeignS)/float64(limS))
				if score <= 1 {
					flush(attempt)
					line[bi] = fmt.Sprintf("%s %.3f", c.Name, float64(res.WallNs)/1e9)
					break
				}
				discards++
				roundDisturbed = true
				if bestIdx < 0 || score < bestScore {
					bestIdx, bestScore = attempt, score
				}
				if attempt+1 >= *maxAttempts {
					// Retry limit. The decision looks at the foreign load only.
					forced++
					attempts[bestIdx].Forced = true
					flush(bestIdx)
					line[bi] = fmt.Sprintf("%s %.3f*", c.Name, float64(attempts[bestIdx].WallNs)/1e9)
					break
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

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(s string) error { *m = append(*m, s); return nil }

// runOnce runs a configuration once and measures it.
func (h *harness) runOnce(c *configSpec) (*runResult, error) {
	h.stderr.Truncate(0)
	h.stderr.Seek(0, 0)

	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		return nil, err
	}
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Env = h.env
	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = h.stderr

	var t0, t1 map[int]int64
	if h.pinned {
		t0, err = readRunTimes()
		if err != nil {
			return nil, err
		}
	}
	cStart, err := h.counters.Read()
	if err != nil {
		return nil, err
	}
	if h.pinned && h.hcpu >= 0 {
		// The child inherits the affinity of the thread that forks it.
		err = pinThread(h.meta.CPU)
		if err != nil {
			return nil, err
		}
	}
	start := time.Now()
	err = cmd.Start()
	inR.Close()
	outW.Close()
	if err != nil {
		inW.Close()
		outR.Close()
		return nil, err
	}
	if h.pinned && h.hcpu >= 0 {
		err = pinThread(h.hcpu)
		if err != nil {
			inW.Close()
			outR.Close()
			cmd.Process.Kill()
			cmd.Wait()
			return nil, err
		}
	}

	// fail ends the process, which has not finished the way the configuration says.
	fail := func(format string, a ...any) (*runResult, error) {
		inW.Close()
		outR.Close()
		cmd.Process.Kill()
		cmd.Wait()
		stderr, _ := os.ReadFile(h.stderr.Name())
		return nil, fmt.Errorf(format+"\nstderr: %s", append(a, stderr)...)
	}

	err = outR.SetReadDeadline(start.Add(h.timeout))
	if err != nil {
		return fail("%v", err)
	}
	rd := bufio.NewReaderSize(outR, 1<<16)
	var output bytes.Buffer
	state := 0 // 0: before the window, 1: in it, 2: after it
	var cW0, cW1 []counterValue
	var tW0, tW1 time.Time
	stdinOpen := true
	for {
		line, rerr := rd.ReadString('\n')
		if line != "" {
			now := time.Now()
			output.WriteString(line)
			text := strings.TrimRight(line, "\r\n")
			switch state {
			case 0:
				if c.ready.MatchString(text) {
					cW0, err = h.counters.Read()
					if err != nil {
						return fail("%v", err)
					}
					tW0 = time.Now()
					if c.Send != "" {
						_, err = io.WriteString(inW, c.Send)
						if err != nil {
							return fail("writing %q to the standard input: %v", c.Send, err)
						}
					}
					state = 1
				} else if c.until.MatchString(text) {
					return fail("the end marker %q came before the start marker %q\noutput: %s", c.Until, c.Ready, output.String())
				}
			case 1:
				if c.until.MatchString(text) {
					tW1 = now
					cW1, err = h.counters.Read()
					if err != nil {
						return fail("%v", err)
					}
					state = 2
					inW.Close()
					stdinOpen = false
				}
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return fail("reading the output: %v\noutput so far: %s", rerr, output.String())
		}
	}
	if stdinOpen {
		inW.Close()
	}
	outR.Close()
	runErr := cmd.Wait()
	end := time.Now()
	cEnd, err := h.counters.Read()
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
		return nil, fmt.Errorf("run failed: %v\nstderr: %s\noutput: %s", runErr, stderr, output.String())
	}
	if state != 2 {
		return nil, fmt.Errorf("the window did not close (state %d)\noutput: %s", state, output.String())
	}
	if h.meta.Study.Expect != "" {
		ok := false
		for _, l := range strings.Split(output.String(), "\n") {
			l = strings.TrimSpace(l)
			if l == h.meta.Study.Expect || l == "out|"+h.meta.Study.Expect {
				ok = true
			}
		}
		if !ok {
			return nil, fmt.Errorf("the output has no line %q\noutput: %s", h.meta.Study.Expect, output.String())
		}
	}

	ru := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	res := &runResult{
		CPU:         h.meta.CPU,
		Sib:         h.meta.Sibling,
		Bin:         c.Name,
		WallNs:      tW1.Sub(tW0).Nanoseconds(),
		Cycles:      cW1[0].Value - cW0[0].Value,
		Instr:       cW1[1].Value - cW0[1].Value,
		Branches:    cW1[2].Value - cW0[2].Value,
		BrMiss:      cW1[3].Value - cW0[3].Value,
		TotalWallNs: end.Sub(start).Nanoseconds(),
		TotalCycles: cEnd[0].Value - cStart[0].Value,
		TotalInstr:  cEnd[1].Value - cStart[1].Value,
		StartupNs:   tW0.Sub(start).Nanoseconds(),
		TeardownNs:  end.Sub(tW1).Nanoseconds(),
		UserNs:      ru.Utime.Nano(),
		SysNs:       ru.Stime.Nano(),
		MaxRSSKB:    ru.Maxrss,
		Nivcsw:      ru.Nivcsw,
	}
	for i := range cW0 {
		if cW1[i].Enabled-cW0[i].Enabled != cW1[i].Running-cW0[i].Running {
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

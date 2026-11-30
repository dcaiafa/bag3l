package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
)

type metric struct {
	Name string
	Get  func(r *runResult) float64
}

var (
	mWall     = metric{"wall (s)", func(r *runResult) float64 { return float64(r.WallNs) / 1e9 }}
	mCycles   = metric{"cycles (G)", func(r *runResult) float64 { return float64(r.Cycles) / 1e9 }}
	mInstr    = metric{"instructions (G)", func(r *runResult) float64 { return float64(r.Instr) / 1e9 }}
	mBranches = metric{"branches (G)", func(r *runResult) float64 { return float64(r.Branches) / 1e9 }}
	mBrMiss   = metric{"branch misses (M)", func(r *runResult) float64 { return float64(r.BrMiss) / 1e6 }}
	mGHz      = metric{"GHz", func(r *runResult) float64 { return float64(r.Cycles) / float64(r.WallNs) }}
	mIPC      = metric{"IPC", func(r *runResult) float64 { return float64(r.Instr) / float64(r.Cycles) }}
	mStartup  = metric{"start-up (ms)", func(r *runResult) float64 { return float64(r.StartupNs) / 1e6 }}
	mTeardown = metric{"tear-down (ms)", func(r *runResult) float64 { return float64(r.TeardownNs) / 1e6 }}
	mTotal    = metric{"total wall (s)", func(r *runResult) float64 { return float64(r.TotalWallNs) / 1e9 }}
	mTotInstr = metric{"total instructions (G)", func(r *runResult) float64 { return float64(r.TotalInstr) / 1e9 }}
	mRSS      = metric{"max RSS (MB)", func(r *runResult) float64 { return float64(r.MaxRSSKB) / 1024 }}
)

// study is the raw data of one bench run, regrouped.
type study struct {
	meta   runMeta
	all    []*runResult
	bins   []string
	good   map[string]map[int]*runResult // bin -> round -> accepted run
	rounds []int                         // rounds in which every binary has an accepted run
}

func loadStudy(path string) (*study, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := &study{good: make(map[string]map[int]*runResult)}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var rec record
		err = json.Unmarshal(sc.Bytes(), &rec)
		if err != nil {
			return nil, err
		}
		if rec.Meta != nil {
			s.meta = *rec.Meta
		}
		if rec.Run != nil {
			s.all = append(s.all, rec.Run)
		}
	}
	err = sc.Err()
	if err != nil {
		return nil, err
	}
	for _, c := range s.meta.Study.Configs {
		s.bins = append(s.bins, c.Name)
		s.good[c.Name] = make(map[int]*runResult)
	}
	for _, r := range s.all {
		if !r.Discarded {
			s.good[r.Bin][r.Round] = r
		}
	}
	maxRound := -1
	for _, r := range s.all {
		maxRound = max(maxRound, r.Round)
	}
	for round := 0; round <= maxRound; round++ {
		complete := true
		for _, b := range s.bins {
			if s.good[b][round] == nil {
				complete = false
			}
		}
		if complete {
			s.rounds = append(s.rounds, round)
		}
	}
	return s, nil
}

func (s *study) series(bin string, m metric) []float64 {
	xs := make([]float64, len(s.rounds))
	for i, round := range s.rounds {
		xs[i] = m.Get(s.good[bin][round])
	}
	return xs
}

func median(xs []float64) float64 {
	ys := append([]float64(nil), xs...)
	sort.Float64s(ys)
	n := len(ys)
	if n == 0 {
		return math.NaN()
	}
	if n%2 == 1 {
		return ys[n/2]
	}
	return (ys[n/2-1] + ys[n/2]) / 2
}

func minOf(xs []float64) float64 {
	m := math.Inf(1)
	for _, x := range xs {
		m = math.Min(m, x)
	}
	return m
}

func maxOf(xs []float64) float64 {
	m := math.Inf(-1)
	for _, x := range xs {
		m = math.Max(m, x)
	}
	return m
}

// madPct is the median absolute deviation as a percentage of the median.
func madPct(xs []float64) float64 {
	med := median(xs)
	dev := make([]float64, len(xs))
	for i, x := range xs {
		dev[i] = math.Abs(x - med)
	}
	return 100 * median(dev) / med
}

func percentile(xs []float64, p float64) float64 {
	ys := append([]float64(nil), xs...)
	sort.Float64s(ys)
	if len(ys) == 0 {
		return math.NaN()
	}
	i := int(math.Ceil(p/100*float64(len(ys)))) - 1
	return ys[max(0, min(len(ys)-1, i))]
}

const bootN = 5000

// ratioMedianCI is the median of the per-round ratios num/den and a 95%
// bootstrap interval of it (rounds are resampled with replacement).
func ratioMedianCI(num, den []float64, rng *rand.Rand) (med, lo, hi float64) {
	n := len(num)
	ratios := make([]float64, n)
	for i := range num {
		ratios[i] = num[i] / den[i]
	}
	med = median(ratios)
	boots := make([]float64, bootN)
	sample := make([]float64, n)
	for b := range boots {
		for i := range sample {
			sample[i] = ratios[rng.Intn(n)]
		}
		boots[b] = median(sample)
	}
	return med, percentile(boots, 2.5), percentile(boots, 97.5)
}

// factor formats a ratio as a factor with its interval: "3.012x [2.99x, 3.03x]".
func factor(med, lo, hi float64) string {
	return fmt.Sprintf("%.3fx [%.3fx, %.3fx]", med, lo, hi)
}

type pairFlag []string

func (p *pairFlag) String() string     { return strings.Join(*p, ",") }
func (p *pairFlag) Set(s string) error { *p = append(*p, s); return nil }

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	in := fs.String("in", "", "raw data file")
	title := fs.String("title", "", "title line")
	var pairs pairFlag
	fs.Var(&pairs, "pair", "NUM/DEN: report the factor of configuration NUM over DEN (repeatable)")
	err := fs.Parse(args)
	if err != nil {
		return err
	}
	s, err := loadStudy(*in)
	if err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(1))

	// Summary of the study and of the foreign load.
	var discarded, forced, mux int
	var fp, fsb []float64
	disturbed := map[int]bool{}
	used := map[int]bool{}
	for _, round := range s.rounds {
		used[round] = true
	}
	total := 0
	for _, r := range s.all {
		if !used[r.Round] {
			continue // a round that was not completed is not used, nor counted
		}
		total++
		if r.Discarded {
			discarded++
			disturbed[r.Round] = true
			continue
		}
		fp = append(fp, float64(r.ForeignP)/1e6)
		fsb = append(fsb, float64(r.ForeignS)/1e6)
		if r.Forced {
			forced++
		}
		if r.Mux {
			mux++
		}
	}
	if *title != "" {
		fmt.Printf("### %s\n\n", *title)
	}
	cpu, sib := s.meta.CPU, s.meta.Sibling
	fmt.Printf("script `%s`, env %v, CPU %d (sibling %d), %d configurations, %d complete rounds.\n\n",
		s.meta.Study.Script, s.meta.Study.Env, cpu, sib, len(s.bins), len(s.rounds))
	fmt.Printf("Discarded runs: %d of %d (rounds with at least one: %d); forced (kept after the retry limit): %d; multiplexed counters: %d. "+
		"Foreign busy time per accepted run, pinned CPU / sibling, ms: median %.1f / %.1f, p95 %.1f / %.1f, max %.1f / %.1f "+
		"(discard above max(%.0f ms, %.1f%% of the wall time) on the pinned CPU or %.1f%% on the sibling).\n\n",
		discarded, total, len(disturbed), forced, mux,
		median(fp), median(fsb), percentile(fp, 95), percentile(fsb, 95), maxOf(fp), maxOf(fsb),
		float64(s.meta.MaxForeignNs)/1e6, 100*s.meta.FracPin, 100*s.meta.FracSib)

	data := map[string]map[string][]float64{}
	for _, m := range []metric{mWall, mCycles, mInstr, mBranches, mBrMiss, mGHz, mIPC, mStartup, mTeardown, mTotal, mTotInstr, mRSS} {
		d := map[string][]float64{}
		for _, b := range s.bins {
			d[b] = s.series(b, m)
		}
		data[m.Name] = d
	}
	wall, cyc, ins, brm := data[mWall.Name], data[mCycles.Name], data[mInstr.Name], data[mBrMiss.Name]
	ghz, ipc, su, td, tot := data[mGHz.Name], data[mIPC.Name], data[mStartup.Name], data[mTeardown.Name], data[mTotal.Name]

	fmt.Println("The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.")
	fmt.Println()
	totIns := data[mTotInstr.Name]
	fmt.Println("| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |")
	fmt.Println("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
	for _, b := range s.bins {
		fmt.Printf("| %s | %.4f | %.4f | %.2f%% | %.4f | %.4f | %.2f | %.3f | %.2f | %.1f | %.1f | %.4f | %.4f |\n", b,
			minOf(wall[b]), median(wall[b]), madPct(wall[b]), median(cyc[b]), median(ins[b]), median(brm[b]),
			median(ipc[b]), median(ghz[b]), median(su[b]), median(td[b]), median(tot[b]), median(totIns[b]))
	}
	fmt.Println()

	if len(pairs) > 0 {
		fmt.Println("Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.")
		fmt.Println()
		fmt.Println("| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |")
		fmt.Println("|---|---|---|---|---|---|")
		for _, p := range pairs {
			num, den, ok := strings.Cut(p, "/")
			if !ok || s.good[num] == nil || s.good[den] == nil {
				return fmt.Errorf("bad -pair %q", p)
			}
			cell := func(d map[string][]float64) string {
				med, lo, hi := ratioMedianCI(d[num], d[den], rng)
				return factor(med, lo, hi)
			}
			fmt.Printf("| %s/%s | %s | %s | %s | %s | %.3fx |\n", num, den,
				cell(wall), cell(cyc), cell(ins), cell(brm), minOf(wall[num])/minOf(wall[den]))
		}
		fmt.Println()
	}
	return nil
}

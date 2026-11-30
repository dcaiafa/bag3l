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
	mWall    = metric{"wall (s)", func(r *runResult) float64 { return float64(r.WallNs) / 1e9 }}
	mCycles  = metric{"cycles (G)", func(r *runResult) float64 { return float64(r.Cycles) / 1e9 }}
	mInstr   = metric{"instructions (G)", func(r *runResult) float64 { return float64(r.Instr) / 1e9 }}
	mBrMiss  = metric{"branch misses (M)", func(r *runResult) float64 { return float64(r.BrMiss) / 1e6 }}
	mGHz     = metric{"GHz", func(r *runResult) float64 { return float64(r.Cycles) / float64(r.WallNs) }}
	mRSS     = metric{"max RSS (MB)", func(r *runResult) float64 { return float64(r.MaxRSSKB) / 1024 }}
	mCPUTime = metric{"user+sys (s)", func(r *runResult) float64 { return float64(r.UserNs+r.SysNs) / 1e9 }}
)

// study is the raw data of one bench run, regrouped.
type study struct {
	meta   runMeta
	all    []*runResult
	bins   []string
	good   map[string]map[int]*runResult // bin -> round -> accepted run
	rounds []int                         // rounds in which every binary has an accepted run
	pairs  map[[2]int]int                // (cpu, sibling) -> accepted runs
}

func loadStudy(path string) (*study, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := &study{good: make(map[string]map[int]*runResult), pairs: map[[2]int]int{}}
	var cur runMeta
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
			cur = s.meta
		}
		if rec.Run != nil {
			if rec.Run.CPU == 0 && rec.Run.Sib == 0 {
				// written before the pair was recorded per run: it is the one of the study
				rec.Run.CPU, rec.Run.Sib = cur.CPU, cur.Sibling
			}
			s.all = append(s.all, rec.Run)
		}
	}
	err = sc.Err()
	if err != nil {
		return nil, err
	}
	for _, b := range s.meta.Bins {
		s.bins = append(s.bins, b.Name)
		s.good[b.Name] = make(map[int]*runResult)
	}
	for _, r := range s.all {
		if !r.Discarded {
			s.good[r.Bin][r.Round] = r
		}
	}
	for round := range s.good[s.bins[0]] {
		r := s.good[s.bins[0]][round]
		s.pairs[[2]int{r.CPU, r.Sib}]++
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

func mean(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t / float64(len(xs))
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

func pct(ratio float64) string { return fmt.Sprintf("%+.2f%%", 100*(ratio-1)) }

func ci(lo, hi float64) string {
	return fmt.Sprintf("[%+.2f%%, %+.2f%%]", 100*(lo-1), 100*(hi-1))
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

func groupBins(s *study, group string) []string {
	var bins []string
	for _, b := range s.bins {
		if strings.HasPrefix(b, group+".") {
			bins = append(bins, b)
		}
	}
	return bins
}

// layoutAvg is the mean over the layouts of stat applied to each layout's
// series, and the lowest and highest per-layout value.
func layoutAvg(data map[string][]float64, bins []string, stat func([]float64) float64) (avg, lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	t := 0.0
	for _, b := range bins {
		v := stat(data[b])
		t += v
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	return t / float64(len(bins)), lo, hi
}

// layoutRatioCI is the layout-averaged median of the bins of B over that of A,
// with a bootstrap interval over rounds.
func layoutRatioCI(data map[string][]float64, binsA, binsB []string, rng *rand.Rand) (lo, hi float64) {
	n := len(data[binsA[0]])
	boots := make([]float64, bootN)
	idx := make([]int, n)
	resample := func(bins []string) float64 {
		t := 0.0
		for _, b := range bins {
			xs := make([]float64, n)
			for i := range idx {
				xs[i] = data[b][idx[i]]
			}
			t += median(xs)
		}
		return t / float64(len(bins))
	}
	for b := range boots {
		for i := range idx {
			idx[i] = rng.Intn(n)
		}
		boots[b] = resample(binsB) / resample(binsA)
	}
	return percentile(boots, 2.5), percentile(boots, 97.5)
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	in := fs.String("in", "", "raw data file")
	ref := fs.String("ref", "", "reference binary (default: the first)")
	ga := fs.String("ga", "", "reference layout group (binaries named GROUP.*)")
	gb := fs.String("gb", "", "layout group compared with it")
	title := fs.String("title", "", "title line")
	compact := fs.Bool("compact", false, "one table per binary (wall and counters together) and the layout-averaged table")
	err := fs.Parse(args)
	if err != nil {
		return err
	}
	s, err := loadStudy(*in)
	if err != nil {
		return err
	}
	if *ref == "" {
		*ref = s.bins[0]
	}
	rng := rand.New(rand.NewSource(1))

	// Summary of the study and of the foreign load.
	var discarded, forced, mux int
	var fp, fs2 []float64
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
		fs2 = append(fs2, float64(r.ForeignS)/1e6)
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
	var pairs []string
	for pr, n := range s.pairs {
		pairs = append(pairs, fmt.Sprintf("%d+%d (%d rounds)", pr[0], pr[1], n))
	}
	sort.Strings(pairs)
	fmt.Printf("script `%s`, env %v, CPU pairs %s, %d binaries, %d complete rounds.\n\n",
		s.meta.Script, s.meta.Env, strings.Join(pairs, ", "), len(s.bins), len(s.rounds))
	fmt.Printf("Discarded runs: %d of %d (rounds with at least one: %d); forced (kept after the retry limit): %d; multiplexed counters: %d. "+
		"Foreign busy time per accepted run, pinned CPU / sibling, ms: median %.1f / %.1f, p95 %.1f / %.1f, max %.1f / %.1f "+
		"(discard above max(%.0f ms, %.1f%% of the wall time) on the pinned CPU or %.1f%% on the sibling).\n\n",
		discarded, total, len(disturbed), forced, mux,
		median(fp), median(fs2), percentile(fp, 95), percentile(fs2, 95), percentile(fp, 100), percentile(fs2, 100),
		float64(s.meta.MaxForeignNs)/1e6, 100*s.meta.FracPin, 100*s.meta.FracSib)

	data := map[string]map[string][]float64{}
	for _, m := range []metric{mWall, mCycles, mInstr, mBrMiss, mGHz, mRSS, mCPUTime} {
		d := map[string][]float64{}
		for _, b := range s.bins {
			d[b] = s.series(b, m)
		}
		data[m.Name] = d
	}
	wall, cyc, ins, brm, ghz := data[mWall.Name], data[mCycles.Name], data[mInstr.Name], data[mBrMiss.Name], data[mGHz.Name]

	var laWall float64
	if *ga != "" {
		laWall, _, _ = layoutAvg(wall, groupBins(s, *ga), median)
	}
	laCyc := 0.0
	if *ga != "" {
		laCyc, _, _ = layoutAvg(cyc, groupBins(s, *ga), median)
	}

	if *compact {
		fmt.Printf("Per binary, against `%s` (Δ: median of the per-round ratios, with a 95%% bootstrap interval for wall time)\n\n", *ref)
		fmt.Println("| binary | wall min (s) | wall median (s) | Δ wall median | 95% CI | cycles median (G) | Δ cycles | instructions (G) | Δ instr | branch misses (M) | Δ | GHz |")
		fmt.Println("|---|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|")
		for _, b := range s.bins {
			wmed, lo, hi := ratioMedianCI(wall[b], wall[*ref], rng)
			cmed, _, _ := ratioMedianCI(cyc[b], cyc[*ref], rng)
			imed, _, _ := ratioMedianCI(ins[b], ins[*ref], rng)
			bmed, _, _ := ratioMedianCI(brm[b], brm[*ref], rng)
			fmt.Printf("| %s | %.4f | %.4f | %s | %s | %.4f | %s | %.4f | %s | %.2f | %s | %.2f |\n", b,
				minOf(wall[b]), median(wall[b]), pct(wmed), ci(lo, hi),
				median(cyc[b]), pct(cmed), median(ins[b]), pct(imed), median(brm[b]), pct(bmed), median(ghz[b]))
		}
		fmt.Println()
	}
	if !*compact {
		fmt.Printf("Wall time (reference `%s`; Δ columns: ratio of medians of per-round ratios with a 95%% bootstrap interval)\n\n", *ref)
		fmt.Println("| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `" + *ga + "` layout avg |")
		fmt.Println("|---|---:|---:|---:|---:|---|---:|---:|")
		for _, b := range s.bins {
			med, lo, hi := ratioMedianCI(wall[b], wall[*ref], rng)
			vsLA := "-"
			if *ga != "" {
				vsLA = pct(median(wall[b]) / laWall)
			}
			fmt.Printf("| %s | %.4f | %.4f | %.2f%% | %s | %s | %s | %s |\n", b,
				minOf(wall[b]), median(wall[b]), madPct(wall[b]),
				pct(med), ci(lo, hi), pct(minOf(wall[b])/minOf(wall[*ref])), vsLA)
		}
		fmt.Println()

		fmt.Printf("Hardware counters, user mode (reference `%s`)\n\n", *ref)
		fmt.Println("| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `" + *ga + "` layout avg |")
		fmt.Println("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
		for _, b := range s.bins {
			cmed, _, _ := ratioMedianCI(cyc[b], cyc[*ref], rng)
			imed, _, _ := ratioMedianCI(ins[b], ins[*ref], rng)
			bmed, _, _ := ratioMedianCI(brm[b], brm[*ref], rng)
			vsLA := "-"
			if *ga != "" {
				vsLA = pct(median(cyc[b]) / laCyc)
			}
			fmt.Printf("| %s | %.4f | %s | %.4f | %s | %.4f | %s | %.2f | %s | %.3f | %s |\n", b,
				minOf(cyc[b]), pct(minOf(cyc[b])/minOf(cyc[*ref])),
				median(cyc[b]), pct(cmed),
				median(ins[b]), pct(imed),
				median(brm[b]), pct(bmed),
				median(ghz[b]), vsLA)
		}
		fmt.Println()

	}

	if *ga != "" && *gb != "" {
		binsA, binsB := groupBins(s, *ga), groupBins(s, *gb)
		if len(binsA) == 0 || len(binsB) == 0 {
			return fmt.Errorf("empty layout group")
		}
		fmt.Printf("Layout-averaged: `%s` (%d layouts) vs `%s` (%d layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.\n\n",
			*gb, len(binsB), *ga, len(binsA))
		fmt.Println("| statistic | " + *ga + " avg (range over layouts) | " + *gb + " avg (range over layouts) | Δ layout avg | 95% CI of Δ |")
		fmt.Println("|---|---:|---:|---:|---|")
		rows := []struct {
			name string
			m    metric
			stat func([]float64) float64
			ci   bool
			prec int
		}{
			{"wall median (s)", mWall, median, true, 4},
			{"wall min (s)", mWall, minOf, false, 4},
			{"cycles median (G)", mCycles, median, true, 4},
			{"cycles min (G)", mCycles, minOf, false, 4},
			{"instructions median (G)", mInstr, median, true, 4},
			{"branch misses median (M)", mBrMiss, median, true, 2},
		}
		for _, row := range rows {
			d := data[row.m.Name]
			a, alo, ahi := layoutAvg(d, binsA, row.stat)
			b, blo, bhi := layoutAvg(d, binsB, row.stat)
			cell := "-"
			if row.ci {
				lo, hi := layoutRatioCI(d, binsA, binsB, rng)
				cell = ci(lo, hi)
			}
			fmt.Printf("| %s | %.*f (%.*f to %.*f) | %.*f (%.*f to %.*f) | **%s** | %s |\n", row.name,
				row.prec, a, row.prec, alo, row.prec, ahi,
				row.prec, b, row.prec, blo, row.prec, bhi,
				pct(b/a), cell)
		}
		fmt.Println()
		if *compact {
			return nil
		}
		// Spread of each layout relative to the average of its own group.
		fmt.Println("Per-layout wall median relative to the average of its own group, and cycles median likewise:")
		fmt.Println()
		fmt.Println("| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |")
		fmt.Println("|---|---:|---:|---:|---:|")
		for _, grp := range [][]string{binsA, binsB} {
			wa, _, _ := layoutAvg(wall, grp, median)
			ca, _, _ := layoutAvg(cyc, grp, median)
			for _, b := range grp {
				fmt.Printf("| %s | %.4f | %s | %.4f | %s |\n", b,
					median(wall[b]), pct(median(wall[b])/wa), median(cyc[b]), pct(median(cyc[b])/ca))
			}
		}
		fmt.Println()
	}
	return nil
}

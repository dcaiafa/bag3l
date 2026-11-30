#!/usr/bin/env python3
"""Summarize a bench2 study of e1compile (in-process compiles) or of a CLI run.

usage: analyze_compile.py raw.jsonl ref_bin [inproc|cli]

inproc: every run's stdout (-keepout) is the TSV printed by e1compile; the
        statistics are over all the individual compiles of the accepted runs,
        plus per-round ratios against the reference binary.
cli:    one sample per run (wall, user+sys, max RSS, cycles, instructions).
"""
import json
import random
import statistics
import sys

path, ref, mode = sys.argv[1], sys.argv[2], sys.argv[3] if len(sys.argv) > 3 else "cli"
# modes: inproc (compiles in one process), cli (five tables), clibrief (one merged table)
random.seed(1)
meta, runs = None, []
for line in open(path):
    rec = json.loads(line)
    if "meta" in rec:
        meta = rec["meta"]
    else:
        runs.append(rec["run"])
good = [r for r in runs if not r.get("discarded")]
bins = [b["name"] for b in meta["bins"]]
discarded = len(runs) - len(good)
rounds = sorted({r["round"] for r in good})
by = {b: {r["round"]: r for r in good if r["bin"] == b} for b in bins}
rounds = [x for x in rounds if all(x in by[b] for b in bins)]


def pct(x):
    return "%+.2f%%" % (100 * (x - 1))


def boot_median_ratio(num, den):
    ratios = [a / b for a, b in zip(num, den)]
    med = statistics.median(ratios)
    bs = []
    n = len(ratios)
    rng = random.Random(round(sum(ratios) * 1e6))  # the interval depends on the data only, not on the call order
    for _ in range(4000):
        bs.append(statistics.median(rng.choices(ratios, k=n)))
    bs.sort()
    return med, bs[int(0.025 * len(bs))], bs[int(0.975 * len(bs)) - 1]


print("rounds %d, discarded runs %d of %d, cpu %s sibling %s" % (len(rounds), discarded, len(runs), meta["cpu"], meta["sibling"]))
print()
if mode == "inproc":
    def tsv(r):
        rows = [l.split("\t") for l in r["out"].strip().split("\n")[1:]]
        return [[int(x) for x in row] for row in rows]

    stats = {}
    for b in bins:
        comp, setup, alloc, mallocs, ngc = [], [], [], [], []
        per_round_med, per_round_min = [], []
        for x in rounds:
            rows = tsv(by[b][x])
            c = [row[2] for row in rows]
            comp += c
            setup += [row[1] for row in rows]
            alloc += [row[3] for row in rows]
            mallocs += [row[4] for row in rows]
            ngc += [row[5] for row in rows]
            per_round_med.append(statistics.median(c))
            per_round_min.append(min(c))
        stats[b] = dict(comp=comp, setup=setup, alloc=alloc, mallocs=mallocs, ngc=ngc, prm=per_round_med, prmin=per_round_min)
    print("| binary | compiles | compile min (ms) | compile median (ms) | median of per-process medians (ms) | Δ median vs ref (per-round, 95% CI) | Δ min vs ref | setup median (ms) | allocated per compile (MB) | mallocs per compile | GCs per compile (mean) |")
    print("|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|")
    for b in bins:
        s = stats[b]
        med, lo, hi = boot_median_ratio(s["prm"], stats[ref]["prm"])
        print("| %s | %d | %.3f | %.3f | %.3f | %s [%s, %s] | %s | %.3f | %.2f | %d | %.2f |" % (
            b, len(s["comp"]), min(s["comp"]) / 1e6, statistics.median(s["comp"]) / 1e6,
            statistics.median(s["prm"]) / 1e6, pct(med), pct(lo), pct(hi),
            pct(min(s["comp"]) / min(stats[ref]["comp"])),
            statistics.median(s["setup"]) / 1e6, statistics.median(s["alloc"]) / 1e6,
            statistics.median(s["mallocs"]), statistics.mean(s["ngc"])))
    print()
    print("Retired work of the whole process (the compiles of one process plus its start-up; counters of the harness):")
    print()
    print("| binary | instructions (M) | Δ vs ref (per-round, 95% CI) | cycles (M) | Δ vs ref (per-round, 95% CI) |")
    print("|---|---:|---|---:|---|")
    for b in bins:
        ins = [by[b][x]["instr"] / 1e6 for x in rounds]
        cyc = [by[b][x]["cycles"] / 1e6 for x in rounds]
        ins_ref = [by[ref][x]["instr"] / 1e6 for x in rounds]
        cyc_ref = [by[ref][x]["cycles"] / 1e6 for x in rounds]
        im, ilo, ihi = boot_median_ratio(ins, ins_ref)
        cm, clo, chi = boot_median_ratio(cyc, cyc_ref)
        print("| %s | %.1f | %s [%s, %s] | %.1f | %s [%s, %s] |" % (
            b, statistics.median(ins), pct(im), pct(ilo), pct(ihi), statistics.median(cyc), pct(cm), pct(clo), pct(chi)))
elif mode in ("clibrief", "clibrief-nors"):
    def col(b, f):
        return [f(by[b][x]) for x in rounds]

    norss = mode == "clibrief-nors"
    cols = [
        ("wall", lambda r: r["wall_ns"] / 1e6, "%.3f"),
        ("user+sys", lambda r: (r["user_ns"] + r["sys_ns"]) / 1e6, "%.3f"),
        ("RSS", lambda r: r["maxrss_kb"] / 1024, "%.2f"),
        ("instr", lambda r: r["instr"] / 1e6, "%.3f" if statistics.median(by[ref][x]["instr"] / 1e6 for x in rounds) < 10 else "%.1f"),
    ]
    if norss:
        cols = [c for c in cols if c[0] != "RSS"]
    head = ["binary", "wall min (ms)", "wall median (ms)", "Δ wall median (per-round, 95% CI)", "user+sys median (ms)", "Δ"]
    if not norss:
        head += ["peak RSS median (MB)", "Δ (per-round)"]
    head += ["instructions median (M)", "Δ"]
    print("| " + " | ".join(head) + " |")
    print("|" + "---|" * len(head))
    for b in bins:
        cells = []
        v = col(b, cols[0][1])
        rv = col(ref, cols[0][1])
        med, lo, hi = boot_median_ratio(v, rv)
        cells += ["%.3f" % min(v), "%.3f" % statistics.median(v), "%s [%s, %s]" % (pct(med), pct(lo), pct(hi))]
        for name, f, fmt in cols[1:]:
            v = col(b, f)
            rv = col(ref, f)
            med, _, _ = boot_median_ratio(v, rv)
            cells += [fmt % statistics.median(v), pct(med)]
        print("| %s | %s |" % (b, " | ".join(cells)))
else:
    def col(b, f):
        return [f(by[b][x]) for x in rounds]

    metrics = [
        ("wall (ms)", lambda r: r["wall_ns"] / 1e6),
        ("user+sys (ms)", lambda r: (r["user_ns"] + r["sys_ns"]) / 1e6),
        ("max RSS (MB)", lambda r: r["maxrss_kb"] / 1024),
        ("instructions (M)", lambda r: r["instr"] / 1e6),
        ("cycles (M)", lambda r: r["cycles"] / 1e6),
    ]
    for name, f in metrics:
        print("**%s**" % name)
        print()
        print("| binary | min | median | max | Δ median vs ref (per-round, 95% CI) | Δ min vs ref |")
        print("|---|---:|---:|---:|---|---:|")
        for b in bins:
            v = col(b, f)
            ref_v = col(ref, f)
            med, lo, hi = boot_median_ratio(v, ref_v)
            print("| %s | %.3f | %.3f | %.3f | %s [%s, %s] | %s |" % (
                b, min(v), statistics.median(v), max(v), pct(med), pct(lo), pct(hi), pct(min(v) / min(ref_v))))
        print()

#!/usr/bin/env python3
"""Headline tables from the raw data of the runtime studies (results/*.jsonl).

usage: summarize.py name [name...]

For every study: layout-averaged baseline and current (mean over the four
layouts of the per-layout median / min), the change with a 95% bootstrap
interval (rounds resampled), the same for cycles and retired instructions, the
A/A control (copy of the baseline against baseline layout L0) and the
baseline-with-go-1.26 control, the spread over layouts, and the discard counts.
"""
import json
import os
import random
import statistics
import sys

S = os.environ["S"] + "/results/"
random.seed(7)


def load(name):
    meta, runs = None, []
    for line in open(S + name + ".jsonl"):
        rec = json.loads(line)
        if "meta" in rec:
            meta = rec["meta"]
        else:
            runs.append(rec["run"])
    good = [r for r in runs if not r.get("discarded")]
    bins = [b["name"] for b in meta["bins"]]
    by = {b: {r["round"]: r for r in good if r["bin"] == b} for b in bins}
    rounds = [x for x in sorted({r["round"] for r in good}) if all(x in by[b] for b in bins)]
    disturbed = {r["round"] for r in runs if r.get("discarded")}
    return meta, runs, by, bins, rounds, disturbed


METRICS = {
    "wall": lambda r: r["wall_ns"] / 1e9,
    "cycles": lambda r: r["cycles"] / 1e9,
    "instr": lambda r: r["instr"] / 1e9,
    "brmiss": lambda r: r["brmiss"] / 1e6,
}


def series(by, rounds, b, m):
    return [METRICS[m](by[b][x]) for x in rounds]


def la(vals, bins, stat):
    return statistics.mean(stat(vals[b]) for b in bins)


def la_ci(vals, binsA, binsB, n):
    out = []
    for _ in range(3000):
        idx = [random.randrange(n) for _ in range(n)]
        a = statistics.mean(statistics.median(vals[b][i] for i in idx) for b in binsA)
        c = statistics.mean(statistics.median(vals[b][i] for i in idx) for b in binsB)
        out.append(c / a)
    out.sort()
    return out[int(0.025 * len(out))], out[int(0.975 * len(out)) - 1]


def pct(x):
    return "%+.2f%%" % (100 * (x - 1))


NAMES = {"fib": "fib", "loops": "loops, default GC", "loops-gogcoff": "loops, GOGC=off",
         "natcall": "natcall, default GC", "natcall-gogcoff": "natcall, GOGC=off",
         "gen": "gen, default GC", "gen-gogcoff": "gen, GOGC=off"}


def main():
    h1 = ["script", "baseline wall median / min (s)", "current wall median / min (s)",
          "Δ wall median (95% CI)", "Δ wall min", "worst current layout vs best baseline layout", "2% bar"]
    h2 = ["script", "Δ cycles median", "Δ retired instructions", "A/A copy: wall (cycles)",
          "go 1.26 control: wall (cycles)", "layout spread, wall median: baseline / current",
          "rounds", "discarded runs (rounds with one), forced"]
    rows1, rows2 = [], []
    for name in sys.argv[1:]:
        meta, runs, by, bins, rounds, disturbed = load(name)
        baseL = [b for b in bins if b.startswith("base.")]
        curL = [b for b in bins if b.startswith("cur.")]
        vals = {m: {b: series(by, rounds, b, m) for b in bins} for m in METRICS}
        wa_med, wa_min = la(vals["wall"], baseL, statistics.median), la(vals["wall"], baseL, min)
        wc_med, wc_min = la(vals["wall"], curL, statistics.median), la(vals["wall"], curL, min)
        lo, hi = la_ci(vals["wall"], baseL, curL, len(rounds))
        cyc = la(vals["cycles"], curL, statistics.median) / la(vals["cycles"], baseL, statistics.median)
        ins = la(vals["instr"], curL, statistics.median) / la(vals["instr"], baseL, statistics.median)

        def vs0(b, m):
            return statistics.median(vals[m][b]) / statistics.median(vals[m]["base.L0"])

        def spread(group):
            v = [statistics.median(vals["wall"][b]) for b in group]
            return "%.2f%%" % (100 * (max(v) / min(v) - 1))

        # counts over the complete rounds only
        used = set(rounds)
        mine = [r for r in runs if r["round"] in used]
        discarded = sum(1 for r in mine if r.get("discarded"))
        hit = len({r["round"] for r in mine if r.get("discarded") or r.get("forced")})
        forced = sum(1 for r in mine if r.get("forced") and not r.get("discarded"))
        worst = max(statistics.median(vals["wall"][b]) for b in curL) / min(statistics.median(vals["wall"][b]) for b in baseL)
        verdict = "met" if hi <= 1.02 else ("met on the estimate" if wc_med / wa_med <= 1.02 else "NOT MET")
        rows1.append([NAMES.get(name, name), "%.4f / %.4f" % (wa_med, wa_min), "%.4f / %.4f" % (wc_med, wc_min),
                      "**%s** [%s, %s]" % (pct(wc_med / wa_med), pct(lo), pct(hi)), pct(wc_min / wa_min), pct(worst), verdict])
        rows2.append([NAMES.get(name, name), pct(cyc), pct(ins),
                      "%s (%s)" % (pct(vs0("copy", "wall")), pct(vs0("copy", "cycles"))),
                      "%s (%s)" % (pct(vs0("ctl126", "wall")), pct(vs0("ctl126", "cycles"))),
                      "%s / %s" % (spread(baseL), spread(curL)),
                      str(len(rounds)), "%d (%d), %d" % (discarded, hit, forced)])
    for h, rows in ((h1, rows1), (h2, rows2)):
        print("| " + " | ".join(h) + " |")
        print("|" + "---|" * len(h))
        for r in rows:
            print("| " + " | ".join(r) + " |")
        print()


main()

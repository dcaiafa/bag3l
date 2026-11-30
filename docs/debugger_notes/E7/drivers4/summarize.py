#!/usr/bin/env python3
"""summarize.py [--rows] STUDY...: the summary table of the report, from results/STUDY.report.md (what `bench report`
wrote). --rows prints the rows only (the report writes its own header)."""
import os, re, sys

W = os.environ["W"]

def parse(study):
    text = open("%s/results/%s.report.md" % (W, study)).read()
    cfg = {}
    for m in re.finditer(r"^\| (a|b|c|d|a2|b2|c2|d2) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+)% \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \| ([\d.]+) \|$", text, re.M):
        k = m.group(1)
        cfg[k] = dict(wmin=float(m.group(2)), wmed=float(m.group(3)), mad=float(m.group(4)), cyc=float(m.group(5)),
                      ins=float(m.group(6)), brm=float(m.group(7)), ipc=float(m.group(8)), ghz=float(m.group(9)))
    pairs = {}
    for m in re.finditer(r"^\| (\w+/\w+) \| (\S+) \[(\S+), (\S+)\] \| (\S+) \[\S+, \S+\] \| (\S+) \[\S+, \S+\] \| (\S+) \[\S+, \S+\] \| (\S+) \|$", text, re.M):
        f = lambda s: float(s.rstrip("x"))
        pairs[m.group(1)] = dict(wall=f(m.group(2)), lo=f(m.group(3)), hi=f(m.group(4)), cyc=f(m.group(5)), ins=f(m.group(6)), brm=f(m.group(7)), wmin=f(m.group(8)))
    d = re.search(r"Discarded runs: (\d+) of (\d+) \(rounds with at least one: (\d+)\); forced .*?: (\d+);", text)
    rounds = re.search(r"(\d+) complete rounds", text)
    return cfg, pairs, d.groups(), rounds.group(1)

rows_only = sys.argv[1] == "--rows"
studies = sys.argv[2:] if rows_only else sys.argv[1:]
names = {"loops": "loops, default GC", "loops-gogcoff": "loops, GOGC=off"}
if not rows_only:
  print("| script | rounds | b wall (s) | c wall (s) | c/b wall (95% CI) | c/b cycles | c/b instructions | c/b branch misses | b/a wall | A/A wall: a2/a, b2/b, c2/c | discarded |")
  print("|---|---:|---:|---:|---|---:|---:|---:|---:|---|---:|")
for study in studies:
    cfg, pairs, disc, rounds = parse(study)
    cb, ba = pairs["c/b"], pairs["b/a"]
    aa = ", ".join("%.3f" % pairs[k]["wall"] for k in ("a2/a", "b2/b", "c2/c"))
    print("| %s | %s | %.4f | %.4f | **%.2fx** [%.2fx, %.2fx] | %.2fx | %.2fx | %.2fx | %.3fx | %s | %s of %s |" % (
        names.get(study, study), rounds, cfg["b"]["wmed"], cfg["c"]["wmed"], cb["wall"], cb["lo"], cb["hi"], cb["cyc"], cb["ins"], cb["brm"], ba["wall"], aa, disc[0], disc[1]))

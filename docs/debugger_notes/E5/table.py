#!/usr/bin/env python3
"""table.py RESULTS.TSV [MORE.TSV ...]: the table of E5.md from the results of the driver.

For each row of rows.txt (SECTION | row | check ids), it prints a Markdown line with the verdict of
the row, the result in each configuration (ok, FAIL, -: the check did not run there), and the
evidence of the first failure. A row is

  works       every check of it passed in every configuration where it ran
  broken      a check of it failed in every configuration where it ran
  unreliable  a check of it failed in some configurations and passed in others
  not run     none of its checks ran

A row of rows.txt whose third field starts with "=" has a fixed verdict that no check can give
("= untestable: why", "= not run: why"); it is printed as it stands. A check id listed in KNOWN is
marked "known" in the evidence: it is an open item that the notes of the plan already record.

Run it as `python3 -I table.py out/results.tsv`.
"""
import collections
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))


def load(paths):
    res = collections.defaultdict(dict)  # id -> config -> (status, evidence)
    cfgs = []
    for p in paths:
        with open(p, encoding="utf-8") as f:
            for line in f:
                parts = line.rstrip("\n").split("\t", 3)
                if len(parts) < 4:
                    continue
                cfg, cid, st, ev = parts
                if cfg not in cfgs:
                    cfgs.append(cfg)
                res[cid][cfg] = (st, ev)
    return res, cfgs


KNOWN = {
    "S-gf": "known: T8.2 (gf flashes \"open a file: not implemented yet\")",
    "S-gd": "known: T8.2 (gd flashes \"go to definition: not implemented yet\")",
}


def rows():
    with open(os.path.join(HERE, "rows.txt"), encoding="utf-8") as f:
        for line in f:
            if not line.strip() or line.startswith("#"):
                continue
            sec, label, ids = [x.strip() for x in line.split("|", 2)]
            yield sec, label, ids


def verdict(res, cfgs, ids):
    per_cfg = {}
    fails = []
    broken = unreliable = ran = False
    for cid in ids:
        by = res.get(cid, {})
        sts = [by[c][0] for c in cfgs if c in by]
        if not sts:
            continue
        ran = True
        nf = sts.count("FAIL")
        if nf:
            fails.append((cid, [c for c in cfgs if c in by and by[c][0] == "FAIL"]))
            if nf == len(sts):
                broken = True
            else:
                unreliable = True
        for c in cfgs:
            if c in by:
                st = by[c][0]
                prev = per_cfg.get(c, "PASS")
                per_cfg[c] = "FAIL" if (st == "FAIL" or prev == "FAIL") else "PASS"
    if not ran:
        return "not run", per_cfg, fails
    return ("broken" if broken else "unreliable" if unreliable else "works"), per_cfg, fails


SECTIONS = {
    "G": "Global keys (16.3)",
    "N": "Navigation keys (16.3)",
    "P": "Pane-specific keys (16.3)",
    "M": "Mouse (16.3)",
    "I": "Input model and the rules that resolve overlaps (16.3)",
    "D": "Details fixed by the implementation (16.3)",
    "T": "Terminals and multiplexers (S6 7.3): through a real tmux client, and what cannot be tested here",
    "B": "Behavior requirements (16.4)",
    "L": "Layout and panes (16.1, 16.2)",
}


def pairs(cfgs):
    """Groups the configurations by size (or client): [(label, off config, on config)]."""
    groups = []
    for c in cfgs:
        label = c.split("-ek-")[0].replace("realclient-", "client ")
        for g in groups:
            if g[0] == label:
                break
        else:
            g = [label, None, None]
            groups.append(g)
        g[1 if c.endswith("-ek-off") else 2] = c
    return groups


def main():
    res, cfgs = load(sys.argv[1:])
    groups = pairs(cfgs)
    head = "| Row | Result | " + " | ".join(g[0] + " (ek off/on)" for g in groups) + " | Evidence |"
    print(head)
    print("| --- | --- | " + " | ".join("---" for _ in groups) + " | --- |")
    sec = None
    for s, label, ids in rows():
        if s != sec:
            sec = s
            print("| **%s** | | %s | |" % (SECTIONS[s], " | ".join("" for _ in groups)))
        if ids.startswith("="):
            v, _, why = ids[1:].partition(":")
            print("| %s | %s | %s | %s |" % (label, v.strip(), " | ".join("-" for _ in groups), why.strip()))
            continue
        ids = ids.split()
        v, per_cfg, fails = verdict(res, cfgs, ids)

        def cell(c):
            if c is None:
                return "-"
            st = per_cfg.get(c)
            return "-" if st is None else "ok" if st == "PASS" else "FAIL"

        cells = ["%s/%s" % (cell(g[1]), cell(g[2])) for g in groups]
        ev = ""
        if fails:
            cid, cs = fails[0]
            ev = "%s: %s" % (cid, res[cid][cs[0]][1].replace("|", "\\|"))
            if len(fails) > 1:
                ev += " (+ " + ", ".join(f[0] for f in fails[1:]) + ")"
            notes = [KNOWN[f[0]] for f in fails if f[0] in KNOWN]
            if notes:
                ev += "; " + "; ".join(notes)
        print("| %s | %s | %s | %s |" % (label, v, " | ".join(cells), ev))


if __name__ == "__main__":
    main()

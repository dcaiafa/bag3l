#!/usr/bin/env python3
"""Checks the coverage map of E7 (map.tsv): that every test it names exists, and with --run that each
one runs and passes (a test that skips is reported).

usage (from the repository root):  check.py docs/debugger_notes/E7/coverage/map.tsv [--run]
"""
import collections
import os
import re
import subprocess
import sys


def declared(directory):
    names = set()
    try:
        files = os.listdir(directory)
    except OSError:
        return names
    for f in files:
        if f.endswith("_test.go"):
            for line in open(os.path.join(directory, f), errors="replace"):
                m = re.match(r"^func ((?:Test|Fuzz)\w*)\(", line)
                if m:
                    names.add(m.group(1))
    return names


def main():
    rows = []
    for line in open(sys.argv[1]):
        if line.startswith("#") or not line.strip():
            continue
        f = line.rstrip("\n").split("\t")
        rows.append(f + [""] * (5 - len(f)))
    cited = collections.defaultdict(set)
    missing = []
    cache = {}
    for rid, item, status, tests, note in rows:
        for t in tests.split():
            d, name = t.rsplit(".", 1)
            if d not in cache:
                cache[d] = declared(d)
            if name in cache[d]:
                cited[d].add(name)
            else:
                missing.append("%s: %s" % (rid, t))
    n = sum(len(v) for v in cited.values())
    print("%d rows, %d distinct tests cited in %d packages, %d cited names that do not exist" % (len(rows), n, len(cited), len(missing)))
    for m in missing:
        print("MISSING", m)
    st = collections.Counter(r[2] for r in rows)
    print("status:", dict(st))
    bad = 0
    if "--run" in sys.argv:
        for d in sorted(cited):
            regex = "^(" + "|".join(sorted(cited[d])) + ")$"
            out = subprocess.run(["go", "test", "-count=1", "-v", "-run", regex, "./" + d], capture_output=True, text=True).stdout
            res = {}
            for line in out.splitlines():
                m = re.match(r"^--- (PASS|FAIL|SKIP): (\w+)", line)
                if m:
                    res[m.group(2)] = m.group(1)
            notpass = sorted(t for t in cited[d] if res.get(t) != "PASS")
            print("%-45s %3d run, %3d PASS%s" % (d, len(cited[d]), sum(res.get(t) == "PASS" for t in cited[d]),
                  ("; not PASS: " + ", ".join("%s=%s" % (t, res.get(t, "not run")) for t in notpass)) if notpass else ""))
            bad += len(notpass)
    sys.exit(1 if missing or bad else 0)


main()

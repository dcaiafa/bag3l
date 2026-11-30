#!/usr/bin/env python3
"""flakes_table.py SUITE_REPEAT.txt FLAKES_SUMMARY.txt: the table of the tests that failed in the repeated
full suite, with how often each fails on its own and with several copies of itself running."""
import re
import sys

suite = {}
runs = 0
for line in open(sys.argv[1]):
    m = re.match(r"package runs: (\d+)", line)
    if m:
        runs = int(m.group(1))
    m = re.match(r"\s*(\d+) --- FAIL: (\w+)", line)
    if m:
        suite[m.group(2)] = int(m.group(1))
alone, four = {}, {}
for line in open(sys.argv[2]):
    m = re.match(r"(\w+) \(([^,)]+)(?:, tags (\w+))?\)\s+(\d+) runs x (\d+) copies:\s+(\d+) failures", line)
    if not m:
        continue
    test, pkg, tags, n, copies, f = m.group(1), m.group(2), m.group(3), int(m.group(4)), int(m.group(5)), int(m.group(6))
    d = alone if copies == 1 else four
    key = test
    cur = d.get(key, [0, 0])
    d[key] = [cur[0] + f, cur[1] + n * copies]
print("| test | in the repeated suite (%d package runs) | alone (plain and with the tag) | with 4 to 8 copies of it at once |" % runs)
print("|---|---:|---:|---:|")
for test in ("TestRealSession", "TestRestartAfterTheProgramExited", "TestLaunchCtrlCPausesAndSignal"):
    a, f4 = alone.get(test), four.get(test)
    print("| `%s` | %d | %s | %s |" % (test, suite.get(test, 0),
          "%d of %d" % tuple(a) if a else "-", "%d of %d" % tuple(f4) if f4 else "-"))

#!/usr/bin/env python3
"""diag_gc.py CPU SCRIPT BIN [BIN...]: what the collector does to SCRIPT in each binary, from
GODEBUG=gctrace=1, with the process pinned to one CPU (taskset) as the studies of E1's method are.
Per binary: the collections, the concurrent mark time (the part of the run in which the write barrier
is on and the mutator assists), the heap after each collection and the heap goal, and the run time.
usage: S=... python3 -I diag_gc.py 15 $S/scripts/loops.b3 $S/bin/bag3l-baseline $S/bin/bag3l-current
"""
import os
import re
import statistics
import subprocess
import sys
import time

cpu, script = sys.argv[1], sys.argv[2]
rx = re.compile(r"^gc (\d+) @([\d.]+)s (\d+)%: ([\d.]+)\+([\d.]+)\+([\d.]+) ms clock, [^,]*, (\d+)->(\d+)->(\d+) MB, (\d+) MB goal, (\d+) MB stacks, (\d+) MB globals, (\d+) P")
for b in sys.argv[3:]:
    env = dict(os.environ, GODEBUG="gctrace=1")
    t0 = time.time()
    p = subprocess.run(["taskset", "-c", cpu, b, script], env=env, capture_output=True, text=True)
    wall = time.time() - t0
    gcs = [rx.match(l) for l in p.stderr.splitlines()]
    gcs = [m for m in gcs if m]
    if not gcs:
        print("%-28s no gc lines: %r" % (os.path.basename(b), p.stderr[:200]))
        continue
    mark = [float(m.group(5)) for m in gcs]
    live = [int(m.group(9)) for m in gcs]
    goal = [int(m.group(10)) for m in gcs]
    heap = [int(m.group(7)) for m in gcs]
    print("%-28s wall %.2f s, %3d GCs, mark wall total %.0f ms (%.0f%% of the run), median mark %.1f ms, "
          "heap at start of GC median %d MB, after GC median %d MB (max %d), goal median %d MB, globals %s MB, stacks %s MB"
          % (os.path.basename(b), wall, len(gcs), sum(mark), 100 * sum(mark) / 1000 / wall, statistics.median(mark),
             statistics.median(heap), statistics.median(live), max(live), statistics.median(goal), gcs[-1].group(12), gcs[-1].group(11)))

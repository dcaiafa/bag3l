#!/usr/bin/env python3
"""quietpair.py [SECONDS]: print "cpu=X sib=Y hcpu=Z": the quietest pair of hyperthreads over a few
seconds, and a CPU of the next quietest pair for the harness itself."""
import sys, time

def busy():
    t = {}
    for line in open("/proc/schedstat"):
        if line.startswith("cpu"):
            f = line.split()
            t[int(f[0][3:])] = int(f[7])
    return t

secs = float(sys.argv[1]) if len(sys.argv) > 1 else 5
a = busy(); time.sleep(secs); b = busy()
pairs = set()
for cpu in a:
    sibs = open("/sys/devices/system/cpu/cpu%d/topology/thread_siblings_list" % cpu).read().strip().split(",")
    pairs.add(tuple(sorted(int(x) for x in sibs)))
rows = sorted((sum(b[c] - a[c] for c in p) / (secs * 1e9 * len(p)), p) for p in pairs)
print("cpu=%d sib=%d hcpu=%d" % (rows[0][1][0], rows[0][1][1], rows[1][1][0]))

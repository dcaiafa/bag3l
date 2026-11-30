#!/usr/bin/env python3
"""Sample the busy time of every CPU for a few seconds and print the quietest
hyperthread pair as "<cpu> <sibling>" (the CPU with less activity first)."""
import sys, time
def rd():
    d = {}
    for l in open('/proc/schedstat'):
        if l.startswith('cpu'):
            f = l.split()
            d[int(f[0][3:])] = int(f[7])
    return d
def sib(c):
    for x in open('/sys/devices/system/cpu/cpu%d/topology/thread_siblings_list' % c).read().strip().split(','):
        if int(x) != c:
            return int(x)
secs = float(sys.argv[1]) if len(sys.argv) > 1 else 5
a = rd(); time.sleep(secs); b = rd()
busy = {c: (b[c] - a[c]) / 1e6 for c in a}
best = None
for c in sorted(busy):
    s = sib(c)
    if c < s:
        tot = busy[c] + busy[s]
        if best is None or tot < best[0]:
            best = (tot, c, s)
tot, c, s = best
if busy[s] < busy[c]:
    c, s = s, c
print(c, s)
print("busy ms over %.0fs: " % secs + " ".join("%d:%.0f" % (k, v) for k, v in sorted(busy.items())), file=sys.stderr)

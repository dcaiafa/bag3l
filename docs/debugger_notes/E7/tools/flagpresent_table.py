#!/usr/bin/env python3
"""flagpresent_table.py DIR: the table of "flag present" results of E7 (E4's harness) from the reports in
DIR ($S/w4/results/*.report.md), with what E4 measured (E4.md section 1 and 3.5) next to them."""
import re
import sys

E4 = {  # study -> (b/a wall as E4 printed it, source)
    "fib": "0.999x [0.997x, 1.003x]",
    "stores": "1.001x [0.998x, 1.003x]",
    "loops": "1.317x [1.310x, 1.322x]",
    "loops-gogcoff": "1.002x [1.000x, 1.004x]",
    "unpinned": "1.029x [1.023x, 1.040x]",
}
NAMES = {"fib": "fib (calls, no allocation)", "stores": "stores (stores, no allocation)", "loops": "loops, default collector, 1 CPU",
         "loops-gogcoff": "loops, GOGC=off, 1 CPU", "unpinned": "loops, default collector, all 16 CPUs"}


def row(text, name):
    m = re.search(r"^\| %s \| (\S+ \[\S+, \S+\]) \| (\S+ \[\S+, \S+\]) \| (\S+ \[\S+, \S+\]) \| (\S+ \[\S+, \S+\]) \| (\S+) \|$" % re.escape(name), text, re.M)
    return m.groups() if m else None


print("| study | E4: b/a wall | E7: b/a wall | E7: b/a cycles | E7: b/a instructions | E7: a/abase wall (no debugger, current against baseline binary) | E7: b/abase wall (attached against baseline) | A/A: a2/a, b2/b wall |")
print("|---|---|---|---|---|---|---|---|")
for study in ("fib", "stores", "loops", "loops-gogcoff", "unpinned"):
    t = open("%s/%s.report.md" % (sys.argv[1], study)).read()
    ba, aab, bab, a2, b2 = row(t, "b/a"), row(t, "a/abase"), row(t, "b/abase"), row(t, "a2/a"), row(t, "b2/b")
    print("| %s | %s | **%s** | %s | %s | %s | %s | %s, %s |" % (
        NAMES[study], E4[study], ba[0], ba[1].split(" ")[0], ba[2].split(" ")[0],
        aab[0] if aab else "-", bab[0] if bab else "-", a2[0].split(" ")[0], b2[0].split(" ")[0]))

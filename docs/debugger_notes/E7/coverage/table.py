#!/usr/bin/env python3
"""table.py MAP.tsv: the coverage map as a Markdown table (what E7.md part D prints).
The tests of a row are grouped by directory: `dir`: TestA, TestB."""
import collections
import sys

print("| id | item | status | tests | note |")
print("|---|---|---|---|---|")
for line in open(sys.argv[1]):
    if line.startswith("#") or not line.strip():
        continue
    f = line.rstrip("\n").split("\t")
    f += [""] * (5 - len(f))
    rid, item, status, tests, note = f
    by = collections.OrderedDict()
    for t in tests.split():
        d, name = t.rsplit(".", 1)
        by.setdefault(d, []).append(name)
    cell = "; ".join("`%s`: %s" % (d, ", ".join(ns)) for d, ns in by.items())
    mark = {"covered": "covered", "partial": "**partial**", "gap": "**GAP**"}[status]
    print("| %s | %s | %s | %s | %s |" % (rid, item.replace("|", "/"), mark, cell, note.replace("|", "/")))

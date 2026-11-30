#!/usr/bin/env python3
"""Extract the code blocks of the appendices of an evaluation report.

usage: extract_appendix.py REPORT.md FIRST_LINE OUTDIR

A block is a line that holds a back-quoted file name (and perhaps a remark)
and ends with a colon, followed by a fenced block. Every block is written to
OUTDIR/<name>, where <name> is the back-quoted text up to the first space;
the two blocks that share a name in E1 (zz_e1stats.go for the baseline and for
the current tree) get the suffix .base / .cur. The directory part of a name
(cmd/e1compile/main.go) is kept. Prints one line per file.
"""
import os
import re
import sys


def main():
    path, first, outdir = sys.argv[1], int(sys.argv[2]), sys.argv[3]
    lines = open(path).read().split("\n")
    i = first - 1
    while i < len(lines):
        m = re.match(r"^`([^`]+)`(.*):\s*$", lines[i]) or re.match(r"^`([^`]+)`:?\s*$", lines[i])
        if not m:
            i += 1
            continue
        j = i + 1
        while j < len(lines) and lines[j].strip() == "" and j < i + 3:
            j += 1
        fm = re.match(r"^(`{3,})(\w*)\s*$", lines[j]) if j < len(lines) else None
        if not fm:
            i += 1
            continue
        fence = fm.group(1)
        k = j + 1
        while lines[k].strip() != fence:
            k += 1
        text = m.group(1)
        name = text.split(" ")[0]
        if "in the baseline tree" in text:
            name += ".base"
        elif "in the current tree" in text:
            name += ".cur"
        dest = os.path.join(outdir, name)
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        with open(dest, "w") as f:
            f.write("\n".join(lines[j + 1:k]) + "\n")
        print("%-50s lines %d-%d" % (name, j + 2, k))
        i = k + 1


main()

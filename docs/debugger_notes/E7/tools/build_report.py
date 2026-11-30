#!/usr/bin/env python3
"""build_report.py TEMPLATE > REPORT: fills a report template with the files the runs wrote, so that no
table of the report is copied by hand.

  @@include PATH@@                    the whole file (PATH relative to the directory of the results)
  @@include PATH :: FROM :: TO@@      the lines from the first one that matches the regex FROM up to, not
                                      including, the next one that matches TO (or the end of the file)
  @@run COMMAND@@                     the standard output of a command (run from the repository root)
  @@indent N@@ ... @@end@@            not supported: use fenced blocks in the template

PATH may be `S:name` (the scratch results directory $S/results/name) or `E7:name` (docs/debugger_notes/E7/name).
"""
import os
import re
import subprocess
import sys

ROOT = os.getcwd()
E7 = os.path.join(ROOT, "docs/debugger_notes/E7")
S = os.environ.get("S", "")


def resolve(p):
    if p.startswith("S:"):
        return os.path.join(S, "results", p[2:])
    if p.startswith("W4:"):
        return os.path.join(S, "w4", "results", p[3:])
    if p.startswith("E7:"):
        return os.path.join(E7, p[3:])
    return os.path.join(ROOT, p)


def include(args):
    parts = [x.strip() for x in args.split(" :: ")]
    path = resolve(parts[0])
    text = open(path).read().split("\n")
    if len(parts) == 1:
        return "\n".join(text).rstrip("\n")
    start = parts[1]
    end = parts[2] if len(parts) > 2 else None
    out, on = [], False
    for line in text:
        if not on and re.search(start, line):
            on = True
        elif on and end and re.search(end, line):
            break
        if on:
            out.append(line)
    if not out:
        raise SystemExit("no line of %s matches %s" % (path, start))
    return "\n".join(out).rstrip("\n")


def run(cmd):
    return subprocess.run(cmd, shell=True, capture_output=True, text=True, check=True, cwd=ROOT).stdout.rstrip("\n")


def main():
    text = open(sys.argv[1]).read()

    def sub(m):
        kind, args = m.group(1), m.group(2)
        return include(args) if kind == "include" else run(args)

    sys.stdout.write(re.sub(r"@@(include|run) (.*?)@@", sub, text))


main()

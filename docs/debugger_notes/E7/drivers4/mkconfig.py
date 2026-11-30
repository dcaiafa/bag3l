#!/usr/bin/env python3
"""Write the study file of one script to the standard output.

  mkconfig.py --script SCRIPT.b3 --result RESULT --bin BIN [--env K=V]... [--configs LIST] [--extra NAME=BIN]...

Configurations (a b c d, and a copy of each with the suffix 2, which is the same command line
run with a byte-identical copy of the binary, the A/A control):
  a  BIN SCRIPT                                              no debugger
  b  BIN debug --no-tui --exec 'next' SCRIPT                 attached, free running
  c  BIN debug --no-tui --exec 'next; watch watched' SCRIPT  the same with one watchpoint, on a global
  d  BIN debug --no-tui --exec 'break N; continue; watch w' SCRIPT
                                                             one watchpoint on a local of the running frame
  e2 e4  as c with 2 or 4 watchpoints, on the globals watched, watched2, watched3 and watched4
The script prints "go" as the first statement of main (line N), and its result as the last.
The window of a starts at the line go and ends at the result. The window of b, c and d starts when
the harness sees the stop of `next` (b), or the notice of `watch` (c, d), and writes `continue` to
the debugger's standard input; it ends at "Program exited with code 0".

--configs picks the configurations and their order (default: a,b,c,a2,b2,c2). --extra NAME=BIN adds
a configuration NAME that runs like c, or like d if NAME starts with d, with another binary.
"""
import argparse, json, sys

ap = argparse.ArgumentParser()
ap.add_argument("--script", required=True)
ap.add_argument("--result", required=True)
ap.add_argument("--bin", required=True)
ap.add_argument("--copy", help="the byte-identical copy of the binary (default: BIN.copy)")
ap.add_argument("--env", action="append", default=[])
ap.add_argument("--configs", default="a,b,c,a2,b2,c2")
ap.add_argument("--extra", action="append", default=[])
ap.add_argument("--steps", type=int, default=1, help="how many statements `next` steps from the entry to reach main (more than 1 when the program has several package-level variables)")
opt = ap.parse_args()
copy = opt.copy or opt.bin + ".copy"

def go_line(script):
    for n, line in enumerate(open(script), 1):
        if line.strip() == 'print("go")':
            return n
    raise SystemExit("no print(\"go\") in " + script)

exited = r"^Program exited with code 0$"
notice = r"^While a watchpoint is enabled"

NEXT = "next" if opt.steps == 1 else "next %d" % opt.steps

def make(name, path):
    kind = name[0]
    if kind == "a":
        return dict(name=name, path=path, args=[opt.script], ready=r"^go$", send="", until="^" + opt.result + "$")
    if kind == "b":
        return dict(name=name, path=path, args=["debug", "--no-tui", "--exec", NEXT, opt.script],
                    ready=r"^Step, main \(\)", send="continue\n", until=exited)
    if kind == "c":
        return dict(name=name, path=path, args=["debug", "--no-tui", "--exec", NEXT + "; watch watched", opt.script],
                    ready=notice, send="continue\n", until=exited)
    if kind == "d":
        n = go_line(opt.script)
        return dict(name=name, path=path, args=["debug", "--no-tui", "--exec", "break %d; continue; watch w" % n, opt.script],
                    ready=notice, send="continue\n", until=exited)
    if kind == "e":
        # e2, e4: that many watchpoints, on the globals watched, watched2, watched3, watched4 (stores4.b3)
        n = int(name[1:].rstrip("x") or "1")
        names = ["watched"] + ["watched%d" % i for i in range(2, n + 1)]
        cmds = NEXT + "; " + "; ".join("watch " + v for v in names)
        return dict(name=name, path=path, args=["debug", "--no-tui", "--exec", cmds, opt.script],
                    ready=r"^Watchpoint %d: %s " % (n, names[-1]), send="continue\n", until=exited)
    raise SystemExit("unknown configuration " + name)

extra = dict(e.split("=", 1) for e in opt.extra)
configs = []
for name in opt.configs.split(","):
    if name in extra:
        configs.append(make(name, extra[name]))
    else:
        configs.append(make(name, copy if name.endswith("2") else opt.bin))
study = {"script": opt.script.rsplit("/", 1)[-1], "expect": opt.result, "env": opt.env, "configs": configs}
json.dump(study, sys.stdout, indent=1)
print()

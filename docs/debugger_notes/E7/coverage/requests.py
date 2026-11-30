#!/usr/bin/env python3
"""For every request of spec 13.3 and 13.5, the tests that send it.

usage: requests.py TESTGRAPH DIR [DIR...]     (run from the repository root; TESTGRAPH is the
binary built from testgraph/)

A function sends a request when it holds the string value of the command, or names the go-dap
request type (dap.XxxRequest) or calls a helper named callXxx; a test sends it when it does, or
calls (up to three levels deep, by name, within the given directories) a function that does.
"""
import collections
import json
import subprocess
import sys

COMMANDS = """initialize attach launch configurationDone disconnect terminate setBreakpoints
breakpointLocations setFunctionBreakpoints setInstructionBreakpoints setExceptionBreakpoints
dataBreakpointInfo setDataBreakpoints threads stackTrace scopes variables setVariable setExpression
evaluate completions continue next stepIn stepOut pause disassemble source loadedSources
exceptionInfo bag3l/coroutines bag3l/functions bag3l/functionAt bag3l/packages bag3l/status""".split()


def main():
    out = subprocess.run([sys.argv[1]] + sys.argv[2:], capture_output=True, text=True, check=True).stdout
    funcs = collections.defaultdict(list)
    for line in out.splitlines():
        f = json.loads(line)
        funcs[f["func"]].append(f)

    def mentions(f, cmd):
        base = cmd.split("/")[-1]
        cap = base[0].upper() + base[1:]
        if cmd in (f["strings"] or []):
            return True
        if "dap.%sRequest" % cap in (f["sels"] or []):
            return True
        if cmd.startswith("bag3l/") and "dapwire.Cmd%s" % cap in (f["sels"] or []):
            return True
        return "call%s" % cap in (f["calls"] or [])

    # A helper that names many commands (a generic one: connect, attach, clean up) says nothing
    # about any of them; a fuzz test names them all as seeds.
    nmention = {n: max(sum(mentions(f, c) for c in COMMANDS) for f in fs) for n, fs in funcs.items()}
    for cmd in COMMANDS:
        direct = {n for n, fs in funcs.items() if any(mentions(f, cmd) for f in fs)}
        specific = {n for n in direct if nmention[n] <= 3}
        tests = set()
        for n, fs in funcs.items():
            if not any(f["test"] for f in fs) or n.startswith("Fuzz"):
                continue
            if n in direct and nmention[n] <= 12:
                tests.add(n)
            elif any(c in specific for f in fs for c in (f["calls"] or [])):
                tests.add(n)
        print("%-26s %2d tests: %s" % (cmd, len(tests), " ".join(sorted(tests)[:8])))


main()

#!/usr/bin/env python3
"""Normalized disassembly of the interpreter loop: instruction text with every
hex literal >= 0x100 (addresses, RIP-relative displacements, jump targets)
replaced, so that two copies of the same code at different addresses compare
equal. usage: normdis.py <binary>; prints a sha256 and the instruction count."""
import hashlib, re, subprocess, sys
out = subprocess.run(["go", "tool", "objdump", "-s", r"\(\*VM\)\.resumeWithoutRecovery$", sys.argv[1]],
                     capture_output=True, text=True, check=True).stdout
lines = []
for ln in out.splitlines():
    if ln.startswith("TEXT"):
        continue
    parts = ln.split("\t")
    # file:line \t addr \t bytes \t mnemonic operands
    ins = parts[-1].strip()
    ins = re.sub(r"0x[0-9a-f]{3,}", "H", ins)
    lines.append(ins)
print(hashlib.sha256("\n".join(lines).encode()).hexdigest()[:16], len(lines))

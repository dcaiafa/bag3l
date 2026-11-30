#!/usr/bin/env python3
"""Make a layout variant of internal/vm/vm.go for `go build -overlay`.

usage: mklayout.py <vm.go> <npairs> <out.go> <overlay.json>

Inserts, immediately before the interpreter loop (resumeWithoutRecovery), a
function that is never called at run time (e1Pad, 2*npairs statements) plus an
init() that keeps it reachable so the linker does not drop it. Everything after
it in the text segment moves by the size of e1Pad; the machine code of the
interpreter loop itself is not changed. The original file is never modified:
the overlay JSON maps its path to the generated file.
"""
import json
import os
import sys

src, npairs, out, overlay = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4]
text = open(src).read()
marker = "func (m *VM) resumeWithoutRecovery() (err error) {"
assert text.count(marker) == 1, "interpreter loop not found exactly once"

body = []
for i in range(npairs):
    k = (0x9E3779B97F4A7C15 + 0x1234567 * i) & 0xFFFFFFFFFFFFFFFF
    body.append("\tx = x*0x%X + %d" % (k, i + 1))
    body.append("\tx ^= x >> %d" % (3 + i % 11))
pad = """// e1Pad exists only to move the code that follows it (layout control of the
// E1 benchmark). It is never called.
//
//go:noinline
func e1Pad(x uint64) uint64 {
%s
	return x
}

func init() {
	if len(os.Args) > 1<<30 {
		e1Pad(uint64(len(os.Args)))
	}
}

""" % "\n".join(body)

open(out, "w").write(text.replace(marker, pad + marker))
json.dump({"Replace": {os.path.abspath(src): os.path.abspath(out)}}, open(overlay, "w"))

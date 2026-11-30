#!/usr/bin/env python3
"""Make ablation copies of the scratch copy of the current tree, in which the
compiler's debug recording is switched off piece by piece, to split the cost of
the always-on debug information.

usage: mkablate.py <cur-tree> <out-tree> <variant>

variants:
  nofn    the function and package debug tables are not recorded: every
          Emitter.Declare*/DescribeFn/BeginBlock/EndBlock/EndPrologue/AddSource
          returns at once.
  nopos   statement starts are not recorded: Emitter.MarkStmt returns at once, so
          the position table gets back its old entries (one per line change).
          Location keeps its new, larger layout.
  nodebug both.

Only the scratch copy is edited; the repository is not touched.
"""
import re
import shutil
import sys

src, dst, variant = sys.argv[1:4]
shutil.copytree(src, dst)
path = dst + "/internal/vm/emitter.go"
text = open(path).read()

FN = ["DescribeFn", "DeclareParam", "DeclareCapture", "EndPrologue", "BeginBlock", "EndBlock",
      "DeclareLocal", "DeclareImplicitCatch", "DeclareGlobal", "DeclareFileImport",
      "DeclarePackageImport", "AddSource"]
POS = ["MarkStmt"]
names = {"nofn": FN, "nopos": POS, "nodebug": FN + POS}[variant]
for name in names:
    m = re.search(r"func \(e \*Emitter\) %s\(" % name, text)
    assert m, name
    brace = text.index("{\n", m.end())
    text = text[:brace + 2] + "\treturn\n" + text[brace + 2:]
open(path, "w").write(text)
print("stubbed:", ", ".join(names))

#!/bin/bash
# collect_results.sh: copies what the runs wrote in the scratch directory S into docs/debugger_notes/E7/results
# (the reports of the studies, the raw data compressed, the logs of parts B to D) and writes the summary tables
# of the report. Run it from the repository root.
: "${S:?set S to the scratch directory of setup.sh}"
E7=docs/debugger_notes/E7
D=$E7/results
mkdir -p "$D/raw" "$D/w4"
for f in "$S"/results/*.md; do cp "$f" "$D/"; done
for f in "$S"/results/*.jsonl; do gzip -9 -c "$f" > "$D/raw/$(basename "$f").gz"; done
for f in "$S"/w4/results/*.report.md; do cp "$f" "$D/w4/"; done
for f in "$S"/w4/results/*.jsonl; do gzip -9 -c "$f" > "$D/raw/w4-$(basename "$f").gz"; done
for f in layouts.txt retained.txt inittrace.txt diag-gc-loops.txt diag-gc-natcall.txt diag-gc-gen.txt coverage-check.txt suite-repeat.txt race-tests-cmd.txt \
         gomaxprocs.txt rss-idle.txt size.txt repro.txt stepout.txt run_e7.log run_after.log run_after2.log \
         tests-summary.txt tests-repeat-summary.txt flakes-summary.txt flakes.md listener.txt; do
  [ -f "$S/results/$f" ] && cp "$S/results/$f" "$D/"
done
S=$S python3 -I "$E7/drivers/summarize.py" fib loops loops-gogcoff natcall natcall-gogcoff gen gen-gogcoff > "$D/summary-flag-absent.md"
S=$S python3 -I "$E7/drivers/summarize.py" loops-unpinned natcall-unpinned gen-unpinned > "$D/summary-unpinned.md"
python3 -I "$E7/tools/flagpresent_table.py" "$S/w4/results" > "$D/summary-flag-present.md"
echo "collected into $D: $(ls "$D" | wc -l) files, $(du -sk "$D" | cut -f1) kB"

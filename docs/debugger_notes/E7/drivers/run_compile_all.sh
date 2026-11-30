#!/bin/bash
# Compile-time and start-up attribution studies, one after the other.
S=${S:?set S to the scratch directory of setup.sh}
cd $S
echo "start $(date -Is)"
echo "--- inproc big"; ./run_compile_inproc.sh compile-inproc       $S/gen/big.b3 20 30
echo "--- inproc big nogc"; ./run_compile_inproc.sh compile-inproc-nogc $S/gen/big.b3 20 30 -nogc
echo "--- inproc repo"; ./run_compile_inproc.sh compile-inproc-repo  $S/gen/disasm/main.b3 20 300
echo "--- cli pinned"; ./run_compile_cli.sh compile-cli-pinned   $S/gen/big.b3 ok 100 pinned
echo "--- cli unpinned"; ./run_compile_cli.sh compile-cli-unpinned $S/gen/big.b3 ok 100 unpinned
echo "--- startup with the old GODEBUG defaults restored at run time"
read CPU SIB < <(python3 -I $S/quietpair.py 5 2>/dev/null)
B=$S/bin
$S/bench/bench run -runs 500 -q -cpu $CPU -sibling $SIB -script $S/scripts/hello.b3 -expect 1 \
  -env GODEBUG=containermaxprocs=0,updatemaxprocs=0,decoratemappings=0 -out $S/results/startup-godebug.jsonl \
  -bin base=$B/bag3l-baseline -bin cur=$B/bag3l-current -bin copy=$B/bag3l-baseline-copy -bin ctl126=$B/bag3l-ctl126 \
  2> $S/results/startup-godebug.log
tail -1 $S/results/startup-godebug.log
echo "end $(date -Is)"

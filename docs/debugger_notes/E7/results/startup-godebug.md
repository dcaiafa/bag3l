script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/hello.b3`, env [GODEBUG=containermaxprocs=0,updatemaxprocs=0,decoratemappings=0], CPU pairs 10+2 (500 rounds), 4 binaries, 500 complete rounds.

Discarded runs: 0 of 2000 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.2 / 0.0, p95 0.5 / 0.0, max 0.9 / 0.5 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base | 0.0009 | 0.0011 | 5.45% | +0.00% | [+0.00%, +0.00%] | +0.00% | - |
| cur | 0.0016 | 0.0018 | 5.13% | +70.45% | [+68.53%, +72.43%] | +67.40% | - |
| copy | 0.0009 | 0.0011 | 5.76% | +3.62% | [+2.04%, +5.43%] | -0.32% | - |
| ctl126 | 0.0009 | 0.0011 | 5.81% | +0.75% | [-0.34%, +2.06%] | -0.91% | - |

Hardware counters, user mode (reference `base`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base | 0.0018 | +0.00% | 0.0020 | +0.00% | 0.0021 | +0.00% | 0.02 | +0.00% | 1.868 | - |
| cur | 0.0031 | +72.53% | 0.0034 | +69.58% | 0.0037 | +80.29% | 0.03 | +71.92% | 1.873 | - |
| copy | 0.0018 | +0.51% | 0.0020 | +2.67% | 0.0021 | +0.02% | 0.02 | +3.62% | 1.846 | - |
| ctl126 | 0.0018 | -1.38% | 0.0020 | +1.64% | 0.0020 | -1.18% | 0.02 | -0.77% | 1.878 | - |


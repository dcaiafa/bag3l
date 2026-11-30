script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/hello.b3`, env [], CPU pairs 12+4 (500 rounds), 5 binaries, 500 complete rounds.

Discarded runs: 0 of 2500 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.2 / 0.0, p95 0.5 / 0.0, max 1.0 / 0.5 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base | 0.0009 | 0.0011 | 5.47% | +0.00% | [+0.00%, +0.00%] | +0.00% | - |
| cur | 0.0016 | 0.0018 | 5.86% | +71.25% | [+67.59%, +73.81%] | +68.41% | - |
| copy | 0.0009 | 0.0011 | 5.75% | +4.07% | [+2.95%, +5.24%] | +0.39% | - |
| ctl126 | 0.0009 | 0.0011 | 4.87% | +2.35% | [+1.36%, +3.58%] | +1.20% | - |
| hellogo | 0.0005 | 0.0005 | 5.82% | -49.48% | [-49.92%, -49.02%] | -48.16% | - |

Hardware counters, user mode (reference `base`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base | 0.0018 | +0.00% | 0.0020 | +0.00% | 0.0021 | +0.00% | 0.02 | +0.00% | 1.891 | - |
| cur | 0.0031 | +72.24% | 0.0034 | +68.41% | 0.0037 | +80.15% | 0.03 | +70.28% | 1.872 | - |
| copy | 0.0018 | -0.18% | 0.0021 | +2.04% | 0.0021 | -0.05% | 0.02 | +2.73% | 1.845 | - |
| ctl126 | 0.0018 | +0.27% | 0.0020 | +0.92% | 0.0020 | -1.41% | 0.02 | -2.18% | 1.866 | - |
| hellogo | 0.0005 | -74.47% | 0.0005 | -74.13% | 0.0004 | -81.07% | 0.00 | -78.50% | 0.972 | - |


script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [], CPU pairs 0+8 (8 rounds), 5 binaries, 8 complete rounds.

Discarded runs: 0 of 40 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 4.5 / 8.0, p95 5.2 / 12.1, max 5.5 / 17.3 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base | 2.2312 | 2.2911 | 0.33% | +0.00% | [+0.00%, +0.00%] | +0.00% | - |
| 123fbd5 | 2.0689 | 2.0811 | 0.20% | -9.19% | [-9.70%, -8.35%] | -7.27% | - |
| f918604 | 2.0866 | 2.0951 | 0.26% | -8.78% | [-8.86%, -7.42%] | -6.48% | - |
| 3517a6f | 2.6619 | 2.6782 | 0.11% | +17.37% | [+15.97%, +18.07%] | +19.31% | - |
| copy | 2.2758 | 2.2977 | 0.22% | +0.11% | [-0.38%, +1.44%] | +2.00% | - |

Hardware counters, user mode (reference `base`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base | 11.0925 | +0.00% | 11.4733 | +0.00% | 30.9468 | +0.00% | 31.38 | +0.00% | 5.003 | - |
| 123fbd5 | 10.3796 | -6.43% | 10.4394 | -9.14% | 27.8480 | -10.07% | 31.11 | -0.87% | 5.018 | - |
| f918604 | 10.4652 | -5.66% | 10.4934 | -8.71% | 27.8296 | -10.14% | 30.89 | -1.60% | 5.006 | - |
| 3517a6f | 13.3411 | +20.27% | 13.3702 | +17.29% | 37.6301 | +22.46% | 36.46 | +16.64% | 4.999 | - |
| copy | 11.3600 | +2.41% | 11.4693 | +0.10% | 30.9315 | +0.13% | 31.38 | +0.02% | 5.005 | - |


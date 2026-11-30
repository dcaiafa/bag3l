### fib

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/fib.b3`, env [], CPU pairs 10+2 (20 rounds), 10 binaries, 20 complete rounds.

Discarded runs: 5 of 205 (rounds with at least one: 3); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 1.3 / 0.7, p95 1.7 / 4.3, max 2.0 / 8.2 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 0.9166 | 0.9281 | 0.66% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.16% |
| cur.L0 | 0.8101 | 0.8177 | 0.73% | -11.90% | [-12.42%, -11.28%] | -11.62% | -11.75% |
| base.L1 | 0.9146 | 0.9190 | 0.45% | -0.39% | [-0.80%, -0.20%] | -0.22% | -0.82% |
| cur.L1 | 0.8096 | 0.8136 | 0.20% | -12.07% | [-12.57%, -11.55%] | -11.67% | -12.19% |
| base.L2 | 0.9247 | 0.9342 | 0.70% | +0.64% | [+0.15%, +1.07%] | +0.89% | +0.82% |
| cur.L2 | 0.8036 | 0.8064 | 0.27% | -12.46% | [-13.07%, -12.25%] | -12.33% | -12.97% |
| base.L3 | 0.9217 | 0.9250 | 0.31% | +0.32% | [-0.31%, +0.81%] | +0.56% | -0.17% |
| cur.L3 | 0.8032 | 0.8098 | 0.51% | -12.30% | [-12.68%, -11.92%] | -12.38% | -12.60% |
| copy | 0.9168 | 0.9236 | 0.57% | -0.27% | [-1.02%, +0.32%] | +0.02% | -0.32% |
| ctl126 | 0.9154 | 0.9238 | 0.71% | -0.27% | [-0.66%, -0.02%] | -0.14% | -0.29% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 4.5548 | +0.00% | 4.5605 | +0.00% | 12.2139 | +0.00% | 23.67 | +0.00% | 4.916 | -0.25% |
| cur.L0 | 4.0196 | -11.75% | 4.0245 | -11.75% | 11.2604 | -7.81% | 13.81 | -41.61% | 4.920 | -11.97% |
| base.L1 | 4.5424 | -0.27% | 4.5471 | -0.29% | 12.2140 | +0.00% | 23.60 | -0.28% | 4.953 | -0.54% |
| cur.L1 | 4.0186 | -11.77% | 4.0255 | -11.73% | 11.2604 | -7.81% | 13.54 | -42.76% | 4.953 | -11.95% |
| base.L2 | 4.5939 | +0.86% | 4.5984 | +0.84% | 12.2139 | -0.00% | 23.49 | -0.72% | 4.921 | +0.58% |
| cur.L2 | 3.9845 | -12.52% | 3.9916 | -12.50% | 11.2605 | -7.81% | 13.53 | -42.83% | 4.952 | -12.69% |
| base.L3 | 4.5763 | +0.47% | 4.5816 | +0.48% | 12.2140 | +0.00% | 23.35 | -1.32% | 4.956 | +0.21% |
| cur.L3 | 3.9951 | -12.29% | 4.0023 | -12.24% | 11.2604 | -7.81% | 13.52 | -42.89% | 4.942 | -12.46% |
| copy | 4.5545 | -0.01% | 4.5596 | -0.02% | 12.2139 | +0.00% | 23.67 | +0.01% | 4.937 | -0.27% |
| ctl126 | 4.5447 | -0.22% | 4.5521 | -0.19% | 12.2139 | -0.00% | 23.27 | -1.68% | 4.927 | -0.43% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 0.9266 (0.9190 to 0.9342) | 0.8119 (0.8064 to 0.8177) | **-12.38%** | [-12.68%, -12.02%] |
| wall min (s) | 0.9194 (0.9146 to 0.9247) | 0.8066 (0.8032 to 0.8101) | **-12.27%** | - |
| cycles median (G) | 4.5719 (4.5471 to 4.5984) | 4.0110 (3.9916 to 4.0255) | **-12.27%** | [-12.31%, -12.23%] |
| cycles min (G) | 4.5669 (4.5424 to 4.5939) | 4.0044 (3.9845 to 4.0196) | **-12.32%** | - |
| instructions median (G) | 12.2139 (12.2139 to 12.2140) | 11.2604 (11.2604 to 11.2605) | **-7.81%** | [-7.81%, -7.81%] |
| branch misses median (M) | 23.53 (23.35 to 23.67) | 13.60 (13.52 to 13.81) | **-42.19%** | [-42.23%, -42.13%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 0.9281 | +0.16% | 4.5605 | -0.25% |
| base.L1 | 0.9190 | -0.82% | 4.5471 | -0.54% |
| base.L2 | 0.9342 | +0.82% | 4.5984 | +0.58% |
| base.L3 | 0.9250 | -0.17% | 4.5816 | +0.21% |
| cur.L0 | 0.8177 | +0.72% | 4.0245 | +0.34% |
| cur.L1 | 0.8136 | +0.21% | 4.0255 | +0.36% |
| cur.L2 | 0.8064 | -0.67% | 3.9916 | -0.48% |
| cur.L3 | 0.8098 | -0.26% | 4.0023 | -0.22% |


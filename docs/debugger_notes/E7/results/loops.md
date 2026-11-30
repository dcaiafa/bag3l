### loops

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [], CPU pairs 12+4 (16 rounds), 10 binaries, 16 complete rounds.

Discarded runs: 0 of 160 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 4.4 / 7.7, p95 5.1 / 23.4, max 5.6 / 42.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 2.2555 | 2.3051 | 0.58% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.25% |
| cur.L0 | 2.6249 | 2.6574 | 0.60% | +15.35% | [+14.98%, +15.91%] | +16.38% | +15.57% |
| base.L1 | 2.2728 | 2.2980 | 0.39% | -0.12% | [-0.54%, +0.42%] | +0.77% | -0.06% |
| cur.L1 | 2.5601 | 2.6583 | 0.67% | +15.31% | [+14.92%, +15.75%] | +13.50% | +15.61% |
| base.L2 | 2.2580 | 2.2782 | 0.43% | -1.30% | [-1.67%, -0.53%] | +0.11% | -0.92% |
| cur.L2 | 2.6049 | 2.6501 | 0.66% | +14.85% | [+14.00%, +15.68%] | +15.49% | +15.26% |
| base.L3 | 2.2911 | 2.3160 | 0.30% | +0.24% | [+0.07%, +0.82%] | +1.58% | +0.72% |
| cur.L3 | 2.6126 | 2.6544 | 0.77% | +15.84% | [+14.11%, +16.55%] | +15.83% | +15.44% |
| copy | 2.2434 | 2.3006 | 0.30% | -0.04% | [-0.46%, +0.31%] | -0.54% | +0.06% |
| ctl126 | 2.2614 | 2.2914 | 0.75% | -0.28% | [-1.04%, +0.22%] | +0.26% | -0.35% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 10.9287 | +0.00% | 11.3164 | +0.00% | 30.5052 | +0.00% | 31.12 | +0.00% | 4.909 | +0.10% |
| cur.L0 | 12.7438 | +16.61% | 13.0577 | +14.99% | 36.4812 | +19.52% | 36.12 | +16.06% | 4.911 | +15.50% |
| base.L1 | 11.1104 | +1.66% | 11.3063 | +0.16% | 30.2692 | -0.35% | 31.05 | -0.02% | 4.915 | +0.01% |
| cur.L1 | 12.3980 | +13.44% | 13.0797 | +15.55% | 36.3868 | +19.47% | 36.13 | +15.94% | 4.918 | +15.70% |
| base.L2 | 10.9519 | +0.21% | 11.1935 | -1.16% | 29.5925 | -2.99% | 34.31 | +10.22% | 4.909 | -0.99% |
| cur.L2 | 12.7076 | +16.28% | 13.0324 | +15.02% | 36.5038 | +19.45% | 35.95 | +15.54% | 4.914 | +15.28% |
| base.L3 | 11.1703 | +2.21% | 11.4037 | +0.44% | 30.6835 | +0.48% | 31.42 | +0.73% | 4.919 | +0.87% |
| cur.L3 | 12.6254 | +15.52% | 13.0589 | +15.71% | 36.6476 | +20.63% | 38.20 | +22.83% | 4.904 | +15.51% |
| copy | 11.1092 | +1.65% | 11.2884 | +0.04% | 30.4298 | -0.00% | 31.10 | +0.09% | 4.912 | -0.15% |
| ctl126 | 11.0540 | +1.15% | 11.2254 | -0.31% | 30.1833 | -0.36% | 30.94 | -0.12% | 4.920 | -0.70% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 2.2993 (2.2782 to 2.3160) | 2.6551 (2.6501 to 2.6583) | **+15.47%** | [+15.04%, +15.96%] |
| wall min (s) | 2.2694 (2.2555 to 2.2911) | 2.6006 (2.5601 to 2.6249) | **+14.60%** | - |
| cycles median (G) | 11.3050 (11.1935 to 11.4037) | 13.0572 (13.0324 to 13.0797) | **+15.50%** | [+14.81%, +16.17%] |
| cycles min (G) | 11.0403 (10.9287 to 11.1703) | 12.6187 (12.3980 to 12.7438) | **+14.30%** | - |
| instructions median (G) | 30.2626 (29.5925 to 30.6835) | 36.5048 (36.3868 to 36.6476) | **+20.63%** | [+19.75%, +21.51%] |
| branch misses median (M) | 31.98 (31.05 to 34.31) | 36.60 (35.95 to 38.20) | **+14.45%** | [+14.06%, +14.87%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 2.3051 | +0.25% | 11.3164 | +0.10% |
| base.L1 | 2.2980 | -0.06% | 11.3063 | +0.01% |
| base.L2 | 2.2782 | -0.92% | 11.1935 | -0.99% |
| base.L3 | 2.3160 | +0.72% | 11.4037 | +0.87% |
| cur.L0 | 2.6574 | +0.09% | 13.0577 | +0.00% |
| cur.L1 | 2.6583 | +0.12% | 13.0797 | +0.17% |
| cur.L2 | 2.6501 | -0.19% | 13.0324 | -0.19% |
| cur.L3 | 2.6544 | -0.03% | 13.0589 | +0.01% |


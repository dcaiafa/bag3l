### loops-unpinned

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [], CPU pairs -1+-1 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 0 of 120 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.9830 | 1.9994 | 0.44% | +0.00% | [+0.00%, +0.00%] | +0.00% | -0.63% |
| cur.L0 | 1.8752 | 1.9088 | 0.69% | -4.63% | [-5.49%, -3.83%] | -5.43% | -5.13% |
| base.L1 | 1.9906 | 2.0044 | 0.64% | +0.31% | [+0.09%, +1.25%] | +0.38% | -0.38% |
| cur.L1 | 1.8955 | 1.9212 | 0.59% | -4.11% | [-5.06%, -3.10%] | -4.41% | -4.52% |
| base.L2 | 2.0272 | 2.0335 | 0.23% | +2.15% | [+1.75%, +2.58%] | +2.23% | +1.07% |
| cur.L2 | 1.8873 | 1.8941 | 0.35% | -4.97% | [-5.38%, -4.26%] | -4.82% | -5.86% |
| base.L3 | 1.9860 | 2.0109 | 0.44% | +0.81% | [-0.39%, +1.50%] | +0.16% | -0.06% |
| cur.L3 | 1.8814 | 1.9039 | 0.34% | -4.58% | [-5.30%, -4.11%] | -5.12% | -5.38% |
| copy | 1.9714 | 1.9965 | 0.72% | +0.08% | [-0.97%, +0.46%] | -0.58% | -0.78% |
| ctl126 | 1.9742 | 1.9945 | 0.26% | -0.17% | [-0.81%, +0.57%] | -0.44% | -0.87% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 9.7117 | +0.00% | 9.7555 | +0.00% | 25.3960 | +0.00% | 29.09 | +0.00% | 4.870 | -0.77% |
| cur.L0 | 9.1600 | -5.68% | 9.1811 | -5.68% | 23.6163 | -7.00% | 29.68 | +1.93% | 4.824 | -6.61% |
| base.L1 | 9.7915 | +0.82% | 9.8062 | +0.70% | 25.3920 | -0.02% | 29.59 | +1.76% | 4.893 | -0.25% |
| cur.L1 | 9.1950 | -5.32% | 9.2261 | -5.51% | 23.6219 | -6.99% | 29.42 | +1.10% | 4.804 | -6.15% |
| base.L2 | 9.9204 | +2.15% | 9.9727 | +2.26% | 25.3937 | -0.00% | 33.19 | +12.88% | 4.893 | +1.44% |
| cur.L2 | 9.1402 | -5.89% | 9.1762 | -5.94% | 23.6157 | -6.99% | 29.42 | +1.16% | 4.846 | -6.66% |
| base.L3 | 9.7594 | +0.49% | 9.7902 | +0.49% | 25.3931 | -0.00% | 29.69 | +0.77% | 4.876 | -0.42% |
| cur.L3 | 9.1297 | -5.99% | 9.1678 | -5.89% | 23.6140 | -7.00% | 32.65 | +12.08% | 4.811 | -6.75% |
| copy | 9.6808 | -0.32% | 9.7389 | -0.17% | 25.3935 | -0.01% | 29.52 | +0.72% | 4.881 | -0.94% |
| ctl126 | 9.7049 | -0.07% | 9.7411 | -0.08% | 25.3878 | -0.03% | 29.52 | +1.38% | 4.881 | -0.92% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 2.0121 (1.9994 to 2.0335) | 1.9070 (1.8941 to 1.9212) | **-5.22%** | [-5.69%, -4.92%] |
| wall min (s) | 1.9967 (1.9830 to 2.0272) | 1.8848 (1.8752 to 1.8955) | **-5.60%** | - |
| cycles median (G) | 9.8311 (9.7555 to 9.9727) | 9.1878 (9.1678 to 9.2261) | **-6.54%** | [-6.64%, -6.41%] |
| cycles min (G) | 9.7957 (9.7117 to 9.9204) | 9.1562 (9.1297 to 9.1950) | **-6.53%** | - |
| instructions median (G) | 25.3937 (25.3920 to 25.3960) | 23.6169 (23.6140 to 23.6219) | **-7.00%** | [-7.00%, -6.98%] |
| branch misses median (M) | 30.39 (29.09 to 33.19) | 30.29 (29.42 to 32.65) | **-0.33%** | [-0.68%, -0.17%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.9994 | -0.63% | 9.7555 | -0.77% |
| base.L1 | 2.0044 | -0.38% | 9.8062 | -0.25% |
| base.L2 | 2.0335 | +1.07% | 9.9727 | +1.44% |
| base.L3 | 2.0109 | -0.06% | 9.7902 | -0.42% |
| cur.L0 | 1.9088 | +0.09% | 9.1811 | -0.07% |
| cur.L1 | 1.9212 | +0.75% | 9.2261 | +0.42% |
| cur.L2 | 1.8941 | -0.68% | 9.1762 | -0.13% |
| cur.L3 | 1.9039 | -0.16% | 9.1678 | -0.22% |


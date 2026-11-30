### natcall

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/natcall.b3`, env [], CPU pairs 12+4 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 2 of 122 (rounds with at least one: 2); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 2.9 / 0.5, p95 3.7 / 5.4, max 3.8 / 20.2 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.4855 | 1.4954 | 0.31% | +0.00% | [+0.00%, +0.00%] | +0.00% | -0.61% |
| cur.L0 | 1.9275 | 1.9668 | 0.27% | +31.94% | [+30.24%, +32.42%] | +29.75% | +30.72% |
| base.L1 | 1.4880 | 1.5061 | 0.40% | +1.03% | [-0.23%, +1.26%] | +0.17% | +0.10% |
| cur.L1 | 1.9414 | 1.9729 | 0.10% | +31.99% | [+31.09%, +32.64%] | +30.69% | +31.13% |
| base.L2 | 1.4872 | 1.5036 | 0.51% | +0.47% | [+0.20%, +0.75%] | +0.11% | -0.06% |
| cur.L2 | 1.9106 | 1.9481 | 0.16% | +30.42% | [+30.23%, +31.08%] | +28.62% | +29.48% |
| base.L3 | 1.4899 | 1.5131 | 0.85% | +0.95% | [+0.25%, +1.85%] | +0.30% | +0.57% |
| cur.L3 | 1.9459 | 1.9731 | 0.26% | +31.62% | [+30.58%, +32.64%] | +30.99% | +31.14% |
| copy | 1.4882 | 1.5008 | 0.33% | +0.41% | [-0.37%, +0.84%] | +0.18% | -0.25% |
| ctl126 | 1.4923 | 1.5234 | 0.52% | +1.81% | [+1.39%, +2.26%] | +0.46% | +1.25% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 7.3518 | +0.00% | 7.4013 | +0.00% | 20.7224 | +0.00% | 19.94 | +0.00% | 4.949 | -0.32% |
| cur.L0 | 9.3640 | +27.37% | 9.7151 | +31.27% | 27.9514 | +34.93% | 21.72 | +8.88% | 4.935 | +30.84% |
| base.L1 | 7.3847 | +0.45% | 7.4207 | +0.54% | 20.7163 | +0.29% | 20.52 | +3.13% | 4.933 | -0.06% |
| cur.L1 | 9.6013 | +30.60% | 9.7611 | +31.63% | 28.1267 | +35.56% | 21.96 | +9.99% | 4.946 | +31.46% |
| base.L2 | 7.3780 | +0.36% | 7.4328 | +0.22% | 20.8048 | +0.28% | 20.20 | +1.43% | 4.936 | +0.10% |
| cur.L2 | 9.3333 | +26.95% | 9.6304 | +29.88% | 27.9729 | +34.98% | 21.50 | +7.78% | 4.935 | +29.70% |
| base.L3 | 7.3842 | +0.44% | 7.4465 | +0.79% | 20.8319 | +0.81% | 20.01 | +0.60% | 4.934 | +0.28% |
| cur.L3 | 9.6246 | +30.91% | 9.7428 | +31.61% | 28.1839 | +36.03% | 21.45 | +7.80% | 4.943 | +31.21% |
| copy | 7.3641 | +0.17% | 7.3937 | +0.09% | 20.6733 | +0.05% | 19.94 | +0.02% | 4.945 | -0.43% |
| ctl126 | 7.3718 | +0.27% | 7.5070 | +1.72% | 21.0750 | +2.01% | 19.96 | -0.06% | 4.932 | +1.10% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.5045 (1.4954 to 1.5131) | 1.9652 (1.9481 to 1.9731) | **+30.62%** | [+30.29%, +31.06%] |
| wall min (s) | 1.4877 (1.4855 to 1.4899) | 1.9314 (1.9106 to 1.9459) | **+29.82%** | - |
| cycles median (G) | 7.4253 (7.4013 to 7.4465) | 9.7123 (9.6304 to 9.7611) | **+30.80%** | [+30.14%, +31.14%] |
| cycles min (G) | 7.3747 (7.3518 to 7.3847) | 9.4808 (9.3333 to 9.6246) | **+28.56%** | - |
| instructions median (G) | 20.7689 (20.7163 to 20.8319) | 28.0587 (27.9514 to 28.1839) | **+35.10%** | [+34.26%, +35.50%] |
| branch misses median (M) | 20.17 (19.94 to 20.52) | 21.66 (21.45 to 21.96) | **+7.40%** | [+7.10%, +7.63%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.4954 | -0.61% | 7.4013 | -0.32% |
| base.L1 | 1.5061 | +0.10% | 7.4207 | -0.06% |
| base.L2 | 1.5036 | -0.06% | 7.4328 | +0.10% |
| base.L3 | 1.5131 | +0.57% | 7.4465 | +0.28% |
| cur.L0 | 1.9668 | +0.08% | 9.7151 | +0.03% |
| cur.L1 | 1.9729 | +0.39% | 9.7611 | +0.50% |
| cur.L2 | 1.9481 | -0.87% | 9.6304 | -0.84% |
| cur.L3 | 1.9731 | +0.40% | 9.7428 | +0.31% |


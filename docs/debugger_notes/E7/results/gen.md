### gen

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/gen.b3`, env [], CPU pairs 12+4 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 1 of 121 (rounds with at least one: 1); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 2.1 / 0.4, p95 2.5 / 1.8, max 2.7 / 16.5 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.0405 | 1.0426 | 0.19% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.40% |
| cur.L0 | 1.1528 | 1.1698 | 0.62% | +12.04% | [+11.37%, +13.61%] | +10.79% | +12.65% |
| base.L1 | 1.0155 | 1.0332 | 0.85% | -0.74% | [-2.31%, -0.28%] | -2.40% | -0.51% |
| cur.L1 | 1.1537 | 1.1647 | 0.15% | +11.45% | [+11.05%, +12.05%] | +10.87% | +12.15% |
| base.L2 | 1.0118 | 1.0330 | 0.63% | -0.97% | [-1.87%, -0.13%] | -2.76% | -0.53% |
| cur.L2 | 1.1640 | 1.1673 | 0.16% | +12.05% | [+11.35%, +13.62%] | +11.87% | +12.41% |
| base.L3 | 1.0133 | 1.0452 | 0.28% | +0.07% | [-0.53%, +0.72%] | -2.61% | +0.65% |
| cur.L3 | 1.1636 | 1.1671 | 0.19% | +11.94% | [+11.43%, +13.11%] | +11.83% | +12.38% |
| copy | 1.0315 | 1.0461 | 0.65% | +0.08% | [-0.90%, +0.53%] | -0.87% | +0.73% |
| ctl126 | 0.9872 | 1.0442 | 0.55% | +0.04% | [-1.23%, +0.50%] | -5.12% | +0.55% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 5.1071 | +0.00% | 5.1628 | +0.00% | 15.1769 | +0.00% | 2.14 | +0.00% | 4.950 | +0.63% |
| cur.L0 | 5.6701 | +11.03% | 5.7852 | +11.97% | 17.4978 | +15.28% | 2.36 | +4.84% | 4.949 | +12.76% |
| base.L1 | 5.0134 | -1.83% | 5.0984 | -1.38% | 15.1161 | -0.30% | 1.64 | -14.08% | 4.930 | -0.62% |
| cur.L1 | 5.6716 | +11.05% | 5.7489 | +11.33% | 17.3811 | +14.65% | 2.47 | +15.21% | 4.919 | +12.06% |
| base.L2 | 5.0061 | -1.98% | 5.1118 | -1.03% | 15.1430 | -0.28% | 1.78 | -16.50% | 4.941 | -0.36% |
| cur.L2 | 5.7233 | +12.07% | 5.7763 | +11.90% | 17.4757 | +15.25% | 2.40 | +12.06% | 4.948 | +12.59% |
| base.L3 | 5.0233 | -1.64% | 5.1486 | -0.63% | 15.1662 | -0.23% | 2.19 | -2.47% | 4.920 | +0.36% |
| cur.L3 | 5.5277 | +8.24% | 5.7569 | +11.69% | 17.4228 | +14.95% | 2.44 | +10.30% | 4.923 | +12.21% |
| copy | 5.1119 | +0.09% | 5.1526 | -0.46% | 15.1364 | -0.47% | 2.10 | -3.94% | 4.928 | +0.43% |
| ctl126 | 4.8820 | -4.41% | 5.1683 | -0.06% | 15.1710 | -0.08% | 2.06 | +3.07% | 4.950 | +0.74% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.0385 (1.0330 to 1.0452) | 1.1672 (1.1647 to 1.1698) | **+12.40%** | [+12.04%, +13.01%] |
| wall min (s) | 1.0203 (1.0118 to 1.0405) | 1.1585 (1.1528 to 1.1640) | **+13.55%** | - |
| cycles median (G) | 5.1304 (5.0984 to 5.1628) | 5.7668 (5.7489 to 5.7852) | **+12.41%** | [+11.85%, +13.10%] |
| cycles min (G) | 5.0375 (5.0061 to 5.1071) | 5.6482 (5.5277 to 5.7233) | **+12.12%** | - |
| instructions median (G) | 15.1506 (15.1161 to 15.1769) | 17.4443 (17.3811 to 17.4978) | **+15.14%** | [+14.53%, +15.95%] |
| branch misses median (M) | 1.93 (1.64 to 2.19) | 2.42 (2.36 to 2.47) | **+25.10%** | [+17.67%, +34.52%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.0426 | +0.40% | 5.1628 | +0.63% |
| base.L1 | 1.0332 | -0.51% | 5.0984 | -0.62% |
| base.L2 | 1.0330 | -0.53% | 5.1118 | -0.36% |
| base.L3 | 1.0452 | +0.65% | 5.1486 | +0.36% |
| cur.L0 | 1.1698 | +0.22% | 5.7852 | +0.32% |
| cur.L1 | 1.1647 | -0.22% | 5.7489 | -0.31% |
| cur.L2 | 1.1673 | +0.01% | 5.7763 | +0.16% |
| cur.L3 | 1.1671 | -0.01% | 5.7569 | -0.17% |


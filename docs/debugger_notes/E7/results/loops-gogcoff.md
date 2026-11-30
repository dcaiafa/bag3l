### loops-gogcoff

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [GOGC=off], CPU pairs 7+15 (14 rounds), 10 binaries, 14 complete rounds.

Discarded runs: 3 of 143 (rounds with at least one: 3); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 3.7 / 3.0, p95 4.0 / 10.4, max 4.9 / 35.3 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.9307 | 1.9370 | 0.23% | +0.00% | [+0.00%, +0.00%] | +0.00% | -0.90% |
| cur.L0 | 1.8028 | 1.8112 | 0.35% | -6.65% | [-7.11%, -6.17%] | -6.63% | -7.33% |
| base.L1 | 1.9459 | 1.9566 | 0.34% | +1.01% | [+0.63%, +1.56%] | +0.79% | +0.11% |
| cur.L1 | 1.8135 | 1.8230 | 0.30% | -6.12% | [-6.72%, -5.62%] | -6.07% | -6.73% |
| base.L2 | 1.9672 | 1.9777 | 0.29% | +2.05% | [+1.85%, +2.41%] | +1.89% | +1.19% |
| cur.L2 | 1.8022 | 1.8081 | 0.23% | -6.64% | [-7.09%, -6.47%] | -6.65% | -7.49% |
| base.L3 | 1.9360 | 1.9468 | 0.15% | +0.50% | [-0.06%, +0.73%] | +0.28% | -0.40% |
| cur.L3 | 1.7957 | 1.8074 | 0.30% | -6.76% | [-6.99%, -6.50%] | -6.99% | -7.53% |
| copy | 1.9285 | 1.9368 | 0.39% | -0.03% | [-0.40%, +0.43%] | -0.11% | -0.90% |
| ctl126 | 1.9274 | 1.9392 | 0.32% | -0.06% | [-0.45%, +0.47%] | -0.17% | -0.79% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 9.4863 | +0.00% | 9.4993 | +0.00% | 25.0205 | +0.00% | 27.14 | +0.00% | 4.903 | -0.78% |
| cur.L0 | 8.8479 | -6.73% | 8.8604 | -6.70% | 23.1679 | -7.40% | 27.45 | +1.13% | 4.893 | -7.45% |
| base.L1 | 9.5698 | +0.88% | 9.5868 | +0.93% | 25.0206 | +0.00% | 27.52 | +1.47% | 4.902 | +0.14% |
| cur.L1 | 8.9012 | -6.17% | 8.9097 | -6.19% | 23.1676 | -7.41% | 27.17 | +0.11% | 4.887 | -6.93% |
| base.L2 | 9.6681 | +1.92% | 9.6812 | +1.93% | 25.0207 | +0.00% | 30.74 | +13.39% | 4.900 | +1.12% |
| cur.L2 | 8.8558 | -6.65% | 8.8649 | -6.68% | 23.1676 | -7.41% | 27.39 | +0.95% | 4.904 | -7.40% |
| base.L3 | 9.5002 | +0.15% | 9.5270 | +0.22% | 25.0203 | +0.00% | 27.04 | -0.41% | 4.887 | -0.49% |
| cur.L3 | 8.8224 | -7.00% | 8.8367 | -6.99% | 23.1684 | -7.40% | 30.31 | +11.75% | 4.892 | -7.70% |
| copy | 9.4851 | -0.01% | 9.5041 | +0.04% | 25.0201 | -0.00% | 27.19 | +0.17% | 4.908 | -0.73% |
| ctl126 | 9.4775 | -0.09% | 9.4924 | -0.02% | 25.0208 | +0.00% | 27.13 | -0.09% | 4.899 | -0.85% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.9545 (1.9370 to 1.9777) | 1.8124 (1.8074 to 1.8230) | **-7.27%** | [-7.52%, -7.11%] |
| wall min (s) | 1.9450 (1.9307 to 1.9672) | 1.8035 (1.7957 to 1.8135) | **-7.27%** | - |
| cycles median (G) | 9.5735 (9.4993 to 9.6812) | 8.8680 (8.8367 to 8.9097) | **-7.37%** | [-7.41%, -7.32%] |
| cycles min (G) | 9.5561 (9.4863 to 9.6681) | 8.8568 (8.8224 to 8.9012) | **-7.32%** | - |
| instructions median (G) | 25.0205 (25.0203 to 25.0207) | 23.1679 (23.1676 to 23.1684) | **-7.40%** | [-7.41%, -7.40%] |
| branch misses median (M) | 28.11 (27.04 to 30.74) | 28.08 (27.17 to 30.31) | **-0.10%** | [-0.39%, +0.13%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.9370 | -0.90% | 9.4993 | -0.78% |
| base.L1 | 1.9566 | +0.11% | 9.5868 | +0.14% |
| base.L2 | 1.9777 | +1.19% | 9.6812 | +1.12% |
| base.L3 | 1.9468 | -0.40% | 9.5270 | -0.49% |
| cur.L0 | 1.8112 | -0.07% | 8.8604 | -0.08% |
| cur.L1 | 1.8230 | +0.58% | 8.9097 | +0.47% |
| cur.L2 | 1.8081 | -0.24% | 8.8649 | -0.03% |
| cur.L3 | 1.8074 | -0.28% | 8.8367 | -0.35% |


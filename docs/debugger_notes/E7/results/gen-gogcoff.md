### gen-gogcoff

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/gen.b3`, env [GOGC=off], CPU pairs 12+4 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 1 of 121 (rounds with at least one: 1); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 1.7 / 0.2, p95 2.0 / 1.1, max 2.4 / 11.5 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 0.8463 | 0.8477 | 0.13% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.12% |
| cur.L0 | 0.8084 | 0.8123 | 0.40% | -4.09% | [-4.46%, -3.95%] | -4.48% | -4.06% |
| base.L1 | 0.8410 | 0.8449 | 0.44% | -0.52% | [-0.67%, +0.29%] | -0.62% | -0.21% |
| cur.L1 | 0.8062 | 0.8083 | 0.19% | -4.60% | [-4.88%, -4.41%] | -4.74% | -4.53% |
| base.L2 | 0.8436 | 0.8462 | 0.18% | -0.10% | [-0.46%, +0.50%] | -0.31% | -0.06% |
| cur.L2 | 0.8091 | 0.8173 | 0.45% | -3.59% | [-3.87%, -3.21%] | -4.39% | -3.47% |
| base.L3 | 0.8462 | 0.8479 | 0.12% | +0.05% | [-0.10%, +0.66%] | -0.01% | +0.14% |
| cur.L3 | 0.8054 | 0.8076 | 0.12% | -4.73% | [-4.84%, -4.61%] | -4.82% | -4.62% |
| copy | 0.8468 | 0.8538 | 0.57% | +0.64% | [+0.00%, +1.28%] | +0.06% | +0.85% |
| ctl126 | 0.8467 | 0.8491 | 0.11% | +0.25% | [+0.05%, +0.44%] | +0.05% | +0.29% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 4.1627 | +0.00% | 4.1637 | +0.00% | 11.9856 | +0.00% | 0.22 | +0.00% | 4.912 | +0.23% |
| cur.L0 | 3.9624 | -4.81% | 3.9660 | -4.76% | 11.1629 | -6.86% | 2.42 | +1004.99% | 4.885 | -4.53% |
| base.L1 | 4.1369 | -0.62% | 4.1382 | -0.61% | 11.9857 | -0.00% | 0.22 | +0.67% | 4.897 | -0.38% |
| cur.L1 | 3.9558 | -4.97% | 3.9586 | -4.94% | 11.1623 | -6.87% | 2.36 | +979.82% | 4.897 | -4.70% |
| base.L2 | 4.1503 | -0.30% | 4.1524 | -0.27% | 11.9858 | +0.00% | 0.22 | +1.04% | 4.907 | -0.04% |
| cur.L2 | 3.9757 | -4.49% | 3.9769 | -4.49% | 11.1625 | -6.87% | 3.35 | +1431.45% | 4.867 | -4.26% |
| base.L3 | 4.1611 | -0.04% | 4.1619 | -0.04% | 11.9857 | -0.00% | 0.23 | +3.30% | 4.908 | +0.19% |
| cur.L3 | 3.9526 | -5.05% | 3.9555 | -5.01% | 11.1623 | -6.87% | 2.54 | +1053.68% | 4.897 | -4.78% |
| copy | 4.1627 | +0.00% | 4.1644 | +0.01% | 11.9850 | -0.00% | 0.22 | +0.84% | 4.878 | +0.25% |
| ctl126 | 4.1636 | +0.02% | 4.1645 | +0.02% | 11.9857 | +0.00% | 0.22 | +0.42% | 4.906 | +0.25% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 0.8467 (0.8449 to 0.8479) | 0.8114 (0.8076 to 0.8173) | **-4.17%** | [-4.53%, -3.87%] |
| wall min (s) | 0.8443 (0.8410 to 0.8463) | 0.8073 (0.8054 to 0.8091) | **-4.38%** | - |
| cycles median (G) | 4.1541 (4.1382 to 4.1637) | 3.9643 (3.9555 to 3.9769) | **-4.57%** | [-4.59%, -4.55%] |
| cycles min (G) | 4.1528 (4.1369 to 4.1627) | 3.9616 (3.9526 to 3.9757) | **-4.60%** | - |
| instructions median (G) | 11.9857 (11.9856 to 11.9858) | 11.1625 (11.1623 to 11.1629) | **-6.87%** | [-6.87%, -6.87%] |
| branch misses median (M) | 0.22 (0.22 to 0.23) | 2.67 (2.36 to 3.35) | **+1106.60%** | [+1090.23%, +1113.17%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 0.8477 | +0.12% | 4.1637 | +0.23% |
| base.L1 | 0.8449 | -0.21% | 4.1382 | -0.38% |
| base.L2 | 0.8462 | -0.06% | 4.1524 | -0.04% |
| base.L3 | 0.8479 | +0.14% | 4.1619 | +0.19% |
| cur.L0 | 0.8123 | +0.11% | 3.9660 | +0.04% |
| cur.L1 | 0.8083 | -0.37% | 3.9586 | -0.14% |
| cur.L2 | 0.8173 | +0.73% | 3.9769 | +0.32% |
| cur.L3 | 0.8076 | -0.47% | 3.9555 | -0.22% |


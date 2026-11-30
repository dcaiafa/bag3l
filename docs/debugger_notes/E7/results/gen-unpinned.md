### gen-unpinned

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/gen.b3`, env [], CPU pairs -1+-1 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 0 of 120 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 0.8893 | 0.9070 | 0.79% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.48% |
| cur.L0 | 0.8394 | 0.8588 | 0.80% | -5.31% | [-5.95%, -4.52%] | -5.62% | -4.86% |
| base.L1 | 0.8897 | 0.8980 | 0.68% | -0.76% | [-1.78%, -0.16%] | +0.04% | -0.52% |
| cur.L1 | 0.8343 | 0.8554 | 1.08% | -5.67% | [-7.13%, -4.88%] | -6.19% | -5.24% |
| base.L2 | 0.8854 | 0.9024 | 1.30% | -0.76% | [-2.04%, +0.35%] | -0.45% | -0.03% |
| cur.L2 | 0.8437 | 0.8727 | 0.98% | -3.81% | [-5.99%, -2.98%] | -5.14% | -3.32% |
| base.L3 | 0.8877 | 0.9033 | 0.70% | -0.57% | [-1.55%, +0.14%] | -0.18% | +0.07% |
| cur.L3 | 0.8345 | 0.8537 | 1.80% | -5.56% | [-7.23%, -3.70%] | -6.17% | -5.43% |
| copy | 0.8958 | 0.9083 | 0.58% | +0.12% | [-1.29%, +2.18%] | +0.73% | +0.62% |
| ctl126 | 0.8971 | 0.9064 | 0.71% | -0.17% | [-1.32%, +1.05%] | +0.87% | +0.41% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 4.3614 | +0.00% | 4.3853 | +0.00% | 12.1768 | +0.00% | 2.80 | +0.00% | 4.833 | +0.88% |
| cur.L0 | 4.0732 | -6.61% | 4.0833 | -6.90% | 11.3924 | -6.46% | 1.96 | -28.28% | 4.758 | -6.07% |
| base.L1 | 4.2867 | -1.71% | 4.3160 | -1.77% | 12.1758 | -0.02% | 1.98 | -21.16% | 4.805 | -0.72% |
| cur.L1 | 4.0642 | -6.81% | 4.0783 | -7.13% | 11.3923 | -6.45% | 1.93 | -30.50% | 4.766 | -6.18% |
| base.L2 | 4.2989 | -1.43% | 4.3332 | -1.36% | 12.1764 | -0.01% | 2.02 | -33.83% | 4.816 | -0.32% |
| cur.L2 | 4.0341 | -7.51% | 4.0837 | -6.98% | 11.3898 | -6.45% | 1.85 | -34.59% | 4.718 | -6.06% |
| base.L3 | 4.3034 | -1.33% | 4.3539 | -0.88% | 12.1782 | +0.01% | 2.04 | -28.29% | 4.815 | +0.16% |
| cur.L3 | 4.0436 | -7.29% | 4.0699 | -7.04% | 11.3895 | -6.47% | 2.00 | -28.97% | 4.788 | -6.38% |
| copy | 4.3323 | -0.67% | 4.3789 | -0.29% | 12.1773 | -0.02% | 2.78 | -8.09% | 4.834 | +0.73% |
| ctl126 | 4.3475 | -0.32% | 4.3909 | -0.00% | 12.1750 | -0.01% | 2.75 | -3.50% | 4.844 | +1.01% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 0.9027 (0.8980 to 0.9070) | 0.8602 (0.8537 to 0.8727) | **-4.71%** | [-5.60%, -3.95%] |
| wall min (s) | 0.8880 (0.8854 to 0.8897) | 0.8380 (0.8343 to 0.8437) | **-5.64%** | - |
| cycles median (G) | 4.3471 (4.3160 to 4.3853) | 4.0788 (4.0699 to 4.0837) | **-6.17%** | [-6.36%, -5.99%] |
| cycles min (G) | 4.3126 (4.2867 to 4.3614) | 4.0538 (4.0341 to 4.0732) | **-6.00%** | - |
| instructions median (G) | 12.1768 (12.1758 to 12.1782) | 11.3910 (11.3895 to 11.3924) | **-6.45%** | [-6.47%, -6.44%] |
| branch misses median (M) | 2.21 (1.98 to 2.80) | 1.94 (1.85 to 2.00) | **-12.38%** | [-15.89%, -7.72%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 0.9070 | +0.48% | 4.3853 | +0.88% |
| base.L1 | 0.8980 | -0.52% | 4.3160 | -0.72% |
| base.L2 | 0.9024 | -0.03% | 4.3332 | -0.32% |
| base.L3 | 0.9033 | +0.07% | 4.3539 | +0.16% |
| cur.L0 | 0.8588 | -0.16% | 4.0833 | +0.11% |
| cur.L1 | 0.8554 | -0.55% | 4.0783 | -0.01% |
| cur.L2 | 0.8727 | +1.46% | 4.0837 | +0.12% |
| cur.L3 | 0.8537 | -0.75% | 4.0699 | -0.22% |


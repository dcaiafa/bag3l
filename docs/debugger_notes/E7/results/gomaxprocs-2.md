### gomaxprocs-2

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [GOMAXPROCS=2], CPU pairs -1+-1 (8 rounds), 4 binaries, 8 complete rounds.

Discarded runs: 0 of 32 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.9437 | 1.9550 | 0.50% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.00% |
| cur.L0 | 1.8131 | 1.8234 | 0.44% | -6.40% | [-7.63%, -6.06%] | -6.72% | -6.73% |
| copy | 1.9283 | 1.9502 | 0.27% | -0.38% | [-1.18%, +0.35%] | -0.79% | -0.24% |
| ctl126 | 1.9307 | 1.9442 | 0.28% | -0.77% | [-1.04%, +0.50%] | -0.67% | -0.55% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 9.6389 | +0.00% | 9.6550 | +0.00% | 25.3963 | +0.00% | 28.78 | +0.00% | 4.955 | +0.00% |
| cur.L0 | 9.0511 | -6.10% | 9.0934 | -5.99% | 23.5626 | -7.20% | 28.78 | +0.41% | 4.983 | -5.82% |
| copy | 9.6476 | +0.09% | 9.6737 | +0.17% | 25.3955 | -0.01% | 28.39 | -0.71% | 4.960 | +0.19% |
| ctl126 | 9.6400 | +0.01% | 9.6787 | -0.12% | 25.3947 | -0.02% | 28.62 | -0.05% | 4.974 | +0.25% |

Layout-averaged: `cur` (1 layouts) vs `base` (1 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.9550 (1.9550 to 1.9550) | 1.8234 (1.8234 to 1.8234) | **-6.73%** | [-7.49%, -5.82%] |
| wall min (s) | 1.9437 (1.9437 to 1.9437) | 1.8131 (1.8131 to 1.8131) | **-6.72%** | - |
| cycles median (G) | 9.6550 (9.6550 to 9.6550) | 9.0934 (9.0934 to 9.0934) | **-5.82%** | [-6.57%, -5.45%] |
| cycles min (G) | 9.6389 (9.6389 to 9.6389) | 9.0511 (9.0511 to 9.0511) | **-6.10%** | - |
| instructions median (G) | 25.3963 (25.3963 to 25.3963) | 23.5626 (23.5626 to 23.5626) | **-7.22%** | [-7.24%, -7.09%] |
| branch misses median (M) | 28.78 (28.78 to 28.78) | 28.78 (28.78 to 28.78) | **+0.00%** | [-0.23%, +1.66%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.9550 | +0.00% | 9.6550 | +0.00% |
| cur.L0 | 1.8234 | +0.00% | 9.0934 | +0.00% |


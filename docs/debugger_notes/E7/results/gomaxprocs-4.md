### gomaxprocs-4

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [GOMAXPROCS=4], CPU pairs -1+-1 (8 rounds), 4 binaries, 8 complete rounds.

Discarded runs: 0 of 32 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.9577 | 1.9713 | 0.15% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.00% |
| cur.L0 | 1.8433 | 1.8494 | 0.27% | -6.17% | [-6.52%, -5.64%] | -5.84% | -6.18% |
| copy | 1.9612 | 1.9695 | 0.21% | -0.17% | [-0.45%, +0.22%] | +0.18% | -0.09% |
| ctl126 | 1.9589 | 1.9667 | 0.36% | -0.25% | [-0.68%, +1.48%] | +0.06% | -0.23% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 9.6594 | +0.00% | 9.6856 | +0.00% | 25.3908 | +0.00% | 29.17 | +0.00% | 4.918 | +0.00% |
| cur.L0 | 9.1081 | -5.71% | 9.1144 | -5.83% | 23.5985 | -7.05% | 29.24 | +0.20% | 4.937 | -5.90% |
| copy | 9.6547 | -0.05% | 9.6775 | +0.01% | 25.3856 | -0.01% | 29.13 | -0.14% | 4.911 | -0.08% |
| ctl126 | 9.6561 | -0.03% | 9.6830 | +0.04% | 25.3778 | -0.06% | 29.14 | -0.09% | 4.923 | -0.03% |

Layout-averaged: `cur` (1 layouts) vs `base` (1 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.9713 (1.9713 to 1.9713) | 1.8494 (1.8494 to 1.8494) | **-6.18%** | [-6.56%, -5.85%] |
| wall min (s) | 1.9577 (1.9577 to 1.9577) | 1.8433 (1.8433 to 1.8433) | **-5.84%** | - |
| cycles median (G) | 9.6856 (9.6856 to 9.6856) | 9.1144 (9.1144 to 9.1144) | **-5.90%** | [-6.06%, -5.71%] |
| cycles min (G) | 9.6594 (9.6594 to 9.6594) | 9.1081 (9.1081 to 9.1081) | **-5.71%** | - |
| instructions median (G) | 25.3908 (25.3908 to 25.3908) | 23.5985 (23.5985 to 23.5985) | **-7.06%** | [-7.15%, -6.99%] |
| branch misses median (M) | 29.17 (29.17 to 29.17) | 29.24 (29.24 to 29.24) | **+0.23%** | [+0.10%, +0.55%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.9713 | +0.00% | 9.6856 | +0.00% |
| cur.L0 | 1.8494 | +0.00% | 9.1144 | +0.00% |


### natcall-unpinned

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/natcall.b3`, env [], CPU pairs -1+-1 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 0 of 120 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.3268 | 1.3514 | 1.51% | +0.00% | [+0.00%, +0.00%] | +0.00% | -0.44% |
| cur.L0 | 1.3064 | 1.3354 | 0.92% | -1.12% | [-3.25%, +1.10%] | -1.54% | -1.62% |
| base.L1 | 1.3333 | 1.3518 | 0.56% | +0.60% | [-1.11%, +1.75%] | +0.49% | -0.41% |
| cur.L1 | 1.3250 | 1.3632 | 0.67% | +0.17% | [-0.40%, +1.63%] | -0.14% | +0.43% |
| base.L2 | 1.3440 | 1.3684 | 0.81% | +1.66% | [-0.58%, +2.13%] | +1.30% | +0.81% |
| cur.L2 | 1.3135 | 1.3336 | 0.67% | -0.78% | [-3.03%, +0.40%] | -1.00% | -1.75% |
| base.L3 | 1.3312 | 1.3580 | 0.75% | +0.19% | [-1.53%, +1.20%] | +0.33% | +0.04% |
| cur.L3 | 1.3090 | 1.3304 | 1.19% | -1.93% | [-3.36%, +0.17%] | -1.34% | -1.99% |
| copy | 1.3130 | 1.3501 | 1.35% | -0.49% | [-1.64%, +0.11%] | -1.04% | -0.53% |
| ctl126 | 1.3269 | 1.3461 | 0.87% | -0.59% | [-1.39%, +0.05%] | +0.01% | -0.83% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 6.3973 | +0.00% | 6.4174 | +0.00% | 17.1253 | +0.00% | 20.12 | +0.00% | 4.755 | -0.37% |
| cur.L0 | 6.3175 | -1.25% | 6.3396 | -1.09% | 16.5224 | -3.52% | 20.54 | +2.31% | 4.752 | -1.57% |
| base.L1 | 6.4275 | +0.47% | 6.4707 | +0.87% | 17.1252 | +0.00% | 21.10 | +5.14% | 4.783 | +0.46% |
| cur.L1 | 6.3538 | -0.68% | 6.3665 | -0.83% | 16.5265 | -3.51% | 20.99 | +4.26% | 4.674 | -1.16% |
| base.L2 | 6.4188 | +0.34% | 6.4456 | +0.32% | 17.1240 | -0.01% | 20.98 | +4.19% | 4.723 | +0.07% |
| cur.L2 | 6.2085 | -2.95% | 6.2350 | -2.89% | 16.5221 | -3.51% | 20.50 | +1.77% | 4.679 | -3.20% |
| base.L3 | 6.3886 | -0.14% | 6.4302 | +0.24% | 17.1261 | +0.00% | 20.17 | +0.42% | 4.748 | -0.17% |
| cur.L3 | 6.2881 | -1.71% | 6.3173 | -1.74% | 16.5200 | -3.54% | 20.30 | +1.23% | 4.747 | -1.92% |
| copy | 6.3844 | -0.20% | 6.4314 | +0.05% | 17.1210 | -0.03% | 20.15 | +0.33% | 4.749 | -0.15% |
| ctl126 | 6.3714 | -0.41% | 6.4018 | -0.22% | 17.1209 | -0.03% | 20.16 | +0.36% | 4.767 | -0.61% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.3574 (1.3514 to 1.3684) | 1.3407 (1.3304 to 1.3632) | **-1.23%** | [-2.15%, -0.51%] |
| wall min (s) | 1.3339 (1.3268 to 1.3440) | 1.3135 (1.3064 to 1.3250) | **-1.53%** | - |
| cycles median (G) | 6.4410 (6.4174 to 6.4707) | 6.3146 (6.2350 to 6.3665) | **-1.96%** | [-2.13%, -1.82%] |
| cycles min (G) | 6.4081 (6.3886 to 6.4275) | 6.2920 (6.2085 to 6.3538) | **-1.81%** | - |
| instructions median (G) | 17.1251 (17.1240 to 17.1261) | 16.5227 (16.5200 to 16.5265) | **-3.52%** | [-3.53%, -3.50%] |
| branch misses median (M) | 20.59 (20.12 to 21.10) | 20.58 (20.30 to 20.99) | **-0.07%** | [-0.72%, +0.32%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.3514 | -0.44% | 6.4174 | -0.37% |
| base.L1 | 1.3518 | -0.41% | 6.4707 | +0.46% |
| base.L2 | 1.3684 | +0.81% | 6.4456 | +0.07% |
| base.L3 | 1.3580 | +0.04% | 6.4302 | -0.17% |
| cur.L0 | 1.3354 | -0.39% | 6.3396 | +0.40% |
| cur.L1 | 1.3632 | +1.68% | 6.3665 | +0.82% |
| cur.L2 | 1.3336 | -0.53% | 6.2350 | -1.26% |
| cur.L3 | 1.3304 | -0.76% | 6.3173 | +0.04% |


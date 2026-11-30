### gomaxprocs-1

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/loops.b3`, env [GOMAXPROCS=1], CPU pairs -1+-1 (8 rounds), 4 binaries, 8 complete rounds.

Discarded runs: 0 of 32 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 2.3069 | 2.3246 | 0.18% | +0.00% | [+0.00%, +0.00%] | +0.00% | +0.00% |
| cur.L0 | 2.6416 | 2.6790 | 0.47% | +15.20% | [+14.15%, +16.10%] | +14.51% | +15.24% |
| copy | 2.3162 | 2.3259 | 0.12% | +0.12% | [-0.28%, +0.59%] | +0.41% | +0.05% |
| ctl126 | 2.2381 | 2.3000 | 0.53% | -1.23% | [-2.26%, -0.64%] | -2.98% | -1.06% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 11.3292 | +0.00% | 11.4662 | +0.00% | 30.9943 | +0.00% | 31.38 | +0.00% | 4.932 | +0.00% |
| cur.L0 | 13.0669 | +15.34% | 13.2268 | +15.66% | 37.1038 | +20.11% | 36.43 | +16.21% | 4.942 | +15.35% |
| copy | 11.4641 | +1.19% | 11.4874 | +0.11% | 31.0425 | +0.18% | 31.40 | +0.14% | 4.937 | +0.19% |
| ctl126 | 10.9174 | -3.63% | 11.3619 | -1.07% | 30.6235 | -1.49% | 31.15 | -0.93% | 4.932 | -0.91% |

Layout-averaged: `cur` (1 layouts) vs `base` (1 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 2.3246 (2.3246 to 2.3246) | 2.6790 (2.6790 to 2.6790) | **+15.24%** | [+14.00%, +15.96%] |
| wall min (s) | 2.3069 (2.3069 to 2.3069) | 2.6416 (2.6416 to 2.6416) | **+14.51%** | - |
| cycles median (G) | 11.4662 (11.4662 to 11.4662) | 13.2268 (13.2268 to 13.2268) | **+15.35%** | [+13.95%, +15.90%] |
| cycles min (G) | 11.3292 (11.3292 to 11.3292) | 13.0669 (13.0669 to 13.0669) | **+15.34%** | - |
| instructions median (G) | 30.9943 (30.9943 to 30.9943) | 37.1038 (37.1038 to 37.1038) | **+19.71%** | [+17.98%, +20.33%] |
| branch misses median (M) | 31.38 (31.38 to 31.38) | 36.43 (36.43 to 36.43) | **+16.10%** | [+15.03%, +16.55%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 2.3246 | +0.00% | 11.4662 | +0.00% |
| cur.L0 | 2.6790 | +0.00% | 13.2268 | +0.00% |


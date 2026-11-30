### natcall-gogcoff

script `/tmp/claude-1000/-home-dcaiafa-src-my-bag3l/71ef48c2-f87a-4809-acc5-da3d828830a4/scratchpad/e7work/S/scripts/natcall.b3`, env [GOGC=off], CPU pairs 12+4 (12 rounds), 10 binaries, 12 complete rounds.

Discarded runs: 0 of 120 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 2.5 / 0.4, p95 2.7 / 4.0, max 3.1 / 25.7 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

Wall time (reference `base.L0`; Δ columns: ratio of medians of per-round ratios with a 95% bootstrap interval)

| binary | min (s) | median (s) | MAD | Δ median vs ref | 95% CI | Δ min vs ref | Δ median vs `base` layout avg |
|---|---:|---:|---:|---:|---|---:|---:|
| base.L0 | 1.2688 | 1.2755 | 0.24% | +0.00% | [+0.00%, +0.00%] | +0.00% | -0.28% |
| cur.L0 | 1.2563 | 1.2647 | 0.44% | -0.98% | [-1.19%, -0.75%] | -0.99% | -1.12% |
| base.L1 | 1.2777 | 1.2847 | 0.32% | +0.51% | [+0.29%, +1.04%] | +0.70% | +0.44% |
| cur.L1 | 1.2568 | 1.2599 | 0.18% | -1.12% | [-1.48%, -0.93%] | -0.95% | -1.50% |
| base.L2 | 1.2705 | 1.2765 | 0.24% | +0.14% | [-0.54%, +0.49%] | +0.13% | -0.20% |
| cur.L2 | 1.2353 | 1.2409 | 0.32% | -2.72% | [-3.17%, -2.31%] | -2.64% | -2.98% |
| base.L3 | 1.2755 | 1.2796 | 0.12% | +0.50% | [+0.02%, +0.87%] | +0.53% | +0.04% |
| cur.L3 | 1.2502 | 1.2550 | 0.24% | -1.47% | [-1.90%, -1.41%] | -1.46% | -1.88% |
| copy | 1.2717 | 1.2744 | 0.14% | -0.01% | [-0.56%, +0.42%] | +0.23% | -0.37% |
| ctl126 | 1.2462 | 1.2573 | 0.29% | -1.44% | [-2.09%, -1.03%] | -1.78% | -1.70% |

Hardware counters, user mode (reference `base.L0`)

| binary | cycles min (G) | Δ | cycles median (G) | Δ (per-round) | instructions median (G) | Δ | branch misses median (M) | Δ | GHz median | Δ cycles median vs `base` layout avg |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| base.L0 | 6.2335 | +0.00% | 6.2354 | +0.00% | 16.8092 | +0.00% | 20.00 | +0.00% | 4.888 | -0.22% |
| cur.L0 | 6.1566 | -1.23% | 6.1586 | -1.22% | 16.1548 | -3.90% | 20.35 | +1.74% | 4.873 | -1.44% |
| base.L1 | 6.2708 | +0.60% | 6.2728 | +0.59% | 16.8103 | +0.00% | 20.64 | +3.26% | 4.883 | +0.38% |
| cur.L1 | 6.1610 | -1.16% | 6.1633 | -1.16% | 16.1547 | -3.89% | 20.28 | +1.38% | 4.892 | -1.37% |
| base.L2 | 6.2303 | -0.05% | 6.2329 | -0.04% | 16.8099 | +0.00% | 20.00 | +0.02% | 4.889 | -0.26% |
| cur.L2 | 6.0537 | -2.88% | 6.0559 | -2.89% | 16.1541 | -3.90% | 20.24 | +1.19% | 4.880 | -3.09% |
| base.L3 | 6.2525 | +0.31% | 6.2544 | +0.30% | 16.8106 | +0.00% | 20.03 | +0.16% | 4.888 | +0.09% |
| cur.L3 | 6.1273 | -1.70% | 6.1312 | -1.70% | 16.1554 | -3.89% | 19.92 | -0.33% | 4.885 | -1.88% |
| copy | 6.2328 | -0.01% | 6.2348 | -0.00% | 16.8102 | +0.00% | 20.01 | +0.02% | 4.893 | -0.22% |
| ctl126 | 6.1213 | -1.80% | 6.1243 | -1.79% | 16.8101 | +0.00% | 17.57 | -12.16% | 4.869 | -1.99% |

Layout-averaged: `cur` (4 layouts) vs `base` (4 layouts). Each cell is the mean over the layouts of the per-layout statistic; the range is the lowest and highest layout.

| statistic | base avg (range over layouts) | cur avg (range over layouts) | Δ layout avg | 95% CI of Δ |
|---|---:|---:|---:|---|
| wall median (s) | 1.2791 (1.2755 to 1.2847) | 1.2551 (1.2409 to 1.2647) | **-1.87%** | [-2.09%, -1.64%] |
| wall min (s) | 1.2731 (1.2688 to 1.2777) | 1.2497 (1.2353 to 1.2568) | **-1.84%** | - |
| cycles median (G) | 6.2489 (6.2329 to 6.2728) | 6.1272 (6.0559 to 6.1633) | **-1.95%** | [-1.97%, -1.93%] |
| cycles min (G) | 6.2468 (6.2303 to 6.2708) | 6.1247 (6.0537 to 6.1610) | **-1.95%** | - |
| instructions median (G) | 16.8100 (16.8092 to 16.8106) | 16.1548 (16.1541 to 16.1554) | **-3.90%** | [-3.90%, -3.89%] |
| branch misses median (M) | 20.17 (20.00 to 20.64) | 20.20 (19.92 to 20.35) | **+0.16%** | [+0.11%, +0.18%] |

Per-layout wall median relative to the average of its own group, and cycles median likewise:

| binary | wall median | Δ vs own group avg | cycles median | Δ vs own group avg |
|---|---:|---:|---:|---:|
| base.L0 | 1.2755 | -0.28% | 6.2354 | -0.22% |
| base.L1 | 1.2847 | +0.44% | 6.2728 | +0.38% |
| base.L2 | 1.2765 | -0.20% | 6.2329 | -0.26% |
| base.L3 | 1.2796 | +0.04% | 6.2544 | +0.09% |
| cur.L0 | 1.2647 | +0.77% | 6.1586 | +0.51% |
| cur.L1 | 1.2599 | +0.38% | 6.1633 | +0.59% |
| cur.L2 | 1.2409 | -1.13% | 6.0559 | -1.16% |
| cur.L3 | 1.2550 | -0.01% | 6.1312 | +0.06% |


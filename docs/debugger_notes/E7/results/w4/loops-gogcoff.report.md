### loops-gogcoff

script `loops.b3`, env [GOGC=off], CPU 2 (sibling 10), 5 configurations, 24 complete rounds.

Discarded runs: 3 of 123 (rounds with at least one: 3); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 3.5 / 0.4, p95 4.0 / 7.9, max 4.9 / 25.7 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.

| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 1.7975 | 1.8080 | 0.21% | 8.8498 | 23.1629 | 27.46 | 2.617 | 4.89 | 2.1 | 1.5 | 1.8117 | 23.1681 |
| b | 1.7983 | 1.8076 | 0.14% | 8.8513 | 23.1646 | 27.47 | 2.617 | 4.89 | 14.9 | 2.0 | 1.8247 | 23.1876 |
| abase | 1.9171 | 1.9263 | 0.27% | 9.4410 | 25.0170 | 27.06 | 2.650 | 4.90 | 1.4 | 1.3 | 1.9291 | 25.0204 |
| a2 | 1.7998 | 1.8095 | 0.26% | 8.8516 | 23.1619 | 27.47 | 2.617 | 4.90 | 2.1 | 1.5 | 1.8132 | 23.1671 |
| b2 | 1.7977 | 1.8068 | 0.18% | 8.8540 | 23.1644 | 27.45 | 2.616 | 4.90 | 14.9 | 2.0 | 1.8237 | 23.1873 |

Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.

| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |
|---|---|---|---|---|---|
| b/a | 0.998x [0.997x, 1.003x] | 1.000x [1.000x, 1.000x] | 1.000x [1.000x, 1.000x] | 1.001x [1.000x, 1.001x] | 1.000x |
| b/abase | 0.939x [0.935x, 0.942x] | 0.938x [0.937x, 0.938x] | 0.926x [0.926x, 0.926x] | 1.012x [1.011x, 1.014x] | 0.938x |
| a/abase | 0.939x [0.936x, 0.942x] | 0.937x [0.937x, 0.938x] | 0.926x [0.926x, 0.926x] | 1.013x [1.011x, 1.016x] | 0.938x |
| a2/a | 1.001x [0.998x, 1.003x] | 1.000x [1.000x, 1.001x] | 1.000x [1.000x, 1.000x] | 1.000x [1.000x, 1.001x] | 1.001x |
| b2/b | 1.000x [0.998x, 1.001x] | 1.000x [1.000x, 1.001x] | 1.000x [1.000x, 1.000x] | 1.000x [0.999x, 1.001x] | 1.000x |


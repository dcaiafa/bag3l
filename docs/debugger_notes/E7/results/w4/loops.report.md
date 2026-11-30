### loops

script `loops.b3`, env [], CPU 2 (sibling 10), 5 configurations, 30 complete rounds.

Discarded runs: 21 of 171 (rounds with at least one: 8); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 4.9 / 0.4, p95 5.9 / 15.7, max 6.9 / 50.4 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.

| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 2.6335 | 2.6726 | 0.38% | 13.1921 | 37.0314 | 36.00 | 2.807 | 4.95 | 2.2 | 0.5 | 2.6753 | 37.0366 |
| b | 2.7335 | 2.7715 | 0.29% | 13.6902 | 38.4702 | 37.89 | 2.809 | 4.94 | 14.9 | 1.2 | 2.7876 | 38.4933 |
| abase | 2.2297 | 2.2950 | 0.25% | 11.3706 | 30.8031 | 31.19 | 2.711 | 4.95 | 1.4 | 0.4 | 2.2968 | 30.8066 |
| a2 | 2.6242 | 2.6649 | 0.62% | 13.1656 | 36.8595 | 35.88 | 2.807 | 4.94 | 2.2 | 0.5 | 2.6676 | 36.8648 |
| b2 | 2.7293 | 2.7650 | 0.44% | 13.6763 | 38.3532 | 37.87 | 2.809 | 4.94 | 14.9 | 1.1 | 2.7811 | 38.3761 |

Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.

| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |
|---|---|---|---|---|---|
| b/a | 1.039x [1.037x, 1.043x] | 1.039x [1.037x, 1.042x] | 1.041x [1.037x, 1.044x] | 1.055x [1.052x, 1.056x] | 1.038x |
| b/abase | 1.206x [1.200x, 1.212x] | 1.203x [1.199x, 1.208x] | 1.246x [1.242x, 1.253x] | 1.214x [1.212x, 1.219x] | 1.226x |
| a/abase | 1.159x [1.153x, 1.166x] | 1.158x [1.155x, 1.164x] | 1.200x [1.196x, 1.206x] | 1.153x [1.151x, 1.157x] | 1.181x |
| a2/a | 0.998x [0.990x, 1.007x] | 1.001x [0.990x, 1.009x] | 1.001x [0.988x, 1.011x] | 0.997x [0.993x, 1.005x] | 0.997x |
| b2/b | 0.998x [0.991x, 1.001x] | 0.998x [0.993x, 1.002x] | 0.998x [0.993x, 1.004x] | 0.999x [0.996x, 1.003x] | 0.998x |


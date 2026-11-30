### fib

script `fib.b3`, env [], CPU 2 (sibling 10), 5 configurations, 30 complete rounds.

Discarded runs: 9 of 159 (rounds with at least one: 9); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 1.2 / 0.1, p95 1.5 / 8.9, max 1.7 / 15.5 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.

| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 0.8045 | 0.8090 | 0.30% | 4.0070 | 11.2563 | 13.76 | 2.809 | 4.96 | 2.1 | 0.4 | 0.8120 | 11.2607 |
| b | 0.8041 | 0.8077 | 0.22% | 4.0019 | 11.2576 | 13.77 | 2.813 | 4.96 | 15.0 | 1.0 | 0.8236 | 11.2798 |
| abase | 0.9162 | 0.9184 | 0.16% | 4.5542 | 12.2114 | 23.63 | 2.681 | 4.96 | 1.3 | 0.3 | 0.9208 | 12.2142 |
| a2 | 0.8053 | 0.8081 | 0.17% | 4.0064 | 11.2562 | 13.76 | 2.810 | 4.96 | 2.1 | 0.4 | 0.8113 | 11.2606 |
| b2 | 0.8050 | 0.8078 | 0.20% | 4.0027 | 11.2577 | 13.78 | 2.813 | 4.95 | 14.9 | 1.0 | 0.8237 | 11.2798 |

Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.

| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |
|---|---|---|---|---|---|
| b/a | 0.999x [0.997x, 1.001x] | 0.999x [0.999x, 0.999x] | 1.000x [1.000x, 1.000x] | 1.001x [0.999x, 1.003x] | 1.000x |
| b/abase | 0.879x [0.877x, 0.881x] | 0.879x [0.878x, 0.879x] | 0.922x [0.922x, 0.922x] | 0.583x [0.582x, 0.584x] | 0.878x |
| a/abase | 0.880x [0.878x, 0.882x] | 0.880x [0.880x, 0.880x] | 0.922x [0.922x, 0.922x] | 0.583x [0.582x, 0.583x] | 0.878x |
| a2/a | 1.000x [0.998x, 1.003x] | 1.000x [0.999x, 1.000x] | 1.000x [1.000x, 1.000x] | 1.001x [0.999x, 1.002x] | 1.001x |
| b2/b | 1.000x [1.000x, 1.002x] | 1.000x [1.000x, 1.000x] | 1.000x [1.000x, 1.000x] | 1.000x [0.999x, 1.001x] | 1.001x |


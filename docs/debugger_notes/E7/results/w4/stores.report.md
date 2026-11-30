### stores

script `stores.b3`, env [], CPU 2 (sibling 10), 5 configurations, 30 complete rounds.

Discarded runs: 4 of 154 (rounds with at least one: 3); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.8 / 0.0, p95 0.9 / 1.0, max 1.4 / 5.6 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.

| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 0.4373 | 0.4426 | 0.54% | 2.1826 | 6.5554 | 5.14 | 3.003 | 4.93 | 2.1 | 0.4 | 0.4451 | 6.5603 |
| b | 0.4335 | 0.4371 | 0.41% | 2.1689 | 6.5570 | 5.13 | 3.023 | 4.96 | 14.9 | 1.0 | 0.4528 | 6.5795 |
| abase | 0.5971 | 0.6018 | 0.35% | 2.9769 | 7.7652 | 14.79 | 2.609 | 4.95 | 1.3 | 0.3 | 0.6038 | 7.7684 |
| a2 | 0.4374 | 0.4389 | 0.26% | 2.1832 | 6.5554 | 5.14 | 3.003 | 4.97 | 2.1 | 0.4 | 0.4420 | 6.5603 |
| b2 | 0.4345 | 0.4390 | 0.58% | 2.1689 | 6.5570 | 5.14 | 3.023 | 4.95 | 14.9 | 0.9 | 0.4549 | 6.5795 |

Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.

| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |
|---|---|---|---|---|---|
| b/a | 0.988x [0.981x, 0.994x] | 0.994x [0.991x, 0.995x] | 1.000x [1.000x, 1.000x] | 0.998x [0.997x, 0.999x] | 0.991x |
| b/abase | 0.727x [0.722x, 0.730x] | 0.728x [0.726x, 0.730x] | 0.844x [0.844x, 0.844x] | 0.347x [0.347x, 0.348x] | 0.726x |
| a/abase | 0.734x [0.731x, 0.738x] | 0.733x [0.732x, 0.733x] | 0.844x [0.844x, 0.844x] | 0.348x [0.347x, 0.348x] | 0.732x |
| a2/a | 0.993x [0.988x, 0.998x] | 1.000x [0.999x, 1.002x] | 1.000x [1.000x, 1.000x] | 0.999x [0.998x, 1.001x] | 1.000x |
| b2/b | 1.003x [0.997x, 1.010x] | 0.999x [0.998x, 1.001x] | 1.000x [1.000x, 1.000x] | 1.001x [0.999x, 1.003x] | 1.002x |


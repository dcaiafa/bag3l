### unpinned

script `loops.b3`, env [], CPU -1 (sibling -1), 4 configurations, 16 complete rounds.

Discarded runs: 0 of 64 (rounds with at least one: 0); forced (kept after the retry limit): 0; multiplexed counters: 0. Foreign busy time per accepted run, pinned CPU / sibling, ms: median 0.0 / 0.0, p95 0.0 / 0.0, max 0.0 / 0.0 (discard above max(1 ms, 1.0% of the wall time) on the pinned CPU or 2.0% on the sibling).

The window (from the first marker to the second), per configuration; medians over rounds, MAD as a percentage of the median.

| config | wall min (s) | wall median (s) | MAD | cycles (G) | instructions (G) | branch misses (M) | IPC | GHz | start-up (ms) | tear-down (ms) | total wall (s) | total instructions (G) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 1.8701 | 1.8920 | 0.55% | 9.1863 | 23.6164 | 29.64 | 2.571 | 4.85 | 2.1 | 0.5 | 1.8948 | 23.6217 |
| b | 1.9324 | 1.9456 | 0.40% | 9.4362 | 24.0703 | 31.39 | 2.550 | 4.86 | 15.2 | 1.2 | 1.9622 | 24.0948 |
| a2 | 1.8766 | 1.9037 | 0.99% | 9.1957 | 23.6158 | 29.64 | 2.568 | 4.84 | 2.1 | 0.5 | 1.9063 | 23.6212 |
| b2 | 1.9180 | 1.9496 | 0.66% | 9.4338 | 24.0728 | 31.40 | 2.551 | 4.85 | 15.3 | 1.2 | 1.9660 | 24.0972 |

Factors (NUM/DEN): the median of the per-round ratios, with a 95% bootstrap interval over rounds; the ratio of the minima of the wall times is last.

| NUM/DEN | wall | cycles | instructions | branch misses | wall, ratio of minima |
|---|---|---|---|---|---|
| b/a | 1.032x [1.022x, 1.040x] | 1.027x [1.025x, 1.029x] | 1.019x [1.019x, 1.020x] | 1.058x [1.058x, 1.060x] | 1.033x |
| a2/a | 1.005x [1.001x, 1.016x] | 1.002x [0.999x, 1.007x] | 1.000x [1.000x, 1.000x] | 1.000x [0.999x, 1.001x] | 1.003x |
| b2/b | 1.001x [0.988x, 1.012x] | 0.998x [0.998x, 1.006x] | 1.000x [1.000x, 1.000x] | 1.000x [1.000x, 1.001x] | 0.993x |


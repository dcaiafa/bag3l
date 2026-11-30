rounds 20, discarded runs 0 of 60, cpu 15 sibling 7

| binary | compiles | compile min (ms) | compile median (ms) | median of per-process medians (ms) | Δ median vs ref (per-round, 95% CI) | Δ min vs ref | setup median (ms) | allocated per compile (MB) | mallocs per compile | GCs per compile (mean) |
|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|
| base | 6000 | 0.492 | 0.571 | 0.571 | +0.00% [+0.00%, +0.00%] | +0.00% | 0.020 | 0.33 | 4760 | 0.12 |
| cur | 6000 | 0.523 | 0.611 | 0.610 | +6.39% [+5.65%, +7.73%] | +6.17% | 0.020 | 0.37 | 4881 | 0.14 |
| copy | 6000 | 0.491 | 0.571 | 0.572 | -0.28% [-0.74%, +0.54%] | -0.17% | 0.019 | 0.33 | 4760 | 0.12 |

Retired work of the whole process (the compiles of one process plus its start-up; counters of the harness):

| binary | instructions (M) | Δ vs ref (per-round, 95% CI) | cycles (M) | Δ vs ref (per-round, 95% CI) |
|---|---:|---|---:|---|
| base | 1970.7 | +0.00% [+0.00%, +0.00%] | 1040.2 | +0.00% [+0.00%, +0.00%] |
| cur | 2119.8 | +7.25% [+6.79%, +7.61%] | 1100.0 | +5.54% [+4.97%, +6.33%] |
| copy | 1976.5 | +0.23% [-0.34%, +0.68%] | 1042.5 | +0.15% [-0.50%, +1.10%] |

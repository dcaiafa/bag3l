rounds 20, discarded runs 3 of 63, cpu 3 sibling 11

| binary | compiles | compile min (ms) | compile median (ms) | median of per-process medians (ms) | Δ median vs ref (per-round, 95% CI) | Δ min vs ref | setup median (ms) | allocated per compile (MB) | mallocs per compile | GCs per compile (mean) |
|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|
| base | 600 | 21.023 | 25.921 | 25.939 | +0.00% [+0.00%, +0.00%] | +0.00% | 0.055 | 10.37 | 160835 | 1.94 |
| cur | 600 | 22.304 | 27.030 | 27.008 | +4.12% [+2.69%, +4.94%] | +6.09% | 0.056 | 11.84 | 165242 | 1.79 |
| copy | 600 | 20.755 | 25.860 | 25.574 | -1.26% [-2.22%, -0.46%] | -1.28% | 0.054 | 10.37 | 160835 | 1.96 |

Retired work of the whole process (the compiles of one process plus its start-up; counters of the harness):

| binary | instructions (M) | Δ vs ref (per-round, 95% CI) | cycles (M) | Δ vs ref (per-round, 95% CI) |
|---|---:|---|---:|---|
| base | 7752.9 | +0.00% [+0.00%, +0.00%] | 3738.0 | +0.00% [+0.00%, +0.00%] |
| cur | 8026.6 | +3.24% [+2.65%, +4.47%] | 3968.5 | +6.36% [+5.64%, +7.00%] |
| copy | 7733.2 | -0.30% [-1.07%, +0.66%] | 3719.1 | -0.31% [-1.54%, +0.28%] |

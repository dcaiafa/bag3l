rounds 20, discarded runs 4 of 64, cpu 8 sibling 0

| binary | compiles | compile min (ms) | compile median (ms) | median of per-process medians (ms) | Δ median vs ref (per-round, 95% CI) | Δ min vs ref | setup median (ms) | allocated per compile (MB) | mallocs per compile | GCs per compile (mean) |
|---|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|
| base | 600 | 15.220 | 16.277 | 16.283 | +0.00% [+0.00%, +0.00%] | +0.00% | 0.020 | 10.37 | 160833 | 0.00 |
| cur | 600 | 16.158 | 17.301 | 17.317 | +6.34% [+5.50%, +6.90%] | +6.16% | 0.020 | 11.84 | 165240 | 0.00 |
| copy | 600 | 15.025 | 16.173 | 16.181 | -0.39% [-1.99%, +0.80%] | -1.28% | 0.020 | 10.37 | 160832 | 0.00 |

Retired work of the whole process (the compiles of one process plus its start-up; counters of the harness):

| binary | instructions (M) | Δ vs ref (per-round, 95% CI) | cycles (M) | Δ vs ref (per-round, 95% CI) |
|---|---:|---|---:|---|
| base | 4832.4 | +0.00% [+0.00%, +0.00%] | 2507.6 | +0.00% [+0.00%, +0.00%] |
| cur | 5072.1 | +4.95% [+4.72%, +5.15%] | 2666.9 | +6.19% [+5.61%, +6.83%] |
| copy | 4831.4 | +0.00% [-0.16%, +0.20%] | 2495.8 | -0.62% [-1.54%, +0.12%] |

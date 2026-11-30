| script | baseline wall median / min (s) | current wall median / min (s) | Δ wall median (95% CI) | Δ wall min | worst current layout vs best baseline layout | 2% bar |
|---|---|---|---|---|---|---|
| loops-unpinned | 2.0121 / 1.9967 | 1.9070 / 1.8848 | **-5.22%** [-5.69%, -4.92%] | -5.60% | -3.91% | met |
| natcall-unpinned | 1.3574 / 1.3339 | 1.3407 / 1.3135 | **-1.23%** [-2.09%, -0.49%] | -1.53% | +0.88% | met |
| gen-unpinned | 0.9027 / 0.8880 | 0.8602 / 0.8380 | **-4.71%** [-5.59%, -3.96%] | -5.64% | -2.81% | met |

| script | Δ cycles median | Δ retired instructions | A/A copy: wall (cycles) | go 1.26 control: wall (cycles) | layout spread, wall median: baseline / current | rounds | discarded runs (rounds with one), forced |
|---|---|---|---|---|---|---|---|
| loops-unpinned | -6.54% | -7.00% | -0.15% (-0.17%) | -0.24% (-0.15%) | 1.71% / 1.43% | 12 | 0 (0), 0 |
| natcall-unpinned | -1.96% | -3.52% | -0.09% (+0.22%) | -0.39% (-0.24%) | 1.26% / 2.46% | 12 | 0 (0), 0 |
| gen-unpinned | -6.17% | -6.45% | +0.14% (-0.15%) | -0.07% (+0.13%) | 1.01% / 2.23% | 12 | 0 (0), 0 |


| study | E4: b/a wall | E7: b/a wall | E7: b/a cycles | E7: b/a instructions | E7: a/abase wall (no debugger, current against baseline binary) | E7: b/abase wall (attached against baseline) | A/A: a2/a, b2/b wall |
|---|---|---|---|---|---|---|---|
| fib (calls, no allocation) | 0.999x [0.997x, 1.003x] | **0.999x [0.997x, 1.001x]** | 0.999x | 1.000x | 0.880x [0.878x, 0.882x] | 0.879x [0.877x, 0.881x] | 1.000x, 1.000x |
| stores (stores, no allocation) | 1.001x [0.998x, 1.003x] | **0.988x [0.981x, 0.994x]** | 0.994x | 1.000x | 0.734x [0.731x, 0.738x] | 0.727x [0.722x, 0.730x] | 0.993x, 1.003x |
| loops, default collector, 1 CPU | 1.317x [1.310x, 1.322x] | **1.039x [1.037x, 1.043x]** | 1.039x | 1.041x | 1.159x [1.153x, 1.166x] | 1.206x [1.200x, 1.212x] | 0.998x, 0.998x |
| loops, GOGC=off, 1 CPU | 1.002x [1.000x, 1.004x] | **0.998x [0.997x, 1.003x]** | 1.000x | 1.000x | 0.939x [0.936x, 0.942x] | 0.939x [0.935x, 0.942x] | 1.001x, 1.000x |
| loops, default collector, all 16 CPUs | 1.029x [1.023x, 1.040x] | **1.032x [1.022x, 1.040x]** | 1.027x | 1.019x | - | - | 1.005x, 1.001x |

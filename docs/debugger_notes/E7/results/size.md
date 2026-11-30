| CLI binary (`-trimpath -buildvcs=false`) | baseline | E1's current (`8219aac`) | current (`5c1afed`) | current against baseline |
|---|---:|---:|---:|---:|
| file | 11,044,180 | 11,266,625 | 19,880,581 | **+80.0%** (+8,836,401 bytes) |
| stripped (`strip --strip-all`) | 7,415,448 | 7,564,728 | 13,630,384 | **+83.8%** (+6,214,936 bytes) |

E1: "No symbol of `internal/debugger` is linked". Now `go list -deps ./cmd/bag3l` has 12 packages of `internal/debugger` (the engine, the DAP server and wire, the client, the command language and its executor, the line mode, the launcher, the configuration, the sanitizer, the file matcher and the TUI), `go-dap`, Bubble Tea v2, lipgloss v2, ultraviolet, `x/ansi`, `go-runewidth` and `yaml.v3`; spec 18 says the debugger and DAP packages add to the 146 KiB of Phase 1, and they add 6.2 MB (stripped) in all.

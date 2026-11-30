# debugAdapterProtocol.json

The JSON schema of the Debug Adapter Protocol, vendored unchanged so that the
tests that use it need no network.

- Source: https://microsoft.github.io/debug-adapter-protocol/debugAdapterProtocol.json
- Fetched: 2026-11-29 (189,493 bytes)
- SHA-256: `ff8ae4c6cfd588a050e9346c35fd104748a27ef4518d1c3268529ca6f8ff5818`
- License: Copyright (c) Microsoft Corporation. Per
  https://github.com/microsoft/debug-adapter-protocol/blob/main/License.txt,
  "Documentation is licensed under the Creative Commons Attribution 3.0 United
  States License. Code is licensed under the MIT License."

This is newer than the copy inside github.com/google/go-dap v0.12.0
(`cmd/gentypes/debugProtocol.json`, 168,216 bytes), which the debugger's message
types are generated from. Fields that exist only in the newer schema (for
example `supportsANSIStyling` and `breakpointModes`) are the ones a go-dap type
cannot carry.

To update it, download the file again, replace it, and run `go test` in the
parent directory: the loader refuses a schema that uses a JSON Schema keyword
the validator does not implement.

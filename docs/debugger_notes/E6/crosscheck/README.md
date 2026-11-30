# A second validator

The Go validator of the evaluation (`internal/debugger/dapserver/daptest/dapschema`) implements a subset of
JSON Schema, written for this. These two scripts check the same frames with an implementation that is not ours,
[ajv](https://ajv.js.org) in its draft 4 mode, so that a mistake of the subset cannot hide a problem; the report
(`docs/debugger_notes/E6.md`, section 3) has what they found.

Install ajv in a scratch directory (not in the repository, not in `$HOME`; `--ignore-scripts` runs nothing of
the packages):

    D=$(mktemp -d); npm install --ignore-scripts --no-audit --no-fund --prefix "$D" ajv@8.17.1 ajv-draft-04@1.0.0

The frames of the Go test (one JSON object to a line, both directions) and of the nvim-dap sessions:

    rm -f /tmp/go-frames.jsonl; BAG3L_DAP_FRAMES=/tmp/go-frames.jsonl go test ./cmd/bag3l -run TestDebuggeeAgainstTheDAPSchema -count=1
    cat docs/debugger_notes/E6/transcripts/*.wire.log | grep -E '^\+ *[0-9.]+s (>>|<<) \{' \
      | sed -E 's/^\+ *[0-9.]+s (>>|<<) //' > /tmp/nvim-frames.jsonl

Check them, and then the negative control, which corrupts ten of the frames and must come out with ten invalid:

    SCHEMA=internal/debugger/dapserver/daptest/dapschema/testdata/debugAdapterProtocol.json
    AJV_DIR=$D node docs/debugger_notes/E6/crosscheck/xcheck.js $SCHEMA /tmp/go-frames.jsonl
    AJV_DIR=$D node docs/debugger_notes/E6/crosscheck/xcheck.js $SCHEMA /tmp/nvim-frames.jsonl
    node docs/debugger_notes/E6/crosscheck/mutate.js /tmp/go-frames.jsonl /tmp/mutated.jsonl
    AJV_DIR=$D node docs/debugger_notes/E6/crosscheck/xcheck.js $SCHEMA /tmp/mutated.jsonl

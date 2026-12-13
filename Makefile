.PHONY: test bench build install

# Runs the suite twice: as shipped, and with the VM debug assertions enabled
# (see debugStackCheck in internal/vm).
test:
	go test ./...
	go test -tags bag3ldebug ./...

# Builds the CLI and times the programs of bench/ with it. See bench/run.sh
# for RUNS, PREFIX (e.g. PREFIX="taskset -c 0") and BAG3L (time another binary).
bench:
	./bench/run.sh

# Builds ./bag3l with the documentation: docgen writes docs.json.gz, every
# time, and the tag bag3ldocs embeds it (section 4.3 of specs/doc_cli.md). A
# plain go build makes a bag3l without documentation.
build:
	go run ./internal/doc/docgen -o internal/doc/docdata/docs.json.gz
	go build -tags bag3ldocs -o bag3l ./cmd/bag3l

# Installs bag3l with the documentation, as build makes it. A plain go install
# installs one without.
install:
	go run ./internal/doc/docgen -o internal/doc/docdata/docs.json.gz
	go install -tags bag3ldocs ./cmd/bag3l

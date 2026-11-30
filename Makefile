.PHONY: test bench

# Runs the suite twice: as shipped, and with the VM debug assertions enabled
# (see debugStackCheck in internal/vm).
test:
	go test ./...
	go test -tags bag3ldebug ./...

# Builds the CLI and times the programs of bench/ with it. See bench/run.sh
# for RUNS, PREFIX (e.g. PREFIX="taskset -c 0") and BAG3L (time another binary).
bench:
	./bench/run.sh

package exec_test

import (
	osexec "os/exec"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// requireCommands skips the test when one of the commands it runs is not
// available.
func requireCommands(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		_, err := osexec.LookPath(name)
		if err != nil {
			t.Skipf("%v is not available: %v", name, err)
		}
	}
}

// A Process fails with an error.Exec when its command does not start, exits with a
// non-zero status or is killed by a signal that the Process did not send. The
// programs tell the types apart with typed clauses.
func TestExecErrors(t *testing.T) {
	requireCommands(t, "sh")

	// Neither read nor read_all start a command that does not exist. The error has
	// no data, and its message is the text of the error of os/exec.
	for _, tc := range []struct{ name, call string }{
		{"start_failure_read", `read(exec.exec(["./foo_bar_doesnt_exist"]))`},
		{"start_failure_read_all", `exec.read_all(exec.exec(["./foo_bar_doesnt_exist"]))`},
	} {
		btesting.RunSubO(t, tc.name, `
			try {
				`+tc.call+`
			} catch e of error.Exec {
				print("exec", e.data == nil, e.message)
			} catch e {
				print("other", e.message)
			}
		`, `exec true fork/exec ./foo_bar_doesnt_exist: no such file or directory`)
	}

	// The data of the error is the exit status, and the message is what it was before
	// errors had types: the status, then the tail of the standard error.
	btesting.RunSubO(t, `exit_status`, `
		try {
			read(exec.exec(["sh", "-c", "echo oops >&2; exit 3"]))
		} catch e of error.Exec {
			print("exec", e.data, e.message)
		} catch e {
			print("other", e.message)
		}
	`, `
exec 3 exit status 3
oops
`)

	// A signal ends the command: there is no status.
	btesting.RunSubO(t, `killed_by_a_signal`, `
		try {
			read(exec.exec(["sh", "-c", "kill -9 $$"]))
		} catch e of error.Exec {
			print("exec", e.data == nil, e.message)
		} catch e {
			print("other", e.message)
		}
	`, `exec true signal: killed`)
}

// The deadline of co.run_with_timeout that passes while a Process is read is an
// error.Timeout, and not the error.Exec of the command that the Process kills when
// it fails. The command is a real one: the timeout is short, but nothing depends on
// how short.
func TestExecTimeout(t *testing.T) {
	requireCommands(t, "sleep")

	btesting.RunO(t, `
		import "co"
		import "time"
		try {
			co.run_with_timeout(func() {
				read(exec.exec(["sleep", "5"]))
			}, 200 * time.MILLISECOND)
			print("finished")
		} catch e of error.Timeout {
			print("timeout", e.message)
		} catch e of error.Exec {
			print("exec", e.message)
		} catch e {
			print("other", e.message)
		}
	`, `timeout context deadline exceeded`)
}

// The stdin of a Process is a stream() of a generator that throws. The Process kills
// the command, which keeps running, and the program still gets the error of the
// generator, not the status of the kill. The command closes its standard output
// when its standard input ends, which is what makes Read notice the error, and then
// sleeps: the kill always finds it running. The Process is run a few times anyway.
func TestExecStdinErrorIsNotReplacedByTheKill(t *testing.T) {
	requireCommands(t, "sh")

	btesting.RunO(t, `
		var Failed = error.new("generator failed")
		func gen() {
			yield 1
			yield 2
			throw Failed("boom")
		}

		var caught = 0
		var message = ""
		for i in range(5) {
			try {
				gen() | stream | exec.exec(["sh", "-c", "cat >/dev/null; exec >&-; sleep 3"]) | read
			} catch e of Failed {
				caught += 1
				message = e.message
			} catch e {
				print("other", e.message)
			}
		}
		print(caught, message)
	`, `5 generator failed: boom`)
}

// The stdin of a Process is a stream() of a generator that throws from a defer when
// it is closed. The command exits without reading its standard input to the end, so
// the Process closes the reader while the generator is suspended: the program gets
// the error of the close, since nothing else failed. The generator never ends by
// itself, so the error cannot come from a read.
func TestExecStdinCloseErrorIsReported(t *testing.T) {
	requireCommands(t, "true")

	btesting.RunO(t, `
		var CloseFailed = error.new("close failed")
		func gen() {
			defer func() {
				throw CloseFailed("from defer")
			}()
			while true {
				yield "x"
			}
		}

		try {
			gen() | stream | exec.exec(["true"]) | read
			print("no error")
		} catch e of CloseFailed {
			print(e.message)
		} catch e {
			print("other", e.message)
		}
	`, `close failed: from defer`)
}

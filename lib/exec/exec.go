package exec

//go:generate go run ../../internal/stub/stubgen exec.stubgen

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	osexec "os/exec"
	"sync"

	"github.com/dcaiafa/bag3l/internal/ioqueue"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

var ErrAborted = errors.New("aborted")
var ErrProcessAlreadyStarted = errors.New("process already started")
var ErrCombinedOutputConflict = errors.New(
	"with_stderr and with_combined_output are mutually exclusive")
var ErrEmptyCommand = errors.New("empty command")

const minOutBufferReady = 0
const minInBufferReady = 0

type Process struct {
	vm      *vm.VM
	crumb   vm.FrameCrumb
	cmd     *osexec.Cmd
	closed  bool
	started bool
	killed  bool
	// stdinClosed is set once stdin was closed (closeStdin).
	stdinClosed bool
	combined    bool
	stdin       io.Reader
	stderr      io.Writer
	errSaver    *prefixSuffixSaver
	stdinPipe   io.WriteCloser
	stdoutPipe  io.ReadCloser
	stderrPipe  io.ReadCloser
	wg          sync.WaitGroup

	stdinQueue  *ioqueue.IOQueue
	stdoutQueue *ioqueue.IOQueue
	stderrQueue *ioqueue.IOQueue
	stdinData   *ioqueue.Data
	stdoutData  *ioqueue.Data

	errorQueue *ioqueue.IOQueue

	mu  sync.Mutex
	err error
}

var _ io.Reader = (*Process)(nil)

func init() {
	ProcessType.SetTraits(vm.Traits{
		Reader:   processReader,
		IsReader: true,
		Close:    processClose,
	})
}

func processReader(_ *vm.VM, v vm.Value) (vm.Reader, error) {
	return v.(*Process), nil
}

func processClose(_ *vm.VM, v vm.Value) error {
	return vm.CloseReader(v.(*Process))
}

func newProcess(m *vm.VM, cmd *osexec.Cmd, stdin io.Reader) *Process {
	p := &Process{
		vm:          m,
		cmd:         cmd,
		stdin:       stdin,
		stdinQueue:  ioqueue.New(),
		stdoutQueue: ioqueue.New(),
		stderrQueue: ioqueue.New(),
		errorQueue:  ioqueue.New(),
	}
	return p
}

func (p *Process) String() string { return "Process " + p.cmd.Path }
func (p *Process) Type() *vm.Type { return ProcessType }

func (p *Process) SetStderr(w io.Writer) error {
	if p.started {
		return ErrProcessAlreadyStarted
	}
	if p.combined {
		return ErrCombinedOutputConflict
	}
	p.stderr = w
	return nil
}

// SetCombinedOutput configures the process so that both its stdout and stderr
// are streamed through the process reader.
func (p *Process) SetCombinedOutput() error {
	if p.started {
		return ErrProcessAlreadyStarted
	}
	if p.stderr != nil {
		return ErrCombinedOutputConflict
	}
	p.combined = true
	return nil
}

func (p *Process) SetEnv(env []string) error {
	if p.started {
		return ErrProcessAlreadyStarted
	}
	p.cmd.Env = slices.Clone(env)
	return nil
}

func (p *Process) SetDir(dir string) error {
	if p.started {
		return ErrProcessAlreadyStarted
	}
	p.cmd.Dir = dir
	return nil
}

func (p *Process) start() error {
	var err error

	if p.started {
		panic("already started")
	}
	p.started = true

	if p.stdin != nil {
		if nativeReader, ok := p.stdin.(core.NativeReader); ok {
			p.cmd.Stdin = nativeReader.GetNativeReader()
			p.stdinQueue.Close()
		} else {
			p.stdinPipe, err = p.cmd.StdinPipe()
			if err != nil {
				return startError(err)
			}
		}
	} else {
		p.stdinQueue.Close()
	}

	if p.combined {
		// stderr shares stdout's pipe (see below).
		p.stderrQueue.Close()
	} else {
		if p.stderr == nil {
			p.errSaver = &prefixSuffixSaver{N: 512}
			p.stderr = p.errSaver
		}

		if nativeWriter, ok := p.stderr.(core.NativeWriter); ok {
			p.cmd.Stderr = nativeWriter.GetNativeWriter()
			p.stderrQueue.Close()
		} else {
			p.stderrPipe, err = p.cmd.StderrPipe()
			if err != nil {
				return startError(err)
			}
		}
	}

	p.stdoutPipe, err = p.cmd.StdoutPipe()
	if err != nil {
		return startError(err)
	}
	if p.combined {
		// StdoutPipe sets cmd.Stdout to the pipe's write end (an *os.File).
		// Sharing it with stderr makes the child write both streams to the same
		// file descriptor.
		p.cmd.Stderr = p.cmd.Stdout
	}

	err = p.cmd.Start()
	if err != nil {
		err = startError(err)
		p.setError(err)

		// The error of closing the stdin reader is recorded, and Read returns what
		// is recorded, so it is not lost here.
		p.Close()
		return err
	}

	// The loops start once the command has. A command that fails to start has its
	// pipes closed, and a loop that was reading one would record its error before
	// the failure to start, which is the error of the Process.
	if p.stdinPipe != nil {
		p.wg.Add(1)
		go p.inputLoop()
	}
	if p.stderrPipe != nil {
		p.wg.Add(1)
		go p.errLoop()
	}
	p.wg.Add(1)
	go p.outputLoop()

	return nil
}

// startError returns the error of a command that could not be started (or whose
// pipes could not be created) as an error.Exec with no data. Its message is the
// text of err.
func startError(err error) error {
	return vm.WrapError(core.ExecErrorType, err, nil)
}

// exitError returns the error of a command that did not end well, as an error.Exec.
// err is what cmd.Wait returned. The data of the error is the exit status when the
// command exited, and nil when a signal ended it. Its message is the text of err
// followed by the tail of the standard error of the command, if the Process
// captured it.
func (p *Process) exitError(err error) error {
	var data vm.Value
	var exitErr *osexec.ExitError
	if errors.As(err, &exitErr) && exitErr.Exited() {
		data = vm.NewInt(int64(exitErr.ExitCode()))
	}
	if p.errSaver != nil {
		err = fmt.Errorf("%w\n%v", err, string(p.errSaver.Bytes()))
	}
	return vm.WrapError(core.ExecErrorType, err, data)
}

// inputLoop transfers data from p.stdin (via p.stdinQueue) to the process's
// stdin (via p.stdinPipe). So it goes like this:
// 1. Read() reads from p.stdin, sends to p.stdinQueue
// 2. inputLoop() receives from p.stdinQueue, writes to p.stdinPipe.
func (p *Process) inputLoop() {
	defer p.wg.Done()
	defer p.stdinPipe.Close()
	defer p.stdinQueue.SignalWantsClose()

	for {
		select {
		case data, ok := <-p.stdinQueue.C:
			if !ok {
				return
			}

			_, err := p.stdinPipe.Write(data.Data)
			if err != nil {
				// The process closed its input pipe. This will be the case for certain
				// programs like `head`. Leaving inputLoop() will trigger
				// SignalWantsClose(), which will tell Read() to close p.stdin.
				return
			}
			ioqueue.ReleaseData(data)

		case <-p.errorQueue.C:
			return
		}
	}
}

func (p *Process) outputLoop() {
	defer p.wg.Done()

	for {
		data := ioqueue.NewData()
		n, err := p.stdoutPipe.Read(data.Data)
		if err != nil {
			if err != io.EOF {
				p.setError(core.IOError(err))
			}
			p.stdoutQueue.Close()
			return
		}
		data.Data = data.Data[:n]
		select {
		case p.stdoutQueue.C <- data:
		case <-p.errorQueue.C:
			return
		}
	}
}

func (p *Process) errLoop() {
	defer p.wg.Done()

	for {
		data := ioqueue.NewData()
		n, err := p.stderrPipe.Read(data.Data)
		if err != nil {
			if err != io.EOF {
				p.setError(core.IOError(err))
			}
			p.stderrQueue.Close()
			return
		}

		data.Data = data.Data[:n]
		select {
		case p.stderrQueue.C <- data:
		case <-p.errorQueue.C:
			return
		}
	}
}

func (p *Process) getError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

// setError records err as the error of the Process and tells the loops to stop. The
// first error wins: a later one replaces only nil (no error yet) and io.EOF (the
// output ended, and the exit status of the command may follow). So the error that
// made the Process kill its command is not replaced by the status of the kill.
//
// Every error of the Process is recorded here, as the site that found it classified
// it: the failure to start (startError), the exit status (exitError), a read error of
// a pipe (core.IOError) and the error of the context (core.ContextError). The error
// of the stdin reader and the one of the stderr writer are recorded as they came.
func (p *Process) setError(err error) {
	p.mu.Lock()
	if p.err == nil || p.err == io.EOF {
		p.err = err
	}
	p.mu.Unlock()
	p.errorQueue.Close()
}

// Close ends the Process: it kills the command if its output has not ended, waits
// for it, and closes the stdin reader. It returns the error of closing the reader,
// which a reader backed by Bag3l code (a stream() of a generator) can raise, and
// nothing else: the status of a command that Close kills is dropped, and it is for
// a Read to return the status of one that ended. A consumer that stops reading and
// closes the Process (a break, an error in the loop that reads it, close(p)) gets
// the error from here, and combines it with the one that it has (vm.CleanupError).
// The Process records it as well (closeStdin), so that the Read that ends the
// Process, and a Read after Close, return it too.
func (p *Process) Close() error {
	if p.closed {
		return nil
	}

	p.closed = true

	if p.vm.ShuttingDown() {
		fmt.Fprintf(
			libio.Stderr(p.vm),
			"WARNING: open process %v created at %v. "+
				"Did you forget to pipe the output?\n",
			p.cmd.Path,
			p.vm.GetFrameInfo(p.crumb),
		)
	}
	p.vm.UnregisterCloser(p)

	// Closing a Process whose output has not ended aborts it, and kills its command.
	// After io.EOF there is nothing to abort: the command is about to exit, and its
	// exit status is the result.
	aborted := p.getError() != io.EOF
	if aborted {
		p.setError(ErrAborted)
	}

	if p.cmd != nil && p.cmd.Process != nil {
		if aborted {
			p.killed = true
			p.cmd.Process.Kill()
		}

		wait := func(ctx context.Context) {
			err := p.cmd.Wait()
			// The status of a command that Close killed is the kill's. It is not an
			// error of the command, and the error that made Close kill it is
			// already recorded.
			if err != nil && !p.killed {
				p.setError(p.exitError(err))
			}
		}

		if p.vm.ShuttingDown() {
			wait(context.Background())
		} else {
			p.vm.Block(wait)
		}
	}

	p.wg.Wait()
	return p.closeStdin()
}

// closeStdin closes the stdin reader, once, and returns the error of the close: nil
// when the reader was closed before, or does not fail. A reader backed by Bag3l code
// (a stream() of a generator) can throw when it is closed. It also records the
// error, for the paths where Read returns it. The Process fails with it then when
// nothing else failed, and otherwise the one that is recorded goes on, as it does
// for setError, with one exception: a fault of the close replaces a recorded error
// that has a type, because a fault is never lost to an error that a try can catch
// (vm.CleanupError). The end of the output (io.EOF) is no error here, as for
// setError, and ErrAborted is a fault, so an error that has a type does not replace
// it. What is returned is the error of the close itself, not what was recorded: the
// caller that gets it has an error of its own to combine it with.
func (p *Process) closeStdin() error {
	if p.stdinClosed {
		return nil
	}
	p.stdinClosed = true
	closeErr := core.CloseReader(p.stdin)
	if closeErr == nil {
		return nil
	}

	p.mu.Lock()
	recorded := p.err
	if recorded == io.EOF {
		recorded = nil
	}
	p.err = vm.CleanupError(recorded, closeErr)
	p.mu.Unlock()
	p.errorQueue.Close()
	return closeErr
}

func (p *Process) Read(b []byte) (written int, err error) {
	defer func() {
		if err != nil {
			p.setError(err)

			// The error of closing the stdin reader is recorded, and the Read that
			// ends the Process returns what is recorded, so the value of Close is
			// not used here: the consumer that closes the Process without reading
			// it again is the one that gets it from Close.
			p.Close()
		}
		err = p.getError()
	}()

	if !p.started {
		err = p.start()
		if err != nil {
			return 0, err
		}
	}

	// There could be stdout left overs to be processed - a block of data received
	// from outputLoop that was not fully consumed by the previous Read call.
	if p.stdoutData != nil {
		n := copy(b, p.stdoutData.Data)
		b = b[n:]
		written += n
		if len(p.stdoutData.Data) == n {
			ioqueue.ReleaseData(p.stdoutData)
			p.stdoutData = nil
		} else {
			p.stdoutData.Data = p.stdoutData.Data[n:]
		}
	}

	// These are the channels we will be selecting from down below. Store them in
	// variables so we can set each to nil individually as we determine that the
	// channel is closed. Sending/Receiving to a nil channel is ignored by the
	// select statement.
	var (
		stdinC  = p.stdinQueue.C
		stderrC = p.stderrQueue.C
		stdoutC = p.stdoutQueue.C
	)

	for written == 0 {
		if err := p.getError(); err != nil {
			return 0, err
		}

		// The process closed both stdout and stderr.
		// There is no more data to read.
		if stdoutC == nil && stderrC == nil {
			break
		}

		// If there is a stdin, ensure we always have enough data read from it to
		// send to the inputLoop.
		stdinQueueClosed, stdinQueueWantsClose := p.stdinQueue.State()
		if p.stdinData == nil && !stdinQueueClosed {
			if stdinQueueWantsClose {
				p.stdinQueue.Close()

				// The error of the close is recorded, and the next turn of this loop
				// returns what is recorded.
				p.closeStdin()
			} else {
				p.stdinData = ioqueue.NewData()
				n, err := p.stdin.Read(p.stdinData.Data)
				if err == nil {
					p.stdinData.Data = p.stdinData.Data[:n]
				} else {
					ioqueue.ReleaseData(p.stdinData)
					p.stdinData = nil
					p.stdinQueue.Close()
					// The error of the read is recorded before the one of the
					// close, so that it wins. The close is recorded, and returned
					// by the next turn of this loop, as above.
					if err != io.EOF {
						p.setError(err)
					}
					p.closeStdin()
				}
			}
		}

		if p.stdinData == nil {
			stdinC = nil
		}

		var ok bool
		var data *ioqueue.Data
		var stderrData *ioqueue.Data

		p.vm.Block(func(ctx context.Context) {
			select {
			case stdinC <- p.stdinData:
				p.stdinData = nil

			case data, ok = <-stdoutC:
				if ok {
					n := copy(b, data.Data)
					written += n
					b = b[n:]
					if len(data.Data) == n {
						ioqueue.ReleaseData(data)
					} else {
						data.Data = data.Data[n:]
						p.stdoutData = data
					}
				} else {
					stdoutC = nil
				}

			case stderrData, ok = <-stderrC:
				if !ok {
					stderrC = nil
				}
			case <-ctx.Done():
				p.setError(core.ContextError(ctx.Err()))
			}
		})

		// Processing the stderr data must happen outside of Block() because it
		// could be reentrant.
		if stderrData != nil {
			_, err := p.stderr.Write(stderrData.Data)
			if err == nil {
				ioqueue.ReleaseData(stderrData)
			} else {
				p.setError(err)
			}
		}
	}

	if written == 0 {
		return 0, io.EOF
	}

	return written, nil
}

// ReadAll reads the process output until EOF and returns it along with the
// process exit code. Unlike Read, a process exiting with a non-zero code is not
// an error.
func (p *Process) ReadAll() ([]byte, int, error) {
	defer p.Close()

	data, err := io.ReadAll(p)
	if err != nil {
		var exitErr *osexec.ExitError
		if !p.killed && errors.As(err, &exitErr) && exitErr.Exited() {
			return data, exitErr.ExitCode(), nil
		}
		return nil, 0, err
	}
	return data, 0, nil
}

// Exec is the implementation of the `$exec` global function, which backs
// exec literals (e.g. e`ls -l`).
var Exec = _exec

func exec0(m *vm.VM, cmd *vm.List) (*Process, error) {
	return exec1(m, nil, cmd)
}

func exec1(m *vm.VM, stdin vm.Reader, cmd *vm.List) (*Process, error) {
	cmdArgs := make([]string, 0, cmd.Len())

	for i := 0; i < cmd.Len(); i++ {
		v := cmd.Get(i)
		if v == nil {
			continue
		}
		switch v := v.(type) {
		case vm.Int, vm.Float, vm.String:
			cmdArgs = append(cmdArgs, v.String())
		default:
			return nil, fmt.Errorf(
				"command argument allowed types are Str, Int and Float, "+
					"but argument #%v is %v",
				i+1, vm.TypeName(v))
		}
	}

	if len(cmdArgs) == 0 {
		return nil, ErrEmptyCommand
	}

	p := newProcess(m, osexec.Command(cmdArgs[0], cmdArgs[1:]...), stdin)
	p.crumb = m.GetFrameCrumb(1)
	m.RegisterCloser(p)

	return p, nil
}

func with_stderr0(m *vm.VM, p *Process, w vm.Writer) (*Process, error) {
	err := p.SetStderr(w)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func with_combined_output0(m *vm.VM, p *Process) (*Process, error) {
	err := p.SetCombinedOutput()
	if err != nil {
		return nil, err
	}
	return p, nil
}

func with_env0(m *vm.VM, p *Process, env []string) (*Process, error) {
	err := p.SetEnv(env)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func with_partial_env0(m *vm.VM, p *Process, env []string) (*Process, error) {
	err := p.SetEnv(slices.Concat(os.Environ(), env))
	if err != nil {
		return nil, err
	}
	return p, nil
}

func with_dir0(m *vm.VM, p *Process, dir string) (*Process, error) {
	err := p.SetDir(dir)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func read_all0(m *vm.VM, p *Process) (string, int64, error) {
	data, exitCode, err := p.ReadAll()
	if err != nil {
		return "", 0, err
	}
	return string(data), int64(exitCode), nil
}

package tui_test

import (
	"fmt"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// terminalLog is the terminal that a sink falls back on: it keeps what was written to it.
type terminalLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *terminalLog) write(stream, text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, stream+": "+text)
}

func (l *terminalLog) got() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// programLog is the program that a sink delivers to: it keeps the messages, and a test may hold Send until
// it opens the gate, as a program that has not started does.
type programLog struct {
	mu   sync.Mutex
	msgs []tea.Msg
	gate chan struct{}
}

func (p *programLog) Send(msg tea.Msg) {
	if p.gate != nil {
		<-p.gate
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.msgs = append(p.msgs, msg)
}

// got returns what the program was sent, as "stream: text", in order, in whatever messages it came.
func (p *programLog) got(t *testing.T) []string {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	var lines []string
	for _, msg := range p.msgs {
		batch, ok := msg.(tui.NotificationMsg)
		require.True(t, ok, "%T", msg)
		for _, n := range batch.Notifications {
			out, ok := n.(client.Output)
			require.True(t, ok, "%T", n)
			lines = append(lines, out.Category+": "+out.Text)
		}
	}
	return lines
}

// The output of a launched debuggee goes where the process of the debugger writes until the program is about
// to start; what is written then is kept, and given to the program first, in order, with what is written after
// it; and when the program has ended it goes to the terminal again.
func TestOutputSinkStates(t *testing.T) {
	var term terminalLog
	var prog programLog
	sink := tui.NewOutputSink(term.write)

	sink.Write("stderr", "a compile error\n") // The debuggee has not been attached to yet.
	require.Equal(t, []string{"stderr: a compile error\n"}, term.got())

	sink.Hold()
	sink.Write("stdout", "one\n")
	sink.Write("stderr", "two\n")
	require.Len(t, term.got(), 1, "what is held is not written")

	sink.Attach(&prog)
	sink.Write("stdout", "three\n")
	require.Equal(t, []string{"stdout: one\n", "stderr: two\n", "stdout: three\n"}, prog.got(t))
	require.Len(t, term.got(), 1, "the program has it all")
	require.Len(t, prog.msgs, 2, "what was held is one message, and each write after it is another")

	sink.Detach()
	sink.Write("stdout", "as it ends\n")
	require.Equal(t, []string{"stderr: a compile error\n", "stdout: as it ends\n"}, term.got())
	require.Len(t, prog.got(t), 3, "the program that has ended is sent nothing")
}

// A program that never ran gets nothing: what was held goes to the terminal when the sink is detached, and
// Attach after that, and without Hold, does nothing.
func TestOutputSinkDetachedBeforeTheProgramRan(t *testing.T) {
	var term terminalLog
	var prog programLog
	sink := tui.NewOutputSink(term.write)
	sink.Attach(&prog) // Not held: nothing to attach.
	sink.Write("stdout", "before\n")

	sink.Hold()
	sink.Write("stdout", "held\n")
	sink.Detach()
	sink.Attach(&prog) // Not held any more.
	sink.Write("stdout", "after\n")

	require.Equal(t, []string{"stdout: before\n", "stdout: held\n", "stdout: after\n"}, term.got())
	require.Empty(t, prog.got(t))
}

// While what was held is being sent, which takes as long as the program takes to start, the writers wait: the
// text that comes then is behind it, and the order of each stream is kept.
func TestOutputSinkKeepsTheOrderWhileAttaching(t *testing.T) {
	var term terminalLog
	prog := programLog{gate: make(chan struct{})}
	sink := tui.NewOutputSink(term.write)
	sink.Hold()
	sink.Write("stdout", "0\n")

	attached := make(chan struct{})
	go func() {
		defer close(attached)
		sink.Attach(&prog)
	}()
	var writers sync.WaitGroup
	writers.Go(func() {
		for i := 1; i <= 50; i++ {
			sink.Write("stdout", fmt.Sprintf("%d\n", i))
		}
	})
	close(prog.gate) // The program starts.
	<-attached
	writers.Wait()

	var want []string
	for i := 0; i <= 50; i++ {
		want = append(want, fmt.Sprintf("stdout: %d\n", i))
	}
	require.Equal(t, want, prog.got(t))
	require.Empty(t, term.got())
}

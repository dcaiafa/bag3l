package tui

import (
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// Sender is where an OutputSink delivers the output: a *tea.Program is one.
type Sender interface {
	Send(msg tea.Msg)
}

// OutputSink is where the output of a debuggee that the debugger launched goes (bag3l --debug): it is
// what the debuggee writes on its standard output and error, which arrives on the pipes of its process and
// not through the session, and which the Output pane takes as it takes the output that the session
// forwards, as client.Output in a NotificationMsg. It is for the goroutines that read the pipes, one for
// each stream, to call Write, and for the owner of the program to move it through its three states:
//
//   - Terminal, which is the first: the program has not started, so the text goes where the process of the
//     debugger writes (the function that NewOutputSink was given). The compile errors of a debuggee that
//     ends before the debugger can attach to it are what arrives then.
//   - Held, after Hold: the program is about to start, and the text is kept, in order, for it. The
//     debuggee writes nothing until the session starts the program, so this is a short time.
//   - Program, after Attach: the text is sent to the program, which was given the text that was held first,
//     and Send waits for the program to take each piece, so a program that writes faster than the screen
//     is drawn is slowed down, and nothing is dropped.
//
// Detach, when the program has ended, makes it Terminal again, with what was held if the program never ran:
// what the debuggee writes as it ends (its deferred calls) goes to the terminal, which the screen has been
// given back to.
type OutputSink struct {
	fallback func(stream, text string)

	mu      sync.Mutex
	state   sinkState
	pending []client.Output
	prog    Sender
}

type sinkState int

const (
	sinkTerminal sinkState = iota
	sinkHeld
	sinkProgram
)

// NewOutputSink returns a sink in the Terminal state, which writes with terminal: it is called with the
// stream ("stdout" or "stderr") and the text, and may be called from several goroutines.
func NewOutputSink(terminal func(stream, text string)) *OutputSink {
	return &OutputSink{fallback: terminal}
}

// Write delivers what the debuggee wrote on a stream: it is the Config.Output of the launcher.
func (s *OutputSink) Write(stream, text string) {
	out := client.Output{Category: stream, Text: text}
	s.mu.Lock()
	switch s.state {
	case sinkHeld:
		s.pending = append(s.pending, out)
		s.mu.Unlock()
	case sinkProgram:
		prog := s.prog
		s.mu.Unlock()
		prog.Send(NotificationMsg{Notifications: []client.Notification{out}})
	default:
		s.mu.Unlock()
		s.fallback(stream, text)
	}
}

// Hold keeps what is written from now on, for the program that Attach is given. It does nothing if the sink
// is not Terminal.
func (s *OutputSink) Hold() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == sinkTerminal {
		s.state = sinkHeld
	}
}

// Attach sends the text that was held to the program, in one message, and from then on whatever is written.
// The program need not be running yet: Send waits for it, which is why a writer that comes while the text is
// sent waits too, and the order is kept. It does nothing if the sink is not Held.
func (s *OutputSink) Attach(prog Sender) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != sinkHeld {
		return
	}
	pending := s.pending
	s.pending = nil
	if len(pending) > 0 {
		held := make([]client.Notification, len(pending))
		for i, out := range pending {
			held[i] = out
		}
		prog.Send(NotificationMsg{Notifications: held})
	}
	s.prog, s.state = prog, sinkProgram
}

// Detach makes the sink Terminal again. What was held and was not sent (the program never ran) is written
// to the terminal.
func (s *OutputSink) Detach() {
	s.mu.Lock()
	pending := s.pending
	s.pending, s.prog, s.state = nil, nil, sinkTerminal
	s.mu.Unlock()
	for _, out := range pending {
		s.fallback(out.Category, out.Text)
	}
}

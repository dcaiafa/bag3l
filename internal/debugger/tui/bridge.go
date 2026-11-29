package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/sanitize"
)

// This file is the bridge from the subscription to the notifications of the session to the
// messages of the program. The standard Bubble Tea way is used: a command that waits for the
// notifications, which the root starts again each time it gets some. A turn of the message loop
// costs a goroutine, an Update and a View, and a program that prints as fast as it can makes
// notifications far faster than that: so a command takes what the session has made meanwhile too,
// up to maxBatch, and the root hands them to the panes one at a time, in order. A subscription
// that the session drops because the program did not keep up (client.ErrLagged) ends the wait, and
// the root subscribes again and has the panes read the state of the session, since what they missed
// is gone.

// maxBatch is the most notifications that one message of the bridge carries: what a burst leaves
// in the buffer of the subscription, which is cut here so that the interface answers the keys
// between the pieces of a long one.
const maxBatch = 256

// NotificationMsg carries notifications of the session from the bridge to the root model, which
// delivers them to the panes, each one by itself, in the order that they come: one, or the several
// that were waiting. A test that has no subscription to wait on sends it itself, and so does the owner
// of the program for what the session does not know: the output of a debuggee that the debugger
// launched, which arrives on the pipes of the process (client.Output, with the category "stdout" or
// "stderr"), and which the Output pane takes as it takes the output that the session forwards. Only
// the bridge's messages make the root wait for the subscription again: one that is sent from outside
// would start one more wait for each, and the waits would take the notifications out of order.
type NotificationMsg struct {
	Notifications []client.Notification

	bridged bool // The bridge made it, taking the notifications from the subscription.
}

// SubscriptionEndedMsg tells the root that the subscription ended: Err is client.ErrLagged if the
// session dropped it, and nil if it was closed (the session ended).
type SubscriptionEndedMsg struct {
	Err error

	gen int // Which subscription of the root it is: an answer for an old one is ignored.
}

// listen returns the command that waits for the next notifications of the subscription, or nil if
// the subscription cannot be waited on (it is nil, or it has no channel). It waits for one, takes
// the ones that are in the buffer then, and returns them all; when the subscription has ended it
// returns that.
func listen(sub Subscription, gen int) tea.Cmd {
	if sub == nil {
		return nil
	}
	ch := sub.C()
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		n, ok := <-ch
		if !ok {
			return SubscriptionEndedMsg{Err: sub.Err(), gen: gen}
		}
		batch := []client.Notification{n}
		for len(batch) < maxBatch {
			select {
			case n, ok = <-ch:
				if !ok {
					// What came before the end is delivered first: the next wait finds the
					// channel closed, and says so.
					return NotificationMsg{Notifications: batch, bridged: true}
				}
				batch = append(batch, n)
			default:
				return NotificationMsg{Notifications: batch, bridged: true}
			}
		}
		return NotificationMsg{Notifications: batch, bridged: true}
	}
}

// sanitizeNotification returns the notification with the text of the debuggee in it made safe to
// show (spec 16.4), which is where a notification becomes a message, once: no pane has to. The
// session's own data is not changed. The text of the output of the program keeps its line breaks,
// since the Output pane makes its lines of it.
func sanitizeNotification(n client.Notification) client.Notification {
	switch n := n.(type) {
	case client.Output:
		n.Category = SanitizeText(n.Category)
		n.Text = sanitize.Text(n.Text)
		return n
	case client.StateChanged:
		n.State = sanitizeState(n.State)
		return n
	case client.Stopped:
		n.Stop = sanitizeStop(n.Stop)
		n.Err = sanitizeError(n.Err)
		return n
	case client.WatchpointRemoved:
		b := n.Breakpoint
		b.File, b.Function, b.Address = SanitizeText(b.File), SanitizeText(b.Function), SanitizeText(b.Address)
		b.Expr, b.Description, b.Message = SanitizeText(b.Expr), SanitizeText(b.Description), SanitizeText(b.Message)
		b.Bound.File, b.Bound.Address = SanitizeText(b.Bound.File), SanitizeText(b.Bound.Address)
		n.Breakpoint, n.Reason = b, SanitizeText(n.Reason)
		return n
	case client.Disconnected:
		n.Err = sanitizeError(n.Err)
		return n
	}
	return n
}

func sanitizeState(st client.RunState) client.RunState {
	st.Stop = sanitizeStop(st.Stop)
	st.Err = sanitizeError(st.Err)
	return st
}

// sanitizeStop returns the stop with its text made safe. It copies what it changes.
func sanitizeStop(info client.StopInfo) client.StopInfo {
	info.Reason = SanitizeText(info.Reason)
	info.Description = SanitizeText(info.Description)
	info.Text = SanitizeText(info.Text)
	if info.Exception != nil {
		x := *info.Exception
		x.Filter = client.ErrorFilter(SanitizeText(string(x.Filter)))
		x.Message = SanitizeText(x.Message)
		info.Exception = &x
	}
	info.Changes = slices.Clone(info.Changes)
	for i, c := range info.Changes {
		c.Expr = SanitizeText(c.Expr)
		c.Old.Value, c.Old.Type = SanitizeText(c.Old.Value), SanitizeText(c.Old.Type)
		c.New.Value, c.New.Type = SanitizeText(c.New.Value), SanitizeText(c.New.Type)
		info.Changes[i] = c
	}
	return info
}

// sanitizedError is an error whose text is made safe, and that still wraps the one it is made of,
// so that errors.Is and errors.As find what they looked for.
type sanitizedError struct {
	err  error
	text string
}

func (e *sanitizedError) Error() string { return e.text }
func (e *sanitizedError) Unwrap() error { return e.err }

// sanitizeError returns err with a text that is safe to show: err itself if it already is.
func sanitizeError(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	safe := SanitizeText(text)
	if safe == text {
		return err
	}
	return &sanitizedError{err: err, text: safe}
}

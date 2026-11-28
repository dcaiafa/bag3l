package client

import (
	"context"
	"errors"
	"net"
	"time"
)

const (
	// defaultBusyRetries is Config.BusyRetries when it is zero: with the default delay
	// the retries span between 8 and 16 seconds, about as long as a peer that is still
	// authenticating can hold the debuggee's one slot (10 seconds, spec 5).
	defaultBusyRetries = 10

	// defaultBusyDelay is Config.BusyDelay when it is not positive.
	defaultBusyDelay = 250 * time.Millisecond
)

// Config is the input to Connect. It is not retained.
type Config struct {
	// Addr is where the debuggee listens, in the form of --debug-listen (spec 4):
	// PORT, :PORT, HOST:PORT or unix:PATH. A bare port, an empty host and localhost
	// are the IPv4 loopback, as they are for the debuggee. Exactly one of Addr and
	// Dial is required.
	Addr string

	// Dial opens the transport, instead of dialing Addr. It is a seam for tests that
	// run over memory: a testing/synctest bubble cannot advance time while a goroutine
	// waits on a real socket. It is called once for each attempt to connect.
	Dial func(ctx context.Context) (net.Conn, error)

	// Token is the session token of the debuggee (spec 5). Required: it is sent to
	// whatever listens at Addr.
	Token string

	// StopOnEntry asks the debuggee to stop at the first statement, if the program
	// has not started (spec 13.1).
	StopOnEntry bool

	// ForwardOutput asks for what the program writes as output events (spec 13.1).
	ForwardOutput bool

	// BusyRetries is how many times Connect tries again, after the first attempt, when
	// the debuggee refuses it with "busy" because another client holds its one slot
	// (spec 5). Zero means 10, and a negative number means no retry. When they are
	// used up Connect fails with an error that wraps ErrBusy.
	BusyRetries int

	// BusyDelay is the wait before the first retry, which is a random time between
	// half of it and all of it, so that clients that were refused together do not
	// come back together. Each retry waits for twice as long as the one before,
	// up to eight times BusyDelay. Zero (or a negative duration) means 250 ms.
	BusyDelay time.Duration
}

// validate checks what Connect needs of the configuration.
func (c *Config) validate() error {
	if (c.Addr == "") == (c.Dial == nil) {
		return errors.New("client: exactly one of Addr and Dial is required")
	}
	if c.Token == "" {
		return errors.New("client: no token")
	}
	return nil
}

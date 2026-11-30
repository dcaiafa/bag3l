package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// maxBusyDoublings bounds how many times the wait between two retries doubles: it
// ends up at eight times Config.BusyDelay.
const maxBusyDoublings = 3

// Connect opens a connection to the debuggee that cfg says, and does what spec 13.1
// has the client do before it configures the debuggee: it sends initialize, then
// attach with the token, and waits for the initialized event. Then it asks
// bag3l/status and checks that the debuggee speaks the protocol version that this
// client does (spec 13.5): if it does not, the connection is closed, without a
// disconnect, so that the debuggee is as it was, and the error is a *VersionError.
//
// A debuggee that refuses the connection with "busy", because another client holds
// its one slot (spec 5), is tried again, after a wait that is random between half of
// the delay and all of it and doubles with every retry (see Config.BusyRetries and
// Config.BusyDelay), until it lets the client in or the retries are used up: then the
// error wraps ErrBusy. A wrong token fails with an error that wraps ErrAuthFailed,
// and is not retried. ctx bounds the whole of it, the waits included.
//
// The debuggee is attached when Connect returns, and the program is not started or
// resumed: the client sets what it wants (breakpoints) and then calls
// ConfigurationDone, as the debuggee waits for it to (spec 13.1). The connection has
// to be closed with Close or Detach.
func Connect(ctx context.Context, cfg Config) (*Conn, error) {
	err := cfg.validate()
	if err != nil {
		return nil, err
	}
	retries := cfg.BusyRetries
	switch {
	case retries == 0:
		retries = defaultBusyRetries
	case retries < 0:
		retries = 0
	}
	delay := cfg.BusyDelay
	if delay <= 0 {
		delay = defaultBusyDelay
	}

	for attempt := 0; ; attempt++ {
		c, connErr := connectOnce(ctx, &cfg)
		if connErr == nil {
			return c, nil
		}
		if !errors.Is(connErr, ErrBusy) {
			return nil, connErr
		}
		if attempt >= retries {
			if attempt == 0 {
				return nil, connErr
			}
			return nil, fmt.Errorf("%w (still busy after %d attempts)", connErr, attempt+1)
		}
		sleepErr := sleep(ctx, busyWait(delay, attempt))
		if sleepErr != nil {
			return nil, fmt.Errorf("%w (the debuggee was busy: %w)", sleepErr, connErr)
		}
	}
}

// busyWait is the wait before retry number retry (from 0): delay doubled once for
// each retry before it, up to maxBusyDoublings, and then a random time between half
// of it and all of it.
func busyWait(delay time.Duration, retry int) time.Duration {
	d := delay
	for range min(retry, maxBusyDoublings) {
		d *= 2
	}
	half := d / 2
	return half + rand.N(d-half)
}

// sleep waits for d, or until ctx is done, and returns its error then.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// connectOnce is one attempt: it opens the transport and does the handshake over it.
func connectOnce(ctx context.Context, cfg *Config) (*Conn, error) {
	nc, err := dialTransport(ctx, cfg)
	if err != nil {
		return nil, err
	}
	c := newConn(nc)
	err = c.handshake(ctx, cfg)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// dialTransport opens the transport to the debuggee.
func dialTransport(ctx context.Context, cfg *Config) (net.Conn, error) {
	if cfg.Dial != nil {
		return cfg.Dial(ctx)
	}
	network, address, err := parseAddr(cfg.Addr)
	if err != nil {
		return nil, err
	}

	// A debuggee that disappears without a trace (a network cut, a machine that went
	// away) is found in about 25 seconds, as the debuggee finds a client that does.
	dialer := net.Dialer{KeepAliveConfig: net.KeepAliveConfig{
		Enable:   true,
		Idle:     10 * time.Second,
		Interval: 5 * time.Second,
		Count:    3,
	}}
	nc, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, fmt.Errorf("client: connecting to %s: %w", cfg.Addr, err)
	}
	return nc, nil
}

// handshake is the opening of a session (spec 13.1) and the check of the protocol
// version.
func (c *Conn) handshake(ctx context.Context, cfg *Config) error {
	initResp, err := callAs[*dap.InitializeResponse](ctx, c, &dap.InitializeRequest{
		Request: dapwire.RequestHeader("initialize"),
		Arguments: dap.InitializeRequestArguments{
			ClientID:        "bag3l",
			ClientName:      "bag3l debugger",
			AdapterID:       "bag3l",
			LinesStartAt1:   true,
			ColumnsStartAt1: true,
			PathFormat:      "path",
		},
	})
	if err != nil {
		return err
	}
	c.caps = initResp.Body

	// The sources are always asked of the debuggee (spec 14): a session behaves the
	// same whether or not the client has the files.
	raw, err := json.Marshal(dapwire.AttachArguments{
		Token:            cfg.Token,
		StopOnEntry:      cfg.StopOnEntry,
		ForwardOutput:    cfg.ForwardOutput,
		SourceReferences: true,
	})
	if err != nil {
		return fmt.Errorf("client: encoding the attach arguments: %w", err)
	}
	_, err = callAs[*dap.AttachResponse](ctx, c, &dap.AttachRequest{
		Request:   dapwire.RequestHeader("attach"),
		Arguments: raw,
	})
	if err != nil {
		return err
	}

	// The initialized event comes right behind the response.
	select {
	case <-c.initialized:
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.Err()
	}

	status, err := c.Status(ctx)
	if err != nil {
		return fmt.Errorf("client: checking the protocol version: %w", err)
	}
	if status.ProtocolVersion != dapwire.ProtocolVersion {
		return &VersionError{
			Debuggee:  status.ProtocolVersion,
			Client:    dapwire.ProtocolVersion,
			VMVersion: status.VMVersion,
		}
	}
	return nil
}

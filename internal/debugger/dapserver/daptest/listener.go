package daptest

import (
	"fmt"
	"net"
	"sync"
	"sync/atomic"
)

// backlog is how many connections wait to be accepted before Dial blocks, like
// the queue of a real listener.
const backlog = 32

// Listener is an in-memory net.Listener whose connections are net.Pipe pairs. It
// is for servers under test, in two ways: nothing touches the network, and, since
// a pipe and a channel block durably, a server over it runs in a testing/synctest
// bubble, where its timers (the pause after a failed attempt, the pre-auth
// deadline) are fake and cost no time. A real socket is not durably blocking, so a
// bubble cannot advance time while the server waits on one.
//
// Create it, like everything else in a bubble, inside the bubble.
type Listener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
	dials atomic.Int64
}

// NewListener returns a listener with nothing waiting to be accepted.
func NewListener() *Listener {
	return &Listener{conns: make(chan net.Conn, backlog), done: make(chan struct{})}
}

// Accept returns the next connection that was dialed, or net.ErrClosed once the
// listener is closed.
func (l *Listener) Accept() (net.Conn, error) {
	select {
	case nc := <-l.conns:
		return nc, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

// Close makes Accept, and every later Dial, fail. Connections that were dialed and
// not accepted are closed.
func (l *Listener) Close() error {
	l.once.Do(func() {
		close(l.done)
		for {
			select {
			case nc := <-l.conns:
				nc.Close()
			default:
				return
			}
		}
	})
	return nil
}

// Addr returns an address that is not a TCP address.
func (l *Listener) Addr() net.Addr { return pipeAddr("pipe") }

// Dial returns the client's end of a new connection, and queues the server's end
// for Accept. It returns at once, as connecting to a real listener does, whether or
// not the server has accepted. The two ends have distinct, readable addresses
// ("client-N" for the peer as the server sees it).
func (l *Listener) Dial() net.Conn {
	nc, _ := l.dial(nil)
	return nc
}

// DialTapped is Dial with the writes of both ends recorded in tr.
func (l *Listener) DialTapped(tr *Transcript) net.Conn {
	nc, _ := l.dial(tr)
	return nc
}

func (l *Listener) dial(tr *Transcript) (net.Conn, error) {
	n := l.dials.Add(1)
	cs, ss := net.Pipe()
	var client, server net.Conn = &addrConn{Conn: cs, remote: pipeAddr("server")},
		&addrConn{Conn: ss, remote: pipeAddr(fmt.Sprintf("client-%d", n))}
	if tr != nil {
		client = Tap(client, tr, ToServer)
		server = Tap(server, tr, ToClient)
	}
	select {
	case l.conns <- server:
		return client, nil
	case <-l.done:
		cs.Close()
		ss.Close()
		return nil, net.ErrClosed
	}
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

// addrConn is a connection with a remote address of our choosing: net.Pipe's is
// always "pipe".
type addrConn struct {
	net.Conn
	remote net.Addr
}

func (c *addrConn) RemoteAddr() net.Addr { return c.remote }

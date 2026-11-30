// Command dapproxy sits between a DAP client and a debuggee for evaluation E6
// (docs/debugger_notes/E6.md). It forwards every byte unchanged, writes each frame to the
// log with its direction and time, and checks each frame against the JSON schema of DAP
// (internal/debugger/dapserver/daptest/dapschema). It is how the session of a client that
// is not ours is recorded, and checked, without the client's help.
//
// The log has one line for each frame, ">>" for what the client sent and "<<" for what
// the debuggee sent, and a line that starts with "!!" after the frame that has a problem. On
// SIGINT or SIGTERM it writes a summary, and exits with status 1 if any frame had a problem.
//
//	dapproxy -listen 127.0.0.1:4711 -target 127.0.0.1:41253 > wire.log
//	dapproxy -listen unix:/tmp/proxy.sock -target unix:/tmp/debuggee.sock > wire.log
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest/dapschema"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:4711", "address to accept the client on: HOST:PORT or unix:PATH")
	target := flag.String("target", "", "address of the debuggee (required): HOST:PORT or unix:PATH")
	flag.Parse()
	if *target == "" {
		fmt.Fprintln(os.Stderr, "dapproxy: -target is required")
		os.Exit(2)
	}

	schema, err := dapschema.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "dapproxy: %v\n", err)
		os.Exit(2)
	}
	network, address := splitAddress(*listen)
	ln, err := net.Listen(network, address)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dapproxy: %v\n", err)
		os.Exit(2)
	}

	p := &proxy{target: *target, schema: schema, start: time.Now(), out: os.Stdout}
	p.logf("# dapproxy: listening on %s, forwarding to %s", ln.Addr(), *target)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	var conns sync.WaitGroup
	for {
		client, err := ln.Accept()
		if err != nil {
			break // The listener was closed by a signal.
		}
		conns.Go(func() { p.serve(client) })
	}
	// A connection that is still open belongs to a client that has not hung up: the summary
	// is of what has been seen, and the process does not wait for it.
	os.Exit(p.summarize())
}

// splitAddress returns the network and the address that net.Listen and net.Dial take for an
// address of the form HOST:PORT or unix:PATH.
func splitAddress(addr string) (network, address string) {
	path, ok := strings.CutPrefix(addr, "unix:")
	if ok {
		return "unix", path
	}
	return "tcp", addr
}

type proxy struct {
	target string
	schema *dapschema.Schema
	start  time.Time

	mu     sync.Mutex // Serializes the log, and guards the counters.
	out    io.Writer
	frames map[string]int
	bad    int
	tally  dapschema.Tally
}

func (p *proxy) logf(format string, args ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.out, format+"\n", args...)
}

// stamp returns the time since the start, for the log.
func (p *proxy) stamp() string {
	return fmt.Sprintf("+%7.3fs", time.Since(p.start).Seconds())
}

func (p *proxy) serve(client net.Conn) {
	defer client.Close()
	network, address := splitAddress(p.target)
	server, err := net.Dial(network, address)
	if err != nil {
		p.logf("%s # cannot connect to the debuggee: %v", p.stamp(), err)
		return
	}
	defer server.Close()
	p.logf("%s # client %s connected", p.stamp(), client.RemoteAddr())

	var wg sync.WaitGroup
	wg.Go(func() { p.pump(server, client, ">>") })
	wg.Go(func() { p.pump(client, server, "<<") })
	wg.Wait()
	p.logf("%s # client %s disconnected", p.stamp(), client.RemoteAddr())
}

// pump copies src to dst without changing a byte, and gives a copy of what it copies to the
// reader of frames.
func (p *proxy) pump(dst, src net.Conn, dir string) {
	pr, pw := io.Pipe()
	var done sync.WaitGroup
	done.Go(func() { p.record(dir, pr) })

	_, _ = io.Copy(io.MultiWriter(dst, pw), src)
	_ = pw.Close()
	done.Wait()
	half, ok := dst.(interface{ CloseWrite() error })
	if ok {
		_ = half.CloseWrite() // Pass on the end of the stream.
	}
}

// record reads the frames of a stream, logs them and checks them.
func (p *proxy) record(dir string, r io.Reader) {
	reader := dapwire.NewReader(r)
	for {
		body, err := reader.ReadFrame(dapwire.MaxBody)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				p.logf("%s %s !! framing: %v", p.stamp(), dir, err)
			}
			_, _ = io.Copy(io.Discard, r) // The copy must never block on a reader that gave up.
			return
		}

		res := p.schema.Check(body)
		p.tally.Add(res)
		p.mu.Lock()
		if p.frames == nil {
			p.frames = make(map[string]int)
		}
		p.frames[dir]++
		if !res.OK() {
			p.bad++
		}
		fmt.Fprintf(p.out, "%s %s %s\n", p.stamp(), dir, body)
		if !res.OK() {
			fmt.Fprintf(p.out, "%s !! %v\n", p.stamp(), res)
		}
		p.mu.Unlock()
	}
}

// summarize writes what was seen, and returns the exit status.
func (p *proxy) summarize() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.out, "# summary: %d frames from the client, %d from the debuggee, %d with a problem\n",
		p.frames[">>"], p.frames["<<"], p.bad)
	fmt.Fprintf(p.out, "# checked against the schema:\n")
	for line := range strings.Lines(p.tally.Table()) {
		fmt.Fprintf(p.out, "#   %s", line)
	}
	notes := p.tally.Notes()
	if notes != "" {
		fmt.Fprintf(p.out, "# values outside an open enumeration:\n")
		for line := range strings.Lines(notes) {
			fmt.Fprintf(p.out, "#   %s", line)
		}
	}
	if p.bad > 0 {
		return 1
	}
	return 0
}

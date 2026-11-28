package dapserver_test

import (
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/stretchr/testify/require"
)

// Each form of ADDR parses to the address that spec 4 documents.
func TestParseAddress(t *testing.T) {
	abs := func(p string) string {
		a, err := filepath.Abs(p)
		require.NoError(t, err)
		return a
	}

	tests := []struct {
		in       string
		want     string // String(): the address as the startup line prints it.
		network  string
		loopback bool
	}{
		// PORT and :PORT are the IPv4 loopback, never all interfaces.
		{"4711", "127.0.0.1:4711", "tcp4", true},
		{":4711", "127.0.0.1:4711", "tcp4", true},
		{"0", "127.0.0.1:0", "tcp4", true},
		{":0", "127.0.0.1:0", "tcp4", true},
		{"65535", "127.0.0.1:65535", "tcp4", true},
		{"0004711", "127.0.0.1:4711", "tcp4", true},

		// localhost is the IPv4 loopback, not resolved, in any case.
		{"localhost:4711", "127.0.0.1:4711", "tcp4", true},
		{"LocalHost:4711", "127.0.0.1:4711", "tcp4", true},
		{"localhost:0", "127.0.0.1:0", "tcp4", true},

		// Loopback literals bind as written.
		{"127.0.0.1:4711", "127.0.0.1:4711", "tcp4", true},
		{"127.0.0.2:4711", "127.0.0.2:4711", "tcp4", true},
		{"[::1]:4711", "[::1]:4711", "tcp6", true},
		{"[::ffff:127.0.0.1]:4711", "127.0.0.1:4711", "tcp4", true}, // The IPv4 address it maps.

		// Anything else binds that address, and is not loopback.
		{"0.0.0.0:4711", "0.0.0.0:4711", "tcp4", false},
		{"[::]:4711", "[::]:4711", "tcp6", false},
		{"192.168.1.5:4711", "192.168.1.5:4711", "tcp4", false},
		{"10.0.0.1:0", "10.0.0.1:0", "tcp4", false},
		{"[2001:db8::1]:80", "[2001:db8::1]:80", "tcp6", false},
		{"[fe80::1%eth0]:4711", "[fe80::1%eth0]:4711", "tcp6", false},

		// A name other than localhost is allowed, is resolved by the listener, and
		// is not known to be loopback.
		{"myhost:4711", "myhost:4711", "tcp", false},
		{"my-host_1.example.com:0", "my-host_1.example.com:0", "tcp", false},
		{"localhost.localdomain:4711", "localhost.localdomain:4711", "tcp", false},

		// A Unix socket: the path, made absolute and clean.
		{"unix:/tmp/dbg.sock", "unix:/tmp/dbg.sock", "unix", false},
		{"unix:/tmp/../tmp/dbg.sock", "unix:/tmp/dbg.sock", "unix", false},
		{"unix:rel/dbg.sock", "unix:" + abs("rel/dbg.sock"), "unix", false},
		{"unix:///tmp/dbg.sock", "unix:/tmp/dbg.sock", "unix", false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			addr, err := dapserver.ParseAddress(tt.in)
			require.NoError(t, err)
			require.Equal(t, tt.want, addr.String())
			require.Equal(t, tt.network, addr.Network())
			require.Equal(t, tt.loopback, addr.Loopback())
			require.Equal(t, tt.network == "unix", addr.IsUnix())

			// What String says parses back to the same address.
			again, err := dapserver.ParseAddress(addr.String())
			require.NoError(t, err)
			require.Equal(t, addr, again)
		})
	}
}

func TestParseAddressAccessors(t *testing.T) {
	addr, err := dapserver.ParseAddress("[::1]:4711")
	require.NoError(t, err)
	require.Equal(t, "::1", addr.Host())
	require.Equal(t, 4711, addr.Port())
	require.Empty(t, addr.Path())

	addr, err = dapserver.ParseAddress("unix:/tmp/s")
	require.NoError(t, err)
	require.Equal(t, "/tmp/s", addr.Path())
	require.Empty(t, addr.Host())
}

// What is not an address is refused with an error that says what is wrong.
func TestParseAddressErrors(t *testing.T) {
	tests := []struct {
		in   string
		want string // A part of the message.
	}{
		{"", "empty address"},
		{"localhost", "missing port"},
		{"myhost", "missing port"},
		{"[::1]", "missing port"},
		{"4711x", "missing port"},
		{"host:", "missing port"},
		{"::1:4711", "brackets"},
		{"host:http", "invalid port"},
		{"host:-1", "invalid port"},
		{"host:+80", "invalid port"},
		{"host:0x50", "invalid port"},
		{"host:65536", "invalid port"},
		{"70000", "invalid port"},
		{"host:99999999999999999999", "invalid port"},
		{"host:1.5", "invalid port"},
		{"999.1.1.1:80", "invalid IP address"},
		{"127.0.0.256:80", "invalid IP address"},
		{"1.2.3:80", "invalid IP address"},
		{"bad host:80", "invalid host"},
		{"ho$t:80", "invalid host"},
		{"[bad host]:80", "invalid host"},
		{"unix:", "no path"},
		{"unix:@abstract", "abstract sockets are not supported"},
		{"unix:/tmp/dir/", "ends with a slash"},
		{"unix:/tmp/a\x00b", "NUL"},
		{strings.Repeat("a", 300) + ":80", "invalid host"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			_, err := dapserver.ParseAddress(tt.in)
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.want)
		})
	}
}

// The forms that open a TCP listener bind where the table says, with a real port
// when 0 is asked for, and Addr reports it. The IPv6 forms run where the machine
// has IPv6 loopback.
func TestNewBindsTheDocumentedAddress(t *testing.T) {
	tests := []struct {
		in       string
		wantIP   net.IP
		wantZone string
		ipv6     bool
		warn     bool
	}{
		{in: "0", wantIP: net.IPv4(127, 0, 0, 1)},
		{in: ":0", wantIP: net.IPv4(127, 0, 0, 1)},
		{in: "localhost:0", wantIP: net.IPv4(127, 0, 0, 1)},
		{in: "127.0.0.1:0", wantIP: net.IPv4(127, 0, 0, 1)},
		{in: "[::1]:0", wantIP: net.IPv6loopback, ipv6: true},
		{in: "0.0.0.0:0", wantIP: net.IPv4zero, warn: true},
		{in: "[::]:0", wantIP: net.IPv6unspecified, ipv6: true, warn: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if tt.ipv6 {
				probe, err := net.Listen("tcp6", "[::1]:0")
				if err != nil {
					t.Skipf("no IPv6 loopback on this machine: %v", err)
				}
				probe.Close()
			}
			stderr := &syncBuffer{}
			srv, err := dapserver.New(dapserver.Config{
				Engine: newFakeEngine(debugger.StateWaiting),
				Addr:   tt.in,
				Stderr: stderr,
			})
			require.NoError(t, err)
			defer srv.Close()

			tcp, ok := srv.Addr().(*net.TCPAddr)
			require.True(t, ok, "%T", srv.Addr())
			require.True(t, tt.wantIP.Equal(tcp.IP), "bound %v, want %v", tcp.IP, tt.wantIP)
			require.NotZero(t, tcp.Port, "port 0 must be resolved to the real port")

			// Nothing is printed until Start, and then the warning is for a non-loopback
			// address only.
			require.Empty(t, stderr.String())
			require.NoError(t, srv.Start())
			lines := stderr.Lines()
			if tt.warn {
				require.Len(t, lines, 2, "%q", lines)
				require.Contains(t, lines[0], "warning")
				require.Contains(t, lines[0], "not a loopback address")
			} else {
				require.Len(t, lines, 1, "%q", lines)
			}
		})
	}
}

// A port that is taken, and an address that is not a local one, fail in New, with
// the address in the message, before anything runs.
func TestNewFailsForAnAddressThatCannotBeBound(t *testing.T) {
	taken, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer taken.Close()

	_, err = dapserver.New(dapserver.Config{
		Engine: newFakeEngine(debugger.StateWaiting),
		Addr:   taken.Addr().String(),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), taken.Addr().String())

	_, err = dapserver.New(dapserver.Config{
		Engine: newFakeEngine(debugger.StateWaiting),
		Addr:   "203.0.113.1:0", // TEST-NET-3: not an address of this machine.
	})
	require.Error(t, err)
}

func TestNewRejectsAnInvalidConfiguration(t *testing.T) {
	engine := newFakeEngine(debugger.StateWaiting)
	tests := []struct {
		name string
		cfg  dapserver.Config
		want string
	}{
		{"no engine", dapserver.Config{Addr: "0"}, "no engine"},
		{"neither address nor listener", dapserver.Config{Engine: engine}, "exactly one"},
		{"an address that does not parse", dapserver.Config{Engine: engine, Addr: "localhost"}, "missing port"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := dapserver.New(tt.cfg)
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.want)
		})
	}
}

package dapserver

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
)

// Address is a parsed ADDR, the argument of --debug-listen (spec 4): where the
// debug API listens. Build one with ParseAddress.
type Address struct {
	network  string
	host     string
	port     int
	path     string
	loopback bool
}

// ParseAddress parses ADDR as the user typed it. It is a pure function: it does
// not look at the network, the file system (except for the working directory,
// to make a relative socket path absolute) or the name service.
//
//	PORT, :PORT                           127.0.0.1:PORT
//	localhost:PORT                        127.0.0.1:PORT
//	127.0.0.1:PORT                        that address
//	[::1]:PORT                            that address
//	HOST:PORT (an IP literal)             that address: the wildcards 0.0.0.0 and
//	                                      [::] and the address of a LAN interface
//	                                      are not loopback
//	HOST:PORT (a name other than          that name, resolved when the listener is
//	localhost)                            opened; not known to be loopback
//	unix:PATH                             a Unix domain socket at PATH
//
// PORT is a decimal number from 0 to 65535, and 0 asks for a free port. A bare
// PORT or an empty host never means "all interfaces": it is the IPv4 loopback.
//
// localhost is not resolved. It is the IPv4 loopback address, 127.0.0.1, and
// nothing else: a name can resolve to both families, or, in a damaged hosts file,
// to an address that is not loopback at all, and the spec says that localhost
// binds loopback. A client that wants IPv6 spells it [::1]:PORT. The match is
// case-insensitive, as host names are.
//
// An IPv4-mapped IPv6 literal such as [::ffff:127.0.0.1] is the IPv4 address it
// maps. A literal with a zone ([fe80::1%eth0]) keeps it.
//
// An IP literal binds exactly the family it is written in: 0.0.0.0:PORT binds
// IPv4 only, and [::]:PORT binds IPv6 (and IPv4 too, where the system makes IPv6
// sockets dual-stack, which is Go's and Linux's default).
//
// A Unix socket path is made absolute, so that the startup line and clients
// do not depend on the working directory of whoever reads it, and cleaned. The
// abstract namespace (a path that starts with @) is refused: an abstract socket
// has no file, so no mode, and anyone on the host could connect to it.
//
// The errors say what is wrong with the address.
func ParseAddress(s string) (Address, error) {
	if s == "" {
		return Address{}, errors.New("empty address: use PORT, HOST:PORT or unix:PATH")
	}

	path, isUnix := strings.CutPrefix(s, "unix:")
	if isUnix {
		return parseUnixPath(path)
	}

	if isDigits(s) {
		port, err := parsePort(s)
		if err != nil {
			return Address{}, err
		}
		return loopbackV4(port), nil
	}

	host, portText, err := net.SplitHostPort(s)
	if err != nil {
		return Address{}, splitError(s, err)
	}
	port, err := parsePort(portText)
	if err != nil {
		return Address{}, err
	}
	if host == "" {
		return loopbackV4(port), nil
	}
	if strings.EqualFold(host, "localhost") {
		return loopbackV4(port), nil
	}

	ip, err := netip.ParseAddr(host)
	if err != nil {
		return parseHostName(host, port)
	}
	if ip.Is4In6() {
		ip = ip.Unmap()
	}
	network := "tcp6"
	if ip.Is4() {
		network = "tcp4"
	}
	return Address{network: network, host: ip.String(), port: port, loopback: ip.IsLoopback()}, nil
}

func loopbackV4(port int) Address {
	return Address{network: "tcp4", host: "127.0.0.1", port: port, loopback: true}
}

func parseUnixPath(path string) (Address, error) {
	if path == "" {
		return Address{}, errors.New("unix: address has no path: use unix:PATH")
	}
	if strings.HasPrefix(path, "@") {
		return Address{}, errors.New("unix: abstract sockets are not supported: they have no file mode, so anyone on the host could connect")
	}
	if strings.ContainsRune(path, 0) {
		return Address{}, errors.New("unix: socket path contains a NUL byte")
	}
	if strings.HasSuffix(path, "/") {
		return Address{}, fmt.Errorf("unix: socket path %q ends with a slash: it must name a file", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Address{}, fmt.Errorf("unix: socket path %q: %w", path, err)
	}
	return Address{network: "unix", path: abs}, nil
}

func parseHostName(host string, port int) (Address, error) {
	if len(host) > 253 {
		return Address{}, fmt.Errorf("invalid host %q: longer than 253 bytes", host)
	}
	if strings.Trim(host, "0123456789.") == "" {
		// Digits and dots only: a mistyped IPv4 address, not a name that anyone has.
		return Address{}, fmt.Errorf("invalid IP address %q", host)
	}
	for _, r := range host {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_'
		if !ok {
			return Address{}, fmt.Errorf("invalid host %q: not an IP address (IPv6 needs brackets: [::1]:PORT) or a host name", host)
		}
	}
	return Address{network: "tcp", host: host, port: port}, nil
}

// splitError turns the error of net.SplitHostPort into one that says what to type.
func splitError(s string, err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "missing port"):
		return fmt.Errorf("invalid address %q: missing port: use PORT, HOST:PORT or unix:PATH", s)
	case strings.Contains(msg, "too many colons"):
		return fmt.Errorf("invalid address %q: an IPv6 address needs brackets: [::1]:PORT", s)
	default:
		return fmt.Errorf("invalid address %q: %v", s, err)
	}
}

func parsePort(s string) (int, error) {
	if s == "" {
		return 0, errors.New("invalid address: missing port")
	}
	if !isDigits(s) {
		return 0, fmt.Errorf("invalid port %q: it must be a number from 0 to 65535", s)
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid port %q: it must be a number from 0 to 65535", s)
	}
	return int(n), nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Network returns the network to listen on: "tcp4", "tcp6" or "unix", or "tcp"
// for a host name, which is resolved when the listener is opened.
func (a Address) Network() string { return a.network }

// IsUnix reports whether the address is a Unix domain socket.
func (a Address) IsUnix() bool { return a.network == "unix" }

// Host returns the host of a TCP address: an IP literal, a host name, or
// "127.0.0.1" for the forms that mean the loopback. It is empty for a Unix
// socket.
func (a Address) Host() string { return a.host }

// Port returns the port of a TCP address, 0 meaning a free one.
func (a Address) Port() int { return a.port }

// Path returns the absolute path of a Unix socket, and "" for a TCP address.
func (a Address) Path() string { return a.path }

// Loopback reports whether the address is known to be a loopback address: the
// forms that mean it, and an IP literal that is. It is false for a wildcard, for
// any other IP address, and for a host name other than localhost, which only
// the listener can resolve. A Unix socket is not a network address: it is not
// loopback in this sense, and the server does not warn about it, because its
// mode protects it.
func (a Address) Loopback() bool { return a.loopback }

// String returns the address in the form that --debug-listen and `bag3l --debug-attach`
// take: HOST:PORT, with an IPv6 host in brackets, or unix:PATH.
func (a Address) String() string {
	if a.network == "unix" {
		return "unix:" + a.path
	}
	return net.JoinHostPort(a.host, strconv.Itoa(a.port))
}

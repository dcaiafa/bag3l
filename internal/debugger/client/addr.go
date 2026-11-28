package client

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// loopback is the address that the forms that mean the loopback stand for.
const loopback = "127.0.0.1"

// parseAddr turns an ADDR, as the user types it (spec 4), into the network and the
// address that net.Dialer takes. It does not look at the network or the file
// system. The forms are those of --debug-listen, which the debuggee prints in its
// startup line:
//
//	PORT, :PORT, localhost:PORT           127.0.0.1:PORT
//	HOST:PORT                             that address (an IP literal, or a name that the dialer resolves)
//	unix:PATH                             a Unix domain socket
//
// localhost is not resolved: the debuggee binds 127.0.0.1 for it and nothing else,
// and a name that resolves to ::1 first would send the token to whatever listens
// there. The abstract namespace (unix:@NAME) is refused, as the debuggee refuses to
// listen on it: it has no file mode, so anyone on the host could be the peer.
func parseAddr(addr string) (network, address string, err error) {
	path, isUnix := strings.CutPrefix(addr, "unix:")
	if isUnix {
		switch {
		case path == "":
			return "", "", errors.New("client: the unix address has no path: use unix:PATH")
		case strings.HasPrefix(path, "@"):
			return "", "", errors.New("client: abstract Unix sockets are not supported: they have no file mode, so anyone on the host could be the peer")
		}
		return "unix", path, nil
	}

	if isDigits(addr) {
		return "tcp", net.JoinHostPort(loopback, addr), nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", "", fmt.Errorf("client: invalid address %q: use PORT, HOST:PORT or unix:PATH", addr)
	}
	if host == "" || strings.EqualFold(host, "localhost") {
		host = loopback
	}
	return "tcp", net.JoinHostPort(host, port), nil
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

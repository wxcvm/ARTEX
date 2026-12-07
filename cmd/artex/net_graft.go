package main

import (
	"net"
	"strings"
)

// isIPv4LoopbackListen reports whether addr binds only the IPv4 loopback. Such a
// listener also gets a ::1 sibling so local tools that resolve "localhost" to
// IPv6 still connect; 0.0.0.0, a concrete NIC address or [::] are left alone
// because those are deliberate exposures.
func isIPv4LoopbackListen(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	return host == "127.0.0.1" || strings.HasPrefix(host, "127.")
}

// portOfListen extracts the port from a listen address ("127.0.0.1:8787" → "8787";
// a bare ":8787" works too); it falls back to the default port.
func portOfListen(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return p
	}
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[i+1:]
	}
	return "8787"
}

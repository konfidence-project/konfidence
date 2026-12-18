package login

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"
)

// maxUserAgent is the longest user agent that the core keeps (login spec §5.2).
const maxUserAgent = 512

// Client is the client data of a request. Address is the zero value when it is unknown.
type Client struct {
	UserAgent string
	Address   netip.Addr
}

// ClientOf reads the client data of a request. peer is the remote address of
// the connection.
func ClientOf(header http.Header, peer string, trusted []netip.Prefix) Client {
	return Client{
		UserAgent: cutUTF8(header.Get("User-Agent"), maxUserAgent),
		Address:   clientAddress(header, peer, trusted),
	}
}

// cutUTF8 cuts s to at most n bytes without splitting a rune.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func clientAddress(header http.Header, peer string, trusted []netip.Prefix) netip.Addr {
	remote := parseAddr(peerHost(peer))
	if !remote.IsValid() || !inPrefixes(remote, trusted) {
		return remote
	}
	var entries []string
	for _, line := range header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(line, ",")...)
	}
	if len(entries) == 0 {
		return remote
	}
	// Only the entries that a trusted hop wrote are believed, so the walk
	// starts at the right. An entry that does not parse ends it: nothing
	// to the left is known to be honest.
	for i := len(entries) - 1; i >= 0; i-- {
		addr := parseAddr(entries[i])
		if !addr.IsValid() {
			return netip.Addr{}
		}
		if !inPrefixes(addr, trusted) {
			return addr
		}
	}
	return parseAddr(entries[0])
}

func peerHost(peer string) string {
	if host, _, err := net.SplitHostPort(peer); err == nil {
		return host
	}
	return peer
}

func parseAddr(s string) netip.Addr {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}
	}
	return addr.WithZone("").Unmap()
}

func inPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

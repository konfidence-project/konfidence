package runtime

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// parsePublicURL checks publicURL by the table of §11.3. It returns nil for an
// empty value, and the URL without a trailing slash otherwise.
func parsePublicURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("publicURL: %w", err)
	}
	host := u.Hostname()
	switch {
	case u.Scheme != "https" && u.Scheme != "http":
		return nil, errors.New("publicURL: the scheme must be https, or http with the host localhost")
	case host == "":
		return nil, errors.New("publicURL: the URL needs a host")
	case net.ParseIP(host) != nil:
		return nil, errors.New("publicURL: the host must be a DNS name, because a passkey cannot use an IP address")
	case u.Scheme == "http" && host != "localhost":
		return nil, errors.New("publicURL: http is allowed only with the host localhost")
	case u.User != nil:
		return nil, errors.New("publicURL: user info is not allowed")
	case u.Path != "" && u.Path != "/":
		return nil, errors.New("publicURL: the path must be empty or /")
	case u.RawQuery != "" || u.ForceQuery:
		return nil, errors.New("publicURL: a query is not allowed")
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return nil, errors.New("publicURL: a fragment is not allowed")
	}
	u.Path, u.RawPath = "", ""
	return u, nil
}

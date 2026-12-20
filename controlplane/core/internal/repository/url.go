package repository

import (
	"net/url"
	"strings"
)

const host = "github.com"

// canonicalURL returns github.com/<owner>/<name> in lowercase for the two
// forms of repository spec §6, or false for any other input.
func canonicalURL(raw string) (string, bool) {
	var path string
	switch {
	case strings.HasPrefix(raw, "git@"+host+":"):
		path = strings.TrimPrefix(raw, "git@"+host+":")
	case strings.HasPrefix(strings.ToLower(raw), "https://"):
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Host, host) || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
			return "", false
		}
		path = strings.TrimPrefix(u.Path, "/")
	default:
		return "", false
	}
	path = strings.TrimSuffix(path, ".git")
	owner, name, ok := strings.Cut(path, "/")
	if !ok || !validSegment(owner) || !validSegment(name) {
		return "", false
	}
	return strings.ToLower(host + "/" + owner + "/" + name), true
}

// validSegment accepts the characters of a GitHub owner or repository name.
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

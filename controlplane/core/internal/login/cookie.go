// Package login implements the side of the core in a login. The rules are in
// SPEC.md.
package login

import (
	"math"
	"net/http"
	"net/url"
	"time"

	"konfidence.cloud/controlplane/core/internal/account"
)

const (
	secureCookieName = "__Host-konfidence-session"
	plainCookieName  = "konfidence-session"
)

func isSecure(publicURL *url.URL) bool { return publicURL.Scheme == "https" }

// CookieName returns the name of the session cookie for the scheme of publicURL.
func CookieName(publicURL *url.URL) string {
	if isSecure(publicURL) {
		return secureCookieName
	}
	return plainCookieName
}

func baseCookie(publicURL *url.URL, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName(publicURL),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isSecure(publicURL),
		SameSite: http.SameSiteLaxMode,
	}
}

// SessionCookie returns the Set-Cookie value that opens the session.
func SessionCookie(publicURL *url.URL, value account.SessionValue, expiresAt time.Time) string {
	remaining := int(math.Ceil(time.Until(expiresAt).Seconds()))
	if remaining <= 0 {
		// Go omits Max-Age at 0, which would make a session cookie of an ended session.
		remaining = -1
	}
	return baseCookie(publicURL, string(value), remaining).String()
}

// EndedCookie returns the Set-Cookie value that removes the session cookie.
func EndedCookie(publicURL *url.URL) string {
	return baseCookie(publicURL, "", -1).String()
}

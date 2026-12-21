// Package github calls the one GitHub endpoint the keyring uses: the creation
// of an installation access token (keyring spec §6.6).
package github

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultBaseURL is the only host the keyring reaches.
const DefaultBaseURL = "https://api.github.com"

const (
	timeout    = 4 * time.Second // D-1034
	apiVersion = "2022-11-28"
	jwtSkew    = 60 * time.Second
	maxAnswer  = 1 << 20
)

// Permission is the one permission of a token.
type Permission string

const (
	ContentsRead Permission = "contents"
	PackagesRead Permission = "packages"
)

// ErrRefused means GitHub refused the JWT or the installation, or a repository
// lies outside it.
var ErrRefused = errors.New("github refused the request")

// ErrUnavailable means GitHub did not answer in time, or answered 5xx or 429.
var ErrUnavailable = errors.New("github is unavailable")

// ErrBadKey means the plaintext is no RSA private key in PEM form.
var ErrBadKey = errors.New("the App key is not an RSA private key in PEM form")

// Client creates installation tokens.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for baseURL. A nil ca verifies TLS against the roots of
// the system. The client follows no redirect and uses no proxy, so the call
// cannot reach another host.
func New(baseURL string, ca *x509.CertPool) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		base: baseURL,
		http: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{RootCAs: ca, MinVersion: tls.VersionTLS12},
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Token is an installation token as GitHub returned it.
type Token struct {
	Value     string
	ExpiresAt time.Time
}

// InstallationToken signs a JWT with the PEM key of the App, and asks GitHub
// for a token of one installation. No error text holds the key, the JWT, the
// token, or a body of GitHub.
func (c *Client) InstallationToken(ctx context.Context, pemKey []byte, appID, installationID int64, repositories []string, permission Permission, now time.Time) (Token, error) {
	jwt, err := signJWT(pemKey, appID, now)
	if err != nil {
		return Token{}, err
	}
	body, err := json.Marshal(struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}{repositories, map[string]string{string(permission): "read"}})
	if err != nil {
		return Token{}, err
	}
	endpoint, err := url.JoinPath(c.base, "app", "installations", strconv.FormatInt(installationID, 10), "access_tokens")
	if err != nil {
		return Token{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Token{}, errors.New("build the request")
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		// The error of net/http holds the URL only, but a fixed text keeps
		// that promise without a reading of its source.
		return Token{}, ErrUnavailable
	}
	defer func() { _ = res.Body.Close() }() // a read-only body has no close error worth reporting
	switch {
	case res.StatusCode == http.StatusCreated || res.StatusCode == http.StatusOK:
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden,
		res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusUnprocessableEntity:
		return Token{}, ErrRefused
	case res.StatusCode == http.StatusTooManyRequests, res.StatusCode >= 500:
		return Token{}, ErrUnavailable
	default:
		return Token{}, fmt.Errorf("github answered status %d", res.StatusCode)
	}
	var answer struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer); err != nil || answer.Token == "" {
		return Token{}, errors.New("github answered without a token")
	}
	return Token{Value: answer.Token, ExpiresAt: answer.ExpiresAt}, nil
}

// signJWT builds the RS256 JWT of a GitHub App: iat 60 s in the past, exp 60 s
// in the future, iss the App ID.
func signJWT(pemKey []byte, appID int64, now time.Time) (string, error) {
	key, err := parseKey(pemKey)
	if err != nil {
		return "", err
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-jwtSkew).Unix(),
		"exp": now.Add(jwtSkew).Unix(),
		"iss": strconv.FormatInt(appID, 10),
	})
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", errors.New("sign the JWT")
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

func parseKey(pemKey []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemKey)
	if block == nil {
		return nil, ErrBadKey
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, ErrBadKey
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, ErrBadKey
	}
	return rk, nil
}

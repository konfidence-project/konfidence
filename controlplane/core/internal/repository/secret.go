package repository

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

const (
	// maxSecretBytes is the limit of the keyring for a Git secret (keyring spec §6, D-913).
	maxSecretBytes = 8 << 10
	maxTokenLen    = 255
)

// errSecretShape never carries the secret, because the caller returns its text to the client.
var errSecretShape = errors.New("secret breaks the rule of its kind")

// checkSecret checks the shape of a secret before the keyring sees it (repository spec §7).
// An error names the rule and never holds a byte of the secret.
func checkSecret(k kind, secret string) error {
	if secret == "" || len(secret) > maxSecretBytes {
		return errSecretShape
	}
	switch k {
	case kindGitHubApp:
		if !isPEMPrivateKey(secret) {
			return errSecretShape
		}
	case kindToken:
		if n := utf8.RuneCountInString(secret); n < 1 || n > maxTokenLen {
			return errSecretShape
		}
		for _, r := range secret {
			if !unicode.IsPrint(r) {
				return errSecretShape
			}
		}
	case kindSSH:
		// ParseRawPrivateKey reads OpenSSH and PEM keys, and answers
		// PassphraseMissingError for an encrypted one.
		if _, err := ssh.ParseRawPrivateKey([]byte(secret)); err != nil {
			return errSecretShape
		}
	default:
		return errSecretShape
	}
	return nil
}

// isPEMPrivateKey reports whether the secret holds one PEM block that parses as a private key.
func isPEMPrivateKey(secret string) bool {
	block, _ := pem.Decode([]byte(secret))
	// An encrypted block fails every parse below.
	if block == nil {
		return false
	}
	if _, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return true
	}
	if _, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return true
	}
	_, err := x509.ParseECPrivateKey(block.Bytes)
	return err == nil
}

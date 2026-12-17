package setup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrClosed reports that a superadmin exists.
var ErrClosed = errors.New("setup: a superadmin exists")

// CreateLink creates a setup link in the transaction of its caller and returns
// its URL, <publicURL>/setup#<token>. The caller opens the transaction, so a
// command and the start of the core share one code path (setup §9).
func CreateLink(ctx context.Context, tx db.Tx, publicURL *url.URL) (link string, expiresAt time.Time, err error) {
	if err := account.LockSetup(ctx, tx); err != nil {
		return "", time.Time{}, fmt.Errorf("setup: create link: %w", err)
	}
	exists, err := account.SuperadminExists(ctx, tx)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("setup: check superadmin: %w", err)
	}
	if exists {
		return "", time.Time{}, ErrClosed
	}
	token, l, err := account.CreateLink(ctx, tx, account.LinkSetup)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("setup: create link: %w", err)
	}
	u := publicURL.JoinPath("setup")
	u.RawQuery = ""
	u.Fragment = string(token)
	return u.String(), l.ExpiresAt, nil
}

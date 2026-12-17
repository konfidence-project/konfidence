package superadmin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"

	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports that no superadmin has the address.
var ErrNotFound = errors.New("superadmin: no superadmin has this address")

// linkURL builds <publicURL>/<page>#<token>.
func linkURL(publicURL *url.URL, page string, token account.Token) string {
	u := publicURL.JoinPath(page)
	u.RawQuery = ""
	u.Fragment = string(token)
	return u.String()
}

// CreateResetLinkByEmail creates a reset link in the transaction of its caller
// and returns its URL and the account. The address matches in any letter case.
func CreateResetLinkByEmail(ctx context.Context, tx db.Tx, publicURL *url.URL, email string) (accountID uuid.UUID, link string, expiresAt time.Time, err error) {
	acc, err := account.FindSuperadminByEmail(ctx, tx, email)
	if errors.Is(err, account.ErrAccountNotFound) {
		return uuid.Nil, "", time.Time{}, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, "", time.Time{}, fmt.Errorf("superadmin: find superadmin: %w", err)
	}
	token, l, err := account.CreateResetLink(ctx, tx, acc.ID)
	if err != nil {
		return uuid.Nil, "", time.Time{}, fmt.Errorf("superadmin: create reset link: %w", err)
	}
	return acc.ID, linkURL(publicURL, "reset", token), l.ExpiresAt, nil
}

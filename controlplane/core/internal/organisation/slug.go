package organisation

import (
	"errors"

	connect "connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5/pgconn"

	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

// reservedSlugs are the paths that the UI or the API needs (D-637, D-643).
// Reserving another one is not safe in one deploy (spec §8).
var reservedSlugs = map[string]bool{
	"account":  true,
	"admin":    true,
	"api":      true,
	"assets":   true,
	"auth":     true,
	"invite":   true,
	"licenses": true,
	"login":    true,
	"mcp":      true,
	"new":      true,
	"reset":    true,
	"setup":    true,
}

// slugConstraint is the unique constraint on the slug (migration 00004).
const slugConstraint = "organisation_slug_key"

func isReserved(slug string) bool { return reservedSlugs[slug] }

func isSlugTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == slugConstraint
}

// errSlugUnavailable is the one answer for a reserved and a taken slug, so a
// client cannot tell them apart (spec §5).
func errSlugUnavailable() error {
	return apierror.New(connect.CodeAlreadyExists, organisationv1alpha1.OrganisationErrorReason_SLUG_UNAVAILABLE, "slug is unavailable")
}

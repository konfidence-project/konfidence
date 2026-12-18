package organisation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	connect "connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// maskProjectOwnersInvite is the one path that an update may name (spec §7).
const maskProjectOwnersInvite = "project_owners_invite"

// SettingsService implements OrganisationSettingsService.
type SettingsService struct {
	pool *db.Pool
	log  *slog.Logger
}

var _ organisationv1alpha1connect.OrganisationSettingsServiceHandler = (*SettingsService)(nil)

// NewSettingsService returns the settings service.
func NewSettingsService(pool *db.Pool, log *slog.Logger) *SettingsService {
	return &SettingsService{pool: pool, log: log}
}

func errStaleEtag() error {
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "organisation settings changed since they were read")
}

func toSettings(s Settings) *organisationv1alpha1.OrganisationSettings {
	return &organisationv1alpha1.OrganisationSettings{
		OrganisationId:      publicid.Format(publicid.Organisation, s.OrganisationID),
		ProjectOwnersInvite: s.ProjectOwnersInvite,
		Etag:                strconv.FormatInt(s.Version, 10),
	}
}

// GetOrganisationSettings returns the settings with their etag.
func (s *SettingsService) GetOrganisationSettings(ctx context.Context, req *organisationv1alpha1.GetOrganisationSettingsRequest) (*organisationv1alpha1.GetOrganisationSettingsResponse, error) {
	id, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errInvalid("organisation_id is invalid")
	}
	var found Settings
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		var err error
		found, err = FindSettings(ctx, r, id)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return nil, errNotFound()
	}
	if err != nil {
		return nil, err
	}
	return &organisationv1alpha1.GetOrganisationSettingsResponse{Settings: toSettings(found)}, nil
}

// UpdateOrganisationSettings changes the invite switch from the version of
// the etag.
func (s *SettingsService) UpdateOrganisationSettings(ctx context.Context, req *organisationv1alpha1.UpdateOrganisationSettingsRequest) (*organisationv1alpha1.UpdateOrganisationSettingsResponse, error) {
	in := req.GetSettings()
	if paths := req.GetUpdateMask().GetPaths(); !slices.Equal(paths, []string{maskProjectOwnersInvite}) {
		return nil, errInvalid("update_mask must name only project_owners_invite")
	}
	id, err := publicid.Parse(publicid.Organisation, in.GetOrganisationId())
	if err != nil {
		return nil, errInvalid("settings.organisation_id is invalid")
	}
	version, err := strconv.ParseInt(in.GetEtag(), 10, 64)
	if err != nil {
		return nil, errInvalid("settings.etag is invalid")
	}

	var updated Settings
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		row, err := New(tx).UpdateOrganisationSettings(ctx, UpdateOrganisationSettingsParams{
			ID:                  id,
			Version:             version,
			ProjectOwnersInvite: in.GetProjectOwnersInvite(),
		})
		// The access check passed, so the organisation exists and no row
		// means that the version is stale.
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("organisation: update settings: %w", err)
		}
		updated = Settings{OrganisationID: row.ID, ProjectOwnersInvite: row.ProjectOwnersInvite, Version: row.Version}
		return nil
	})
	if errors.Is(err, db.ErrStale) {
		return nil, errStaleEtag()
	}
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "organisation settings updated",
		"organisation_id", publicid.Format(publicid.Organisation, updated.OrganisationID),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &organisationv1alpha1.UpdateOrganisationSettingsResponse{Settings: toSettings(updated)}, nil
}

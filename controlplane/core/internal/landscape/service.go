package landscape

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
)

var tokenEnc = base64.RawURLEncoding.Strict()

// Service implements LandscapeService for the methods of the slice.
type Service struct {
	pool         *db.Pool
	codeLifetime time.Duration
	log          *slog.Logger
}

var _ landscapev1alpha1connect.LandscapeServiceHandler = (*Service)(nil)

// NewService returns the landscape service. sqlc owns the name New in this package.
func NewService(pool *db.Pool, codeLifetime time.Duration, log *slog.Logger) *Service {
	return &Service{pool: pool, codeLifetime: codeLifetime, log: log}
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

func errInvalid(field, description string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: description}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

func errStale() error {
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "the landscape changed, read it again")
}

func errNameTaken() error {
	return apierror.New(connect.CodeAlreadyExists, landscapev1alpha1.LandscapeErrorReason_LANDSCAPE_NAME_TAKEN, "the name is taken")
}

func errEnrolmentClosed() error {
	return apierror.New(connect.CodeFailedPrecondition, landscapev1alpha1.LandscapeErrorReason_ENROLMENT_CLOSED, "enrolment is closed")
}

// isUniqueViolation reports a duplicate name: the only unique key besides the ID is (organisation, name).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func etagOf(version int64) string { return strconv.FormatInt(version, 10) }

func versionOf(field, etag string) (int64, error) {
	v, err := strconv.ParseInt(etag, 10, 64)
	if err != nil || v < 1 {
		return 0, errInvalid(field, "etag is required")
	}
	return v, nil
}

func organisationOf(id string) (uuid.UUID, error) {
	org, err := publicid.Parse(publicid.Organisation, id)
	if err != nil {
		return uuid.Nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	return org, nil
}

func requestIDOf(id string) (uuid.UUID, error) {
	r, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errInvalid("request_id", "request_id must be a UUID")
	}
	return r, nil
}

// pageToken is the position after the last row of a page. Bind ties it to the
// organisation, so another list cannot reuse it.
type pageToken struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func bindOf(kind string, organisationID uuid.UUID) []byte {
	h := sha256.New()
	for _, part := range []string{kind, organisationID.String()} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
}

func pageSizeOf(requested int32) (int, error) {
	size := int(requested)
	if size < 0 {
		return 0, errInvalid("page_size", "page_size must not be negative")
	}
	if size == 0 {
		size = defaultPageSize
	}
	return min(size, maxPageSize), nil
}

func decodeToken(token string, bind []byte) (pageToken, error) {
	var after pageToken
	if token == "" {
		return after, nil
	}
	raw, err := tokenEnc.DecodeString(token)
	if err != nil || json.Unmarshal(raw, &after) != nil || subtle.ConstantTimeCompare(after.Bind, bind) != 1 {
		return pageToken{}, errInvalid("page_token", "page token is invalid or belongs to another request")
	}
	return after, nil
}

func encodeToken(name string, id uuid.UUID, bind []byte) (string, error) {
	raw, err := json.Marshal(pageToken{Name: name, ID: id, Bind: bind})
	if err != nil {
		return "", fmt.Errorf("landscape: encode page token: %w", err)
	}
	return tokenEnc.EncodeToString(raw), nil
}

func connectionModeToProto(m LandscapeConnectionMode) landscapev1alpha1.ConnectionMode {
	switch m {
	case LandscapeConnectionModeONLINE:
		return landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE
	case LandscapeConnectionModeAIRGAPPED:
		return landscapev1alpha1.ConnectionMode_CONNECTION_MODE_AIRGAPPED
	case LandscapeConnectionModeOFFLINE:
		return landscapev1alpha1.ConnectionMode_CONNECTION_MODE_OFFLINE
	}
	return landscapev1alpha1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED
}

func connectionModeFromProto(m landscapev1alpha1.ConnectionMode) (LandscapeConnectionMode, bool) {
	switch m {
	case landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE:
		return LandscapeConnectionModeONLINE, true
	case landscapev1alpha1.ConnectionMode_CONNECTION_MODE_AIRGAPPED:
		return LandscapeConnectionModeAIRGAPPED, true
	case landscapev1alpha1.ConnectionMode_CONNECTION_MODE_OFFLINE:
		return LandscapeConnectionModeOFFLINE, true
	}
	return "", false
}

func deployModeToProto(m LandscapeDeployMode) landscapev1alpha1.DeployMode {
	switch m {
	case LandscapeDeployModeOPENDEPLOY:
		return landscapev1alpha1.DeployMode_DEPLOY_MODE_OPEN_DEPLOY
	case LandscapeDeployModeGRANT:
		return landscapev1alpha1.DeployMode_DEPLOY_MODE_GRANT
	}
	return landscapev1alpha1.DeployMode_DEPLOY_MODE_UNSPECIFIED
}

func enrolmentStateToProto(s LandscapeEnrolmentState) landscapev1alpha1.EnrolmentState {
	switch s {
	case LandscapeEnrolmentStatePENDING:
		return landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_PENDING
	case LandscapeEnrolmentStateENROLLED:
		return landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_ENROLLED
	case LandscapeEnrolmentStateREMOVED:
		return landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_REMOVED
	}
	return landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_UNSPECIFIED
}

// toProto returns the landscape with its full state, or only name, labels, and
// deploy mode when full is false (landscape §5, access §9).
func toProto(l Landscape, full bool) *landscapev1alpha1.Landscape {
	out := &landscapev1alpha1.Landscape{
		Id:             publicid.Format(publicid.Landscape, l.ID),
		OrganisationId: publicid.Format(publicid.Organisation, l.OrganisationID),
		Name:           l.Name,
		Labels:         l.Labels,
		DeployMode:     deployModeToProto(l.DeployMode),
		Etag:           etagOf(l.Version),
	}
	if full {
		out.ConnectionMode = connectionModeToProto(l.ConnectionMode)
		out.EnrolmentState = enrolmentStateToProto(l.EnrolmentState)
		out.KeyFingerprint = l.KeyFingerprint
		out.KeyReceived = l.KeyFingerprint != ""
		out.KeyConfirmed = l.KeyConfirmed
		out.Approved = l.Approved
		out.CreateTime = timestamppb.New(l.CreatedAt)
	}
	return out
}

// ListLandscapes lists every landscape of the organisation. A member reads name,
// labels, and deploy mode. Whoever holds landscape.read on the organisation or
// on a project reads the full state (D-845, D-919).
func (s *Service) ListLandscapes(ctx context.Context, req *landscapev1alpha1.ListLandscapesRequest) (*landscapev1alpha1.ListLandscapesResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	bind := bindOf("landscapes", org)
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}
	full, err := access.HoldsOnAnyProject(ctx, "landscape.read", org)
	if err != nil {
		return nil, err
	}

	resp := &landscapev1alpha1.ListLandscapesResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := New(r)
		rows, err := q.ListLandscapes(ctx, ListLandscapesParams{
			OrganisationID: org,
			AfterName:      after.Name,
			AfterID:        after.ID,
			N:              int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("landscape: list: %w", err)
		}
		total, err := q.CountLandscapes(ctx, org)
		if err != nil {
			return fmt.Errorf("landscape: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // an organisation holds far fewer than 2^31 landscapes
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			if resp.NextPageToken, err = encodeToken(last.Name, last.ID, bind); err != nil {
				return err
			}
		}
		for _, row := range rows {
			l, err := landscapeFrom(row.ID, row.OrganisationID, row.Name, row.ConnectionMode, row.DeployMode, row.Labels,
				row.EnrolmentState, row.KeyFingerprint.String, row.KeyConfirmedAt.Valid, row.ApprovedAt.Valid, row.CreatedAt.Time, row.Version)
			if err != nil {
				return err
			}
			resp.Landscapes = append(resp.Landscapes, toProto(l, full))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateLandscape creates a landscape once per request ID. It writes the state
// PENDING, returns no one-time code, and calls no bridge (D-914).
func (s *Service) CreateLandscape(ctx context.Context, req *landscapev1alpha1.CreateLandscapeRequest) (*landscapev1alpha1.CreateLandscapeResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	requestID, err := requestIDOf(req.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := req.GetLandscape()
	mode, ok := connectionModeFromProto(in.GetConnectionMode())
	if !ok {
		return nil, errInvalid("landscape.connection_mode", "connection_mode is required")
	}
	labels, err := encodePairs(in.GetLabels())
	if err != nil {
		return nil, fmt.Errorf("landscape: encode labels: %w", err)
	}

	caller := access.CallerFrom(ctx)
	resp := &landscapev1alpha1.CreateLandscapeResponse{}
	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		key := request.Key{CallerID: caller.AccountID, Method: landscapev1alpha1connect.LandscapeServiceCreateLandscapeProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			row, err := New(tx).CreateLandscape(ctx, CreateLandscapeParams{
				OrganisationID: org,
				Name:           in.GetName(),
				ConnectionMode: mode,
				Labels:         labels,
			})
			if isUniqueViolation(err) {
				return errNameTaken()
			}
			if err != nil {
				return fmt.Errorf("landscape: create: %w", err)
			}
			l, err := landscapeFrom(row.ID, row.OrganisationID, row.Name, row.ConnectionMode, row.DeployMode, row.Labels,
				row.EnrolmentState, row.KeyFingerprint.String, row.KeyConfirmedAt.Valid, row.ApprovedAt.Valid, row.CreatedAt.Time, row.Version)
			if err != nil {
				return err
			}
			resp.Landscape = toProto(l, true)
			created = true
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if created {
		s.log.InfoContext(ctx, "landscape created",
			"organisation_id", resp.GetLandscape().GetOrganisationId(),
			"landscape_id", resp.GetLandscape().GetId(),
			"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	}
	return resp, nil
}

// IssueEnrolmentCode issues a fresh secret for a pending online landscape. The
// database contains only its hash, and this response is its only plaintext read.
func (s *Service) IssueEnrolmentCode(ctx context.Context, req *landscapev1alpha1.IssueEnrolmentCodeRequest) (*landscapev1alpha1.IssueEnrolmentCodeResponse, error) {
	org, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errNotFound()
	}
	id, err := publicid.Parse(publicid.Landscape, req.GetLandscapeId())
	if err != nil {
		return nil, errNotFound()
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, fmt.Errorf("landscape: generate enrolment code: %w", err)
	}
	code := hex.EncodeToString(secret[:])
	hash := sha256.Sum256([]byte(code))
	expires := time.Now().Add(s.codeLifetime)
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		q := New(tx)
		_, err := q.IssueEnrolmentCode(ctx, IssueEnrolmentCodeParams{
			OrganisationID: org, ID: id, CodeHash: hash[:], ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.FindLandscape(ctx, FindLandscapeParams{OrganisationID: org, ID: id}); errors.Is(err, pgx.ErrNoRows) {
				return errNotFound()
			} else if err != nil {
				return fmt.Errorf("landscape: find for code issuance: %w", err)
			}
			return errEnrolmentClosed()
		}
		if err != nil {
			return fmt.Errorf("landscape: issue enrolment code: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "landscape enrolment code issued",
		"organisation_id", req.GetOrganisationId(),
		"landscape_id", req.GetLandscapeId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &landscapev1alpha1.IssueEnrolmentCodeResponse{
		Code: code, ExpireTime: timestamppb.New(expires),
	}, nil
}

// SetLabels replaces every label of the landscape at the version of its etag (Q-556).
func (s *Service) SetLabels(ctx context.Context, req *landscapev1alpha1.SetLabelsRequest) (*landscapev1alpha1.SetLabelsResponse, error) {
	org, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errNotFound()
	}
	id, err := publicid.Parse(publicid.Landscape, req.GetLandscapeId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("etag", req.GetEtag())
	if err != nil {
		return nil, err
	}
	labels, err := encodePairs(req.GetLabels())
	if err != nil {
		return nil, fmt.Errorf("landscape: encode labels: %w", err)
	}

	var updated Landscape
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if _, err := find(ctx, tx, org, id); err != nil {
			return err
		}
		row, err := New(tx).SetLandscapeLabels(ctx, SetLandscapeLabelsParams{OrganisationID: org, ID: id, Labels: labels, Version: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("landscape: set labels: %w", err)
		}
		updated, err = landscapeFrom(row.ID, row.OrganisationID, row.Name, row.ConnectionMode, row.DeployMode, row.Labels,
			row.EnrolmentState, row.KeyFingerprint.String, row.KeyConfirmedAt.Valid, row.ApprovedAt.Valid, row.CreatedAt.Time, row.Version)
		return err
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, errNotFound()
	case errors.Is(err, db.ErrStale):
		return nil, errStale()
	case err != nil:
		return nil, err
	}
	s.log.InfoContext(ctx, "landscape labels set",
		"organisation_id", req.GetOrganisationId(),
		"landscape_id", req.GetLandscapeId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &landscapev1alpha1.SetLabelsResponse{Landscape: toProto(updated, true)}, nil
}

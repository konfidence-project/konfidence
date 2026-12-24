package landscape

import (
	"context"
	"crypto/mldsa"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"golang.org/x/mod/semver"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	bridgev1 "konfidence.cloud/api/konfidence/bridge/v1alpha1"
	"konfidence.cloud/api/konfidence/bridge/v1alpha1/bridgev1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/db"
)

// BridgeService serves the initial Enrol call on the ordinary bridge port.
type BridgeService struct {
	pool    *db.Pool
	version string
	log     *slog.Logger
}

var _ bridgev1alpha1connect.BridgeServiceHandler = (*BridgeService)(nil)

func NewBridgeService(pool *db.Pool, version string, log *slog.Logger) *BridgeService {
	return &BridgeService{pool: pool, version: version, log: log}
}

func (s *BridgeService) Enrol(ctx context.Context, req *bridgev1.EnrolRequest) (*bridgev1.EnrolResponse, error) {
	if err := s.checkVersion(ctx); err != nil {
		return nil, err
	}
	if req.GetRenewal() != nil {
		return nil, bridgeError(connect.CodeUnimplemented, "RENEWAL_NOT_IMPLEMENTED", "renewal is not available", nil)
	}
	pairing := req.GetEnrolment()
	if pairing == nil || pairing.GetCode() == "" || pairing.GetBridgeKey() == nil {
		return nil, bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "enrolment requires a code and bridge key", nil)
	}
	key := pairing.GetBridgeKey()
	if key.GetAlgorithm() != "ML-DSA-65" || len(key.GetEncoding()) != 1952 {
		return nil, bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "bridge key is invalid", nil)
	}
	if _, err := mldsa.NewPublicKey(mldsa.MLDSA65(), key.GetEncoding()); err != nil {
		return nil, bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "bridge key is invalid", nil)
	}
	var mode LandscapeConnectionMode
	switch pairing.GetMode() {
	case bridgev1.Mode_MODE_ONLINE:
		mode = LandscapeConnectionModeONLINE
	case bridgev1.Mode_MODE_AIRGAPPED:
		mode = LandscapeConnectionModeAIRGAPPED
	case bridgev1.Mode_MODE_OFFLINE:
		mode = LandscapeConnectionModeOFFLINE
	default:
		return nil, bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "bridge mode is required", nil)
	}
	var binding BindingResult
	if err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		var err error
		binding, err = BindBridgeKey(ctx, tx, pairing.GetCode(), key.GetEncoding(), mode)
		return err
	}); err != nil {
		return nil, fmt.Errorf("bridge enrolment: %w", err)
	}
	switch {
	case binding.Refused, binding.WrongKey:
		return nil, bridgeError(connect.CodePermissionDenied, "PERMISSION_DENIED", "pairing code is not available to this bridge", nil)
	case binding.Mode != mode:
		details := map[string]string{"landscape_mode": string(binding.Mode), "bridge_mode": string(mode)}
		s.log.WarnContext(ctx, "bridge connection mode mismatch", "landscape_mode", binding.Mode, "bridge_mode", mode)
		return nil, bridgeError(connect.CodeInvalidArgument, "CONNECTION_MODE_MISMATCH",
			fmt.Sprintf("CONNECTION_MODE_MISMATCH: landscape %s, bridge %s", binding.Mode, mode), details)
	default:
		// The production core has no published organisation chain yet. Never
		// claim enrolment with an empty chain or an unapproved landscape.
		return nil, bridgeError(connect.CodeFailedPrecondition, "ENROLMENT_WAITING", "enrolment or keysets are not ready", nil)
	}
}

func (s *BridgeService) checkVersion(ctx context.Context) error {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "bridge version is required", nil)
	}
	bridge := info.RequestHeader().Get("Konfidence-Bridge-Version")
	b := strings.TrimPrefix(bridge, "v")
	c := strings.TrimPrefix(s.version, "v")
	if !semver.IsValid("v"+b) || !semver.IsValid("v"+c) {
		return bridgeError(connect.CodeInvalidArgument, "INVALID_REQUEST", "bridge version is invalid", nil)
	}
	bMajor, bMinor := versionNumbers(b)
	cMajor, cMinor := versionNumbers(c)
	if bMajor != cMajor || bMinor > cMinor+3 || cMinor > bMinor+3 {
		s.log.WarnContext(ctx, "bridge version incompatible", "bridge_version", bridge, "core_version", s.version)
		return bridgeError(connect.CodeFailedPrecondition, "BRIDGE_VERSION_UNSUPPORTED", "bridge version is incompatible",
			map[string]string{"bridge_version": bridge, "core_version": s.version})
	}
	return nil
}

func versionNumbers(v string) (int, int) {
	parts := strings.Split(strings.TrimPrefix(semver.MajorMinor("v"+v), "v"), ".")
	major, _ := strconv.Atoi(parts[0])
	minor, _ := strconv.Atoi(parts[1])
	return major, minor
}

func bridgeError(code connect.Code, reason, message string, metadata map[string]string) *connect.Error {
	err := connect.NewError(code, message)
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{
		Domain: "konfidence.cloud", Reason: reason, Metadata: metadata,
	})
	if packErr != nil {
		return err.WithCause(packErr)
	}
	return err.WithDetail(detail)
}

func (s *BridgeService) Challenge(ctx context.Context, _ *bridgev1.ChallengeRequest) (*bridgev1.ChallengeResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) Authenticate(ctx context.Context, _ *bridgev1.AuthenticateRequest) (*bridgev1.AuthenticateResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) Sync(ctx context.Context, _ *bridgev1.SyncRequest) (*bridgev1.SyncResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) Heartbeat(ctx context.Context, _ *bridgev1.HeartbeatRequest) (*bridgev1.HeartbeatResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) FetchFile(ctx context.Context, _ *bridgev1.FetchFileRequest) (*bridgev1.FetchFileResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) ReportGrants(ctx context.Context, _ *bridgev1.ReportGrantsRequest) (*bridgev1.ReportGrantsResponse, error) {
	return nil, s.later(ctx)
}
func (s *BridgeService) later(ctx context.Context) error {
	if err := s.checkVersion(ctx); err != nil {
		return err
	}
	return bridgeError(connect.CodeUnimplemented, "NOT_IMPLEMENTED", "bridge method is not available yet", nil)
}

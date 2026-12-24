package landscape

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// BindingResult tells the bridge handler what the owner of the landscape
// observed after locking the row. It never contains a pairing code.
type BindingResult struct {
	Mode     LandscapeConnectionMode
	Refused  bool
	WrongKey bool
}

// BindBridgeKey checks the current code and binds its first key in the caller's
// transaction. The row lock serialises first use with code reissuance.
func BindBridgeKey(ctx context.Context, tx db.Tx, code string, key []byte, mode LandscapeConnectionMode) (BindingResult, error) {
	hash := sha256.Sum256([]byte(code))
	q := New(tx)
	row, err := q.FindEnrolmentByCode(ctx, hash[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return BindingResult{Refused: true}, nil
	}
	if err != nil {
		return BindingResult{}, fmt.Errorf("landscape: find code: %w", err)
	}
	result := BindingResult{Mode: row.ConnectionMode}
	if row.EnrolmentState == LandscapeEnrolmentStateREMOVED {
		result.Refused = true
		return result, nil
	}
	if row.ConnectionMode != mode {
		return result, nil
	}
	if row.BridgeKey != nil {
		result.WrongKey = !bytes.Equal(row.BridgeKey, key)
		return result, nil
	}
	if !row.EnrolmentCodeExpiresAt.Valid || !time.Now().Before(row.EnrolmentCodeExpiresAt.Time) {
		result.Refused = true
		return result, nil
	}
	fingerprint := sha256.Sum256(key)
	if err := q.BindBridgeKey(ctx, BindBridgeKeyParams{
		ID: row.ID, CodeHash: hash[:], BridgeKey: key,
		Fingerprint: pgtype.Text{String: hex.EncodeToString(fingerprint[:]), Valid: true},
	}); err != nil {
		return BindingResult{}, fmt.Errorf("landscape: bind bridge key: %w", err)
	}
	return result, nil
}

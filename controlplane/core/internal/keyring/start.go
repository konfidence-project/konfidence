package keyring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/core/internal/db"
)

// startPurposes are the installation keys that a start creates (keyring spec
// §4). TOKEN and STATEMENT follow at the first Sign.
var startPurposes = []keyringv1.KeyPurpose{
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER,
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS,
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE,
	keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
}

// Start runs the five steps of keyring spec §7.1. accountsExist tells whether
// the database holds an account. Every error wraps the message of the keyring.
func (c *Client) Start(ctx context.Context, accountsExist bool) error {
	// Steps 1 and 2.
	keys, err := readKeys(ctx, c.store)
	if err != nil {
		return err
	}
	res, err := c.unlock(ctx, keys, accountsExist)
	if err != nil {
		return err
	}

	// Step 3.
	if err := c.storeImported(ctx, res.GetImported()); err != nil {
		return err
	}

	// Step 4.
	if err := c.createMissing(ctx, accountsExist); err != nil {
		return err
	}

	// Step 5 checks the KEK against every stored key, also those of another
	// replica.
	keys, err = readKeys(ctx, c.store)
	if err != nil {
		return err
	}
	if _, err = c.unlock(ctx, keys, accountsExist); err != nil {
		return err
	}
	c.started.Store(true)
	return nil
}

func (c *Client) unlock(ctx context.Context, keys []KeyringKey, accountsExist bool) (*keyringv1.UnlockResponse, error) {
	req := &keyringv1.UnlockRequest{AccountsExist: accountsExist}
	for _, k := range keys {
		req.Keys = append(req.Keys, storedOf(k))
	}
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.UnlockResponse, error) { return c.keyring.Unlock(ctx, req) })
	if err != nil {
		return nil, fmt.Errorf("keyring: unlock: %w", err)
	}
	return res, nil
}

// storeImported stores the keys of the key file in one transaction. When the
// table refuses one, it stores none and the start goes on with step 5 (D-767).
func (c *Client) storeImported(ctx context.Context, imported []*keyringv1.StoredKey) error {
	if len(imported) == 0 {
		return nil
	}
	err := c.store.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		for _, k := range imported {
			ok, err := storeKey(ctx, tx, k)
			if err != nil {
				return err
			}
			if !ok {
				return errRefusedKey
			}
		}
		return nil
	})
	if errors.Is(err, errRefusedKey) {
		return nil
	}
	if err != nil {
		return err
	}
	c.log.WarnContext(ctx, "keyring file imported", slog.Int("keys", len(imported)))
	return nil
}

// createMissing creates each missing start key outside any transaction, then
// stores all of them or none. When another replica stored a purpose first, this
// replica stores nothing, and step 5 checks the KEK against that replica.
func (c *Client) createMissing(ctx context.Context, accountsExist bool) error {
	keys, err := readKeys(ctx, c.store)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, k := range keys {
		if !k.OrganisationID.Valid {
			have[k.Purpose] = true
		}
	}
	// A new pepper would invalidate every stored password hash. The check runs
	// before any key is created, so a failed start leaves the table as it was.
	if pepper, _ := purposeText(keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER); accountsExist && !have[pepper] {
		return errors.New("keyring: pepper missing while accounts exist, restore it from a backup; a new pepper would invalidate every stored password")
	}
	var created []*keyringv1.StoredKey
	for _, p := range startPurposes {
		text, _ := purposeText(p)
		if have[text] {
			continue
		}
		res, err := call(ctx, func(ctx context.Context) (*keyringv1.CreateKeyResponse, error) {
			return c.keyring.CreateKey(ctx, &keyringv1.CreateKeyRequest{Purpose: p})
		})
		if err != nil {
			return fmt.Errorf("keyring: create %s key: %w", text, err)
		}
		created = append(created, res.GetKey())
	}
	return c.storeCreated(ctx, created)
}

func (c *Client) storeCreated(ctx context.Context, created []*keyringv1.StoredKey) error {
	if len(created) == 0 {
		return nil
	}
	err := c.store.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		for _, k := range created {
			ok, err := storeKey(ctx, tx, k)
			if err != nil {
				return err
			}
			if !ok {
				return errRefusedKey
			}
		}
		return nil
	})
	if errors.Is(err, errRefusedKey) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, k := range created {
		text, _ := purposeText(k.GetPurpose())
		c.log.WarnContext(ctx, "keyring key created", slog.String("purpose", text), slog.String("key_id", k.GetKey().GetKeyId()))
	}
	return nil
}

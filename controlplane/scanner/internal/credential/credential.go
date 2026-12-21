// Package credential hands one job's credential to git without writing it to
// disk, to a command line, to a URL, to the environment, or to a log (scanner
// spec §9).
package credential

import (
	"crypto/hpke"
	"errors"
	"fmt"
)

// sealInfoPrefix binds a seal to its job (D-1033).
const sealInfoPrefix = "konfidence.scan.v1:"

// SealInfo returns the info of a seal for a job.
func SealInfo(jobID string) []byte {
	return []byte(sealInfoPrefix + jobID)
}

// JobKey is the throwaway key pair of one job. It lives in memory only.
type JobKey struct {
	key hpke.PrivateKey
}

// NewJobKey creates a key pair of the suite of keyring spec §6.5.
func NewJobKey() (*JobKey, error) {
	key, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		return nil, fmt.Errorf("generate the job key: %w", err)
	}
	return &JobKey{key: key}, nil
}

// PublicKey returns the key that goes into GetScan.
func (k *JobKey) PublicKey() []byte {
	return k.key.PublicKey().Bytes()
}

// Open opens the seal of the job. The error never carries the seal.
func (k *JobKey) Open(jobID string, sealed []byte) ([]byte, error) {
	secret, err := hpke.Open(k.key, hpke.HKDFSHA256(), hpke.AES256GCM(), SealInfo(jobID), sealed)
	if err != nil {
		return nil, errors.New("open the sealed credential")
	}
	return secret, nil
}

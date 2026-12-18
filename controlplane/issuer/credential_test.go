package issuer_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
)

const (
	graceAccountID = "acc_01jg0a6b2c4d8e9f3g5h7j1k2m"
	graceName      = "Grace Hopper"
	graceEmail     = "grace.hopper@example.com"
	gracePassword  = "compilers turn English into code"
)

var _ = Describe("Choosing a password for a new login", func() {
	var (
		clock *testClock
		core  *loginCore
	)

	BeforeEach(func(ctx SpecContext) {
		clock = &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		core = startLoginCore(ctx, clock.Now)
	})

	It("refuses a new password of 14 characters, and one of 15 characters logs the person in", func(ctx SpecContext) {
		// Both count characters, not bytes: ü, ß, and ö take two bytes each.
		fourteen := "Grüße aus Köln"
		fifteen := "Grüße aus Köln!"

		_, err := core.credentials().HashPassword(ctx, &issuerv1.HashPasswordRequest{Password: fourteen})
		expectRefused(err)

		grace := core.joinWithPassword(ctx, graceAccountID, graceName, graceEmail, fifteen)
		clock.Advance(time.Minute)
		browser := core.newBrowser()

		Expect(browser.passwordAndCode(ctx, grace, clock.Now())).To(Succeed())
		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(graceAccountID))
	})
})

var _ = Describe("Creating an authenticator for a new login", func() {
	var core *loginCore

	BeforeEach(func(ctx SpecContext) {
		clock := &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		core = startLoginCore(ctx, clock.Now)
	})

	It("percent-encodes every byte of the address in the label except the unreserved characters", func(ctx SpecContext) {
		created, err := core.credentials().CreateAuthenticator(ctx, &issuerv1.CreateAuthenticatorRequest{
			AccountId: graceAccountID, Email: "jörg.o'brien+lab_x~y-z@example.com",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(created.GetOtpauthUri()).To(Equal(
			"otpauth://totp/Konfidence:j%C3%B6rg.o%27brien%2Blab_x~y-z%40example.com?secret=" + created.GetKey() + "&issuer=Konfidence"))
	})

	It("hands out the secret only encrypted, and bound to the account", func(ctx SpecContext) {
		created, err := core.credentials().CreateAuthenticator(ctx, &issuerv1.CreateAuthenticatorRequest{
			AccountId: graceAccountID, Email: graceEmail,
		})
		Expect(err).NotTo(HaveOccurred())
		raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(created.GetKey())
		Expect(err).NotTo(HaveOccurred())
		Expect(raw).NotTo(BeEmpty())

		stored := created.GetSecret().GetCiphertext()
		Expect(stored).NotTo(BeEmpty())
		Expect(bytes.Contains(stored, raw)).To(BeFalse(), "a database copy holds no secret in the clear")
		Expect(bytes.Contains(stored, []byte(created.GetKey()))).To(BeFalse())

		opened, err := core.keyring.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, KeyId: created.GetSecret().GetKeyId(),
			Context: graceAccountID, Ciphertext: stored,
		})
		Expect(err).NotTo(HaveOccurred(), "the keyring opens it for the account")
		Expect(opened.GetPlaintext()).To(Equal(raw))
		_, err = core.keyring.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, KeyId: created.GetSecret().GetKeyId(),
			Context: adaAccountID, Ciphertext: stored,
		})
		Expect(err).To(HaveOccurred(), "the keyring opens it for no other account")
	})
})

// loginMember is what a person keeps after they joined with a password: the
// password, the key in the authenticator app, and the recovery codes.
type loginMember struct {
	accountID, name, email, password, key string
	recoveryCodes                         []string
}

// joinWithPassword prepares the password and the authenticator through the
// issuer, and stores the member as the core does when the person finishes an
// invite.
func (c *loginCore) joinWithPassword(ctx context.Context, accountID, name, email, password string) loginMember {
	GinkgoHelper()
	credentials := c.credentials()

	hashed, err := credentials.HashPassword(ctx, &issuerv1.HashPasswordRequest{Password: password})
	Expect(err).NotTo(HaveOccurred())
	created, err := credentials.CreateAuthenticator(ctx, &issuerv1.CreateAuthenticatorRequest{AccountId: accountID, Email: email})
	Expect(err).NotTo(HaveOccurred())
	confirmed, err := credentials.ConfirmAuthenticator(ctx, &issuerv1.ConfirmAuthenticatorRequest{
		AccountId: accountID,
		Secret:    created.GetSecret(),
		Code:      loginCode(created.GetKey(), c.now()),
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(confirmed.GetRecoveryCodes()).To(HaveLen(10))
	Expect(confirmed.GetRecoveryCodeHashes()).To(HaveLen(10))

	account := &loginAccount{
		id:           accountID,
		name:         name,
		email:        email,
		passwordHash: hashed.GetPasswordHash(),
		secret:       created.GetSecret(),
		lastStep:     confirmed.GetStep(),
	}
	for _, h := range confirmed.GetRecoveryCodeHashes() {
		account.recoveryCodes = append(account.recoveryCodes, &loginRecoveryCode{hash: h})
	}
	c.storeMember(account)

	return loginMember{
		accountID:     accountID,
		name:          name,
		email:         email,
		password:      password,
		key:           created.GetKey(),
		recoveryCodes: confirmed.GetRecoveryCodes(),
	}
}

// loginCode is the code that an authenticator app with key shows at the
// given time (RFC 6238: HMAC-SHA-1, 6 digits, 30 s steps).
func loginCode(key string, at time.Time) string {
	GinkgoHelper()
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	Expect(err).NotTo(HaveOccurred())

	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}

// loginWrongCode is a code that the authenticator app shows in none of the
// steps around the given time.
func loginWrongCode(key string, at time.Time) string {
	GinkgoHelper()
	valid := map[string]bool{}
	for _, d := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		valid[loginCode(key, at.Add(d))] = true
	}
	for _, guess := range []string{"000000", "123456", "999999", "424242"} {
		if !valid[guess] {
			return guess
		}
	}
	Fail("no wrong code found")
	return ""
}

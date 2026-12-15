package seal

import (
	"encoding/hex"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
)

var _ = Describe("seal", func() {
	Describe("PAE", func() {
		It("matches the example of the DSSE protocol", func() {
			Expect(string(PAE("http://example.com/HelloWorld", []byte("hello world")))).
				To(Equal("DSSEv1 29 http://example.com/HelloWorld 11 hello world"))
		})
	})

	Describe("Open", func() {
		var signer Signer

		BeforeEach(func() {
			signer = NewSigner("org/intent/1")
		})

		DescribeTable("with one changed part",
			func(change func(env *deployv1.Envelope, trusted Keyring), match types.GomegaMatcher) {
				env, err := signer.Sign(TypeIntent, &deployv1.IntentHeader{LandscapeId: "lsc_1", Sequence: 7})
				Expect(err).ToNot(HaveOccurred())
				trusted := Keyring{signer.ID: signer.Public()}
				change(env, trusted)

				header := &deployv1.IntentHeader{}
				_, err = Open(env, trusted, TypeIntent, header)
				Expect(err).To(match)
			},
			Entry("nothing changed", func(*deployv1.Envelope, Keyring) {}, Succeed()),
			Entry("a changed payload", func(env *deployv1.Envelope, _ Keyring) {
				env.Payload = append(env.Payload, 0x10, 0x08)
			}, MatchError(ErrSignature)),
			Entry("another payload type", func(env *deployv1.Envelope, _ Keyring) {
				env.PayloadType = TypeCheckpoint
			}, MatchError(ContainSubstring("payload type"))),
			Entry("a key that is not trusted", func(_ *deployv1.Envelope, trusted Keyring) {
				trusted["org/intent/1"] = NewSigner("somebody else").Public()
			}, MatchError(ErrSignature)),
		)
	})

	Describe("LogRoot", func() {
		// Expected values come from the definition in RFC 6962, section 2.1,
		// computed outside this package.
		DescribeTable("with a number of entries",
			func(entries []string, want string) {
				raw := make([][]byte, 0, len(entries))
				for _, e := range entries {
					raw = append(raw, []byte(e))
				}
				Expect(hex.EncodeToString(LogRoot(raw))).To(Equal(want))
			},
			Entry("one empty entry", []string{""}, "6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d"),
			Entry("two entries", []string{"a", "b"}, "b137985ff484fb600db93107c77b0365c80d78f5b429ded0fd97361d077999eb"),
			Entry("three entries", []string{"a", "b", "c"}, "36642e73c2540ab121e3a6bf9545b0a24982cd830eb13d3cd19de3ce6c021ec1"),
			Entry("five entries", []string{"a", "b", "c", "d", "e"}, "fe14a5426fbd70c0fa73f52342afed0da0bd23c4838662ccf6b88a3070ead97b"),
		)
	})

	Describe("ListRoot", func() {
		It("changes when two leaves swap places", func() {
			a, b := Leaf(nil, []byte("a")), Leaf(nil, []byte("b"))
			Expect(ListRoot([][]byte{a, b})).ToNot(Equal(ListRoot([][]byte{b, a})))
		})
	})
})

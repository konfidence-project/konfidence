package listfilter_test

import (
	"errors"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core/internal/listfilter"
)

// The fields of the member list and of the project list (member spec §6a, project spec §6).
var (
	memberFields  = map[string]listfilter.Ops{"text": listfilter.Contains, "role": listfilter.Equal}
	projectFields = map[string]listfilter.Ops{"text": listfilter.Contains}
)

// refusal is what a client reads from a refused filter.
type refusal struct {
	code       string
	reason     string
	violations []*errdetails.BadRequest_FieldViolation
}

func refusalOf(err error) refusal {
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	r := refusal{code: connectErr.Code().String()}
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		switch m := msg.(type) {
		case *errdetails.ErrorInfo:
			r.reason = m.GetReason()
		case *errdetails.BadRequest:
			r.violations = append(r.violations, m.GetFieldViolations()...)
		}
	}
	return r
}

// expectRefusedOnFilter checks that the client learns the filter is at fault, and returns the description it reads.
func expectRefusedOnFilter(err error) string {
	Expect(err).To(HaveOccurred(), "the list accepted the filter")
	r := refusalOf(err)
	Expect(r.code).To(Equal("invalid_argument"))
	Expect(r.reason).To(Equal("INVALID_REQUEST"))
	Expect(r.violations).To(HaveLen(1), "one violation tells the client what to fix")
	Expect(r.violations[0].GetField()).To(Equal("filter"))
	Expect(r.violations[0].GetDescription()).NotTo(BeEmpty(), "the description names the problem")
	return r.violations[0].GetDescription()
}

// termsOf joins n search terms on the name with the upper-case conjunction.
func termsOf(n int) string {
	terms := make([]string, n)
	for i := range terms {
		terms[i] = `text : "pay"`
	}
	return strings.Join(terms, " AND ")
}

var _ = Describe("a filter of a list", func() {
	DescribeTable("the member list refuses a filter it cannot read, and names the filter as the problem",
		func(expr string) {
			_, err := listfilter.Parse(expr, memberFields)
			expectRefusedOnFilter(err)
		},
		Entry("a search on a field the member list does not know", `colour = "red"`),
		Entry("a lower-case and between two searches", `text : "a" and text : "b"`),
		Entry("OR between two searches", `text : "a" OR text : "b"`),
		Entry("nine searches, one more than a list takes", termsOf(9)),
	)

	It("refuses an exact match on the name of a project, because the project list only searches names", func() {
		_, err := listfilter.Parse(`text = "pay"`, projectFields)
		expectRefusedOnFilter(err)
	})

	It("refuses a search of 513 bytes, one byte above the limit", func() {
		prefix, suffix := `text : "`, `"`
		expr := prefix + strings.Repeat("p", 513-len(prefix)-len(suffix)) + suffix
		Expect(expr).To(HaveLen(513))

		_, err := listfilter.Parse(expr, projectFields)
		expectRefusedOnFilter(err)
	})

	It("never repeats a searched address in its refusal, so the error leaks no address into logs or screens", func() {
		_, err := listfilter.Parse(`mail = "jo@example.com"`, memberFields)

		description := expectRefusedOnFilter(err)
		Expect(description).NotTo(ContainSubstring("jo@example.com"))
		Expect(err.Error()).NotTo(ContainSubstring("jo@example.com"), "the message of the error holds no address either")
	})
})

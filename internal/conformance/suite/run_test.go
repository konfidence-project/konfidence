package suite

import (
	"context"
	"time"

	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

func registerRunImplementationSpecs() {
	ginkgo.Describe("Suite invocation", func() {
		ginkgo.It("honors cancellation before execution", func() {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			options := DefaultOptions()
			options.ReportDir = ginkgo.GinkgoT().TempDir()
			_, err := Run(ctx, &setup.Inputs{}, options)
			gomega.Expect(err).To(gomega.MatchError(context.Canceled))
		})
		ginkgo.DescribeTable("rejects invalid timeout options before constructing a Ginkgo tree", func(timeout time.Duration) {
			options := DefaultOptions()
			options.Timeout = timeout
			_, err := Run(context.Background(), nil, options)
			gomega.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("timeout must be a positive duration")))
		},
			ginkgo.Entry("zero", time.Duration(0)),
			ginkgo.Entry("negative", -time.Second),
		)
		ginkgo.It("rejects impossible observation timing before constructing a Ginkgo tree", func() {
			options := DefaultOptions()
			options.Timeout = foreignTargetObservation
			_, err := Run(context.Background(), nil, options)
			gomega.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("fixed 10s observation window")))
		})
	})
}

package suite

import (
	"context"

	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

func registerRunImplementationSpecs() {
	ginkgo.Describe("Suite invocation", func() {
		ginkgo.It("honors cancellation before execution", func() {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, err := Run(ctx, &setup.Inputs{}, Options{ReportDir: ginkgo.GinkgoT().TempDir()})
			gomega.Expect(err).To(gomega.MatchError(context.Canceled))
		})
	})
}

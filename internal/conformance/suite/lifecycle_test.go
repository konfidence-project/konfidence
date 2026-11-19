package suite

import (
	"time"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

func registerLifecycleTimingImplementationSpecs() {
	ginkgo.Describe("Lifecycle timeouts", func() {
		ginkgo.It("uses bounded defaults when explicitly requested", func() {
			options := DefaultOptions()
			gomega.Expect(options.Timeout).To(gomega.Equal(30 * time.Second))
			gomega.Expect(options.CleanupTimeout).To(gomega.Equal(15 * time.Second))
			gomega.Expect(options.ValidateTimeouts()).To(gomega.Succeed())
		})
		ginkgo.It("rejects zero-value programmatic options", func() {
			gomega.Expect((Options{}).ValidateTimeouts()).To(gomega.MatchError(gomega.ContainSubstring("timeout must be a positive duration")))
		})
		ginkgo.DescribeTable("rejects nonpositive durations for all callers",
			func(name string, value time.Duration) {
				options := DefaultOptions()
				switch name {
				case "timeout":
					options.Timeout = value
				case "cleanup-timeout":
					options.CleanupTimeout = value
				}
				gomega.Expect(options.ValidateTimeouts()).To(gomega.MatchError(gomega.ContainSubstring(name + " must be a positive duration")))
			},
			ginkgo.Entry("zero test timeout", "timeout", time.Duration(0)),
			ginkgo.Entry("negative test timeout", "timeout", -time.Second),
			ginkgo.Entry("zero cleanup timeout", "cleanup-timeout", time.Duration(0)),
			ginkgo.Entry("negative cleanup timeout", "cleanup-timeout", -time.Second),
		)
	})
}

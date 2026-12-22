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
			gomega.Expect(options.Timeout).To(gomega.Equal(2 * time.Minute))
			gomega.Expect(options.CleanupTimeout).To(gomega.Equal(time.Minute))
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
		ginkgo.DescribeTable("enforces a general minimum timeout regardless of label selection",
			func(filter string, timeout time.Duration, rejected bool) {
				options := DefaultOptions()
				options.LabelFilter = filter
				options.Timeout = timeout
				err := options.Validate()
				if rejected {
					gomega.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("fixed 20s observation budget")))
				} else {
					gomega.Expect(err).NotTo(gomega.HaveOccurred())
				}
			},
			ginkgo.Entry("all specs below a single window", "", 9*time.Second, true),
			ginkgo.Entry("above one window but below the recovery budget", "", 11*time.Second, true),
			ginkgo.Entry("below the recovery budget", "", 19*time.Second, true),
			ginkgo.Entry("at the recovery budget boundary", "", requiredObservationTime, true),
			ginkgo.Entry("a single keyword", "0018", time.Second, true),
			ginkgo.Entry("an inherited group label", "DeploymentTarget", time.Second, true),
			ginkgo.Entry("a mixed selection", "0027 || 0018", time.Second, true),
			ginkgo.Entry("a regex selection", "/001[89]/", time.Second, true),
			ginkgo.Entry("an exclusion filter", "!0018", time.Second, true),
			ginkgo.Entry("a non-observation test", "0027", time.Millisecond, true),
			ginkgo.Entry("all observations excluded", "DeploymentTarget && !(0018 || 0019 || 0023)", time.Second, true),
			ginkgo.Entry("an empty selection", "unknown", time.Second, true),
			ginkgo.Entry("a contradictory selection", "0018 && !DeploymentTarget", time.Second, true),
			ginkgo.Entry("the artifact group cannot bypass the minimum", "ArtifactDeployment", 20*time.Second, true),
			ginkgo.Entry("a recovery keyword cannot bypass the minimum", "0062", 15*time.Second, true),
			ginkgo.Entry("above the budget boundary", "0018", requiredObservationTime+time.Nanosecond, false),
			ginkgo.Entry("the defaults provide room", "", DefaultOptions().Timeout, false),
		)
	})
}

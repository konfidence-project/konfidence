package runtime_test

import (
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/internal/runtime"
)

var _ = Describe("The public URL of the installation", func() {
	Context("when the operator sets it to an IP address", func() {
		It("refuses to start and names the key and the rule, because a passkey cannot use an IP address", func() {
			logs := captureLogs()
			proc := newProcess(GinkgoT().TempDir())
			path := proc.writeConfigWith("publicURL: https://10.0.0.1\n", "")
			done := runProcess(path, []string{"core"}, []runtime.Component{newTestCore(coreOptions{})})

			var err error
			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
			Expect(err).To(HaveOccurred())
			Expect(err.Error() + logs.String()).To(And(
				ContainSubstring("publicURL"),
				ContainSubstring("IP address"),
			))
			Expect(proc.readyz()).NotTo(Equal(http.StatusOK))
		})
	})
})

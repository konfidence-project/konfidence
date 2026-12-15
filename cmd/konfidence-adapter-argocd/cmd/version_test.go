package cmd_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"git.konfidence.cloud/cmd/konfidence-adapter-argocd/cmd"
)

var _ = Describe("konfidence-adapter-argocd version", func() {
	It("prints the version it was built with", func() {
		out, err := execute(cmd.Deps{Version: "2.0.0-rc.1"}, "version")

		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("2.0.0-rc.1\n"))
	})
})

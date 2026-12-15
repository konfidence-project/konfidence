package cmd_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"git.konfidence.cloud/cmd/konfidence/cmd"
)

var _ = Describe("konfidence completion", func() {
	DescribeTable("prints a completion script for the shell the user names",
		func(shell string) {
			out, err := execute(cmd.Deps{Version: "dev"}, "completion", shell)

			Expect(err).NotTo(HaveOccurred())
			Expect(out).To(ContainSubstring("konfidence"))
		},
		Entry("bash", "bash"),
		Entry("zsh", "zsh"),
		Entry("fish", "fish"),
		Entry("PowerShell", "powershell"),
	)

	It("refuses a shell it has no script for", func() {
		out, err := execute(cmd.Deps{Version: "dev"}, "completion", "tcsh")

		Expect(err).To(HaveOccurred())
		Expect(out).To(BeEmpty())
	})
})

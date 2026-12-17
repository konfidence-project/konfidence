package cmd_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/cmd/konfidence/cmd"
)

var _ = Describe("konfidence config defaults", func() {
	It("prints the section of every component of the binary with its keys", func() {
		out, err := execute(cmd.Deps{}, "config", "defaults")

		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(And(
			MatchRegexp(`(?m)^core:`),
			MatchRegexp(`(?m)^  listen:`),
			MatchRegexp(`(?m)^  database:`),
			MatchRegexp(`(?m)^  ui:`),
		))
	})

	It("shows the key file of the keyring as unset, never as a path in the folder of a person", func() {
		out, err := execute(cmd.Deps{}, "config", "defaults")

		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(MatchRegexp(`(?m)^keyring:\n(?:  .*\n)*  file: (?:''|"")$`))
	})
})

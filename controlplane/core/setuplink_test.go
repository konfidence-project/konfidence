package core_test

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/internal/runtime"
)

// loggedURL reads the attribute url of the first `setup link` line.
func loggedURL(logs string) string {
	lines := linesWith(logs, `msg="setup link"`)
	if len(lines) == 0 {
		return ""
	}
	m := regexp.MustCompile(`\burl=("(?:[^"\\]|\\.)*"|\S+)`).FindStringSubmatch(lines[0])
	Expect(m).NotTo(BeNil(), "the setup link line carries no url: %s", lines[0])
	if !strings.HasPrefix(m[1], `"`) {
		return m[1]
	}
	url, err := strconv.Unquote(m[1])
	Expect(err).NotTo(HaveOccurred())
	return url
}

var _ = Describe("the setup link at the start of the core", func() {
	It("stops a core without a public URL and names the key", func() {
		configPath := writeConfig(configFile(freePorts(), settings{databaseURL: migratedDatabase(), withoutPublicURL: true}))

		// The test issuer refuses an empty public URL too, so only the core runs:
		// the refusal must come from the core itself.
		logs, err := runRegistryUntilExit(configPath, []runtime.Component{core.Component()})

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("publicURL"))
	})

	It("shows a developer a setup link that opens the setup page and begins the setup", func() {
		p := startReady(core.NewTestComponent(nil, builtUI()), settings{logLink: true})

		Eventually(func() string { return loggedURL(p.logs.String()) }, 15*time.Second, 100*time.Millisecond).
			Should(HavePrefix(p.origin + "/setup#"))
		Expect(linesWith(p.logs.String(), `msg="setup link"`)[0]).To(And(ContainSubstring("level=INFO"), ContainSubstring("expires_at=")))

		page := p.get("/setup")
		Expect(page.status).To(Equal(http.StatusOK))
		Expect(page.body).To(Equal(builtIndex))

		token := strings.TrimPrefix(loggedURL(p.logs.String()), p.origin+"/setup#")
		_, err := p.beginSetup(token)
		Expect(err).NotTo(HaveOccurred())
	})

	It("shows no setup link in a production start", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})

		Consistently(func() []string { return linesWith(p.logs.String(), `msg="setup link"`) }, 2*time.Second, 100*time.Millisecond).
			Should(BeEmpty())
	})
})

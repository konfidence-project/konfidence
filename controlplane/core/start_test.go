package core_test

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// embeddedVersions returns the version of each migration the binary embeds,
// read from the leading digits of the file names.
func embeddedVersions() []int {
	files, err := fs.Glob(migrations(), "*.sql")
	Expect(err).NotTo(HaveOccurred())
	Expect(files).NotTo(BeEmpty())
	var versions []int
	for _, f := range files {
		digits := regexp.MustCompile(`^\d+`).FindString(f)
		v, err := strconv.Atoi(digits)
		Expect(err).NotTo(HaveOccurred())
		versions = append(versions, v)
	}
	return versions
}

// namesAVersion reports whether a log line names one of the versions.
func namesAVersion(line string, versions []int) bool {
	for _, v := range versions {
		if regexp.MustCompile(`(^|\D)0*` + strconv.Itoa(v) + `(\D|$)`).MatchString(line) {
			return true
		}
	}
	return false
}

func linesWith(logs, text string) []string {
	var lines []string
	for line := range strings.Lines(logs) {
		if strings.Contains(line, text) {
			lines = append(lines, line)
		}
	}
	return lines
}

var _ = Describe("the start of the core", func() {
	It("answers a public call and reports ready in single-binary mode", func() {
		p := start(core.Component(), settings{databaseURL: migratedDatabase()})

		res, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetSetupState().GetPhase()).To(Equal(setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED))
		Eventually(p.readyz, 15*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK))
	})

	It("stops at a typo in the core section and names its key path", func() {
		config := configFile(freePorts(), settings{databaseURL: "postgres://konfidence@127.0.0.1:5432/konfidence"})
		configPath := writeConfig(strings.Replace(config, "  database:", "  databse:", 1))

		logs, err := runUntilExit(core.Component(), configPath)

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("core.databse"))
	})

	It("stops at a typo in the certificate of a port and names its key path", func() {
		files, _ := selfSignedCertificate()
		config := configFile(freePorts(), settings{databaseURL: "postgres://konfidence@127.0.0.1:5432/konfidence", publicTLS: &files})
		configPath := writeConfig(strings.Replace(config, ", key: ", ", kye: ", 1))

		logs, err := runUntilExit(core.Component(), configPath)

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("core.listen.public.tls.kye"))
	})

	It("stops without a database URL and names the key", func() {
		configPath := writeConfig(configFile(freePorts(), settings{databaseURL: ""}))

		logs, err := runUntilExit(core.Component(), configPath)

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("core.database.url"))
	})

	It("stops at a sudo length longer than a session and names the key", func() {
		configPath := writeConfig(configFile(freePorts(),
			settings{databaseURL: "postgres://konfidence@127.0.0.1:5432/konfidence", sudoLength: "13h"}))

		logs, err := runUntilExit(core.Component(), configPath)

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("core.sudo.length"))
	})

	It("stops at a trusted proxy that is no CIDR and names the key with its index", func() {
		configPath := writeConfig(configFile(freePorts(), settings{
			databaseURL:    "postgres://konfidence@127.0.0.1:5432/konfidence",
			trustedProxies: []string{"10.0.0.0/8", "10.0.0.1"},
		}))

		logs, err := runUntilExit(core.Component(), configPath)

		Expect(err).To(HaveOccurred())
		Expect(err.Error() + logs).To(ContainSubstring("core.http.trustedProxies[1]"))
	})

	Context("on a database without its migrations", func() {
		var p *process

		BeforeEach(func() {
			p = start(core.Component(), settings{databaseURL: emptyDatabase()})
		})

		It("stays unready and tells the operator which migration is missing and how to apply it", func() {
			Eventually(func() []string { return linesWith(p.logs.String(), "konfidence schema migrate") },
				15*time.Second, 100*time.Millisecond).ShouldNot(BeEmpty())

			Expect(p.readyz()).To(Equal(http.StatusServiceUnavailable))
			versions := embeddedVersions()
			Expect(linesWith(p.logs.String(), "konfidence schema migrate")).To(
				ContainElement(Satisfy(func(line string) bool { return namesAVersion(line, versions) })))
		})

		It("turns ready once the operator runs the migration", func() {
			Expect(p.readyz()).To(Equal(http.StatusServiceUnavailable))

			Expect(core.MigrateSchema(context.Background(), p.configPath)).To(Succeed())

			Eventually(p.readyz, 15*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK))
		})
	})

	It("serves the public port over TLS with the certificate from its files", func() {
		files, cert := selfSignedCertificate()
		p := startReady(core.Component(), settings{publicTLS: &files})

		resp, err := trustingClient(cert).Get(p.publicURL() + "/api/openapi.json")

		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = resp.Body.Close() }()
		Expect(resp.TLS).NotTo(BeNil())
		Expect(resp.TLS.PeerCertificates).NotTo(BeEmpty())
		Expect(bytes.Equal(resp.TLS.PeerCertificates[0].Raw, cert.Raw)).To(BeTrue())
	})
})

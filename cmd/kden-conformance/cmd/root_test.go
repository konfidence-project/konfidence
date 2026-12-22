package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/konfidence-project/konfidence/pkg/build"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func registerCommandImplementationSpecs() {
	Describe("Conformance command", func() {
		It("defines the report directory default on the run flag", func() {
			command, _, err := NewCommand().Find([]string{"run"})
			Expect(err).NotTo(HaveOccurred())
			directory, err := command.Flags().GetString("report-dir")
			Expect(err).NotTo(HaveOccurred())
			Expect(directory).To(Equal("conformance-results"))
		})
		DescribeTable("defines optional timeout flags with lifecycle defaults", func(name string, expected time.Duration) {
			command, _, err := NewCommand().Find([]string{"run"})
			Expect(err).NotTo(HaveOccurred())
			duration, err := command.Flags().GetDuration(name)
			Expect(err).NotTo(HaveOccurred())
			Expect(duration).To(Equal(expected))
		},
			Entry("overall test timeout", "timeout", 30*time.Second),
			Entry("cleanup requests", "cleanup-timeout", 15*time.Second),
		)
		DescribeTable("validates timeout flags before contacting Kubernetes", func(name, value string) {
			command := NewCommand()
			command.SetArgs([]string{"run", "--preset-namespace", "preset", "--" + name + "=" + value})
			err := command.Execute()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(name))
		},
			Entry("malformed test timeout", "timeout", "invalid"),
			Entry("zero test timeout", "timeout", "0s"),
			Entry("negative test timeout", "timeout", "-1s"),
			Entry("malformed cleanup timeout", "cleanup-timeout", "invalid"),
			Entry("zero cleanup timeout", "cleanup-timeout", "0s"),
			Entry("negative cleanup timeout", "cleanup-timeout", "-1s"),
		)

		It("rejects malformed label filters before contacting Kubernetes", func() {
			command := NewCommand()
			command.SetArgs([]string{"run", "--preset-namespace", "preset", "--label-filter", "0026 &&"})
			err := command.Execute()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("label-filter"))
		})
		DescribeTable("rejects insufficient timeouts before loading the preset regardless of labels", func(filter, timeout string) {
			command := NewCommand()
			command.SetArgs([]string{
				"run", "--preset-namespace", "preset",
				"--kubeconfig", filepath.Join(GinkgoT().TempDir(), "nonexistent-kubeconfig"),
				"--label-filter", filter, "--timeout", timeout,
			})
			err := command.Execute()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("timeout"))
			Expect(err.Error()).To(ContainSubstring("fixed 10s observation window"))
			Expect(err.Error()).NotTo(ContainSubstring("setup failed"))
		},
			Entry("all tests", "", "9s"),
			Entry("one keyword", "0018", "10s"),
			Entry("group selection", "DeploymentTarget", "1s"),
			Entry("a set containing an observation", "0027 || 0023", "5s"),
			Entry("a test without a fixed observation", "0027", "1s"),
			Entry("no matching tests", "unknown", "1s"),
		)
		It("accepts timeouts above the fixed observation window", func() {
			command := NewCommand()
			command.SetArgs([]string{
				"run", "--preset-namespace", "preset", "--timeout", "11s",
				"--kubeconfig", filepath.Join(GinkgoT().TempDir(), "nonexistent-kubeconfig"),
			})
			err := command.Execute()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("setup failed"))
			Expect(err.Error()).NotTo(ContainSubstring("observation window"))
		})

		DescribeTable("shows help without executing the suite", func(args []string, runHelp bool) {
			command := NewCommand()
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(args)
			Expect(command.Execute()).To(Succeed())
			Expect(output.String()).To(ContainSubstring("kden-conformance"))
			if runHelp {
				Expect(output.String()).To(ContainSubstring("--preset-namespace"))
				Expect(output.String()).To(ContainSubstring("--report-dir"))
				Expect(output.String()).To(ContainSubstring("--timeout"))
				Expect(output.String()).NotTo(ContainSubstring("--observation-timeout"))
				Expect(output.String()).To(ContainSubstring("--cleanup-timeout"))
				Expect(output.String()).To(ContainSubstring("--label-filter"))
				Expect(output.String()).NotTo(ContainSubstring("--artifact-reference"))
			} else {
				Expect(output.String()).To(ContainSubstring("run"))
				Expect(output.String()).To(ContainSubstring("version"))
			}
			Expect(output.String()).NotTo(ContainSubstring("Executed "))
		},
			Entry("no subcommand", []string{}, false),
			Entry("root help", []string{"--help"}, false),
			Entry("run help", []string{"run", "--help"}, true),
		)

		DescribeTable("rejects invalid arguments", func(args []string) {
			command := NewCommand()
			command.SetArgs(args)
			Expect(command.Execute()).NotTo(Succeed())
		},
			Entry("unknown command", []string{"unexpected"}),
			Entry("unknown flag", []string{"--unknown"}),
			Entry("removed version flag", []string{"--version"}),
			Entry("removed context flag", []string{"--context", "test"}),
			Entry("old registry config flag", []string{"--registry-config", "config.json"}),
			Entry("version positional argument", []string{"version", "unexpected"}),
			Entry("version output flag", []string{"version", "--output", "json"}),
			Entry("missing run inputs", []string{"run"}),
			Entry("run positional argument", []string{"run", "unexpected"}),
			Entry("removed artifact flag", []string{"run", "--artifact-reference", "registry.example.com/app:1.0.0"}),
			Entry("removed target flag", []string{"run", "--deployment-target-spec", "target.yaml"}),
			Entry("removed target setup flag", []string{"run", "--target-setup", "setup.yaml"}),
			Entry("removed registry flag", []string{"run", "--ocm-registry-config", "registry.yaml"}),
			Entry("invalid namespace", []string{"run", "--preset-namespace", "INVALID"}),
			Entry("execution flags at root", []string{"--preset-namespace", "preset"}),
		)

		It("prints version metadata as JSON without suite inputs", func() {
			command := NewCommand()
			command.SetArgs([]string{"version"})
			var stdout, stderr bytes.Buffer
			command.SetOut(&stdout)
			command.SetErr(&stderr)
			Expect(command.Execute()).To(Succeed())
			var info build.Info
			Expect(json.Unmarshal(stdout.Bytes(), &info)).To(Succeed())
			Expect(info).To(Equal(build.Current()))
			Expect(stderr.String()).To(BeEmpty())
		})

		It("reports scenario setup failures through the CLI and writes both reports", func() {
			executable, err := os.Executable()
			Expect(err).NotTo(HaveOccurred())
			command := exec.Command(executable, "-test.run=^TestConformanceCommands$")
			command.Env = append(os.Environ(), "KDEN_CONFORMANCE_COMMAND_FIXTURE=scenarios",
				"KDEN_CONFORMANCE_COMMAND_FIXTURE_DIR="+GinkgoT().TempDir())
			output, err := command.CombinedOutput()
			Expect(err).NotTo(HaveOccurred(), string(output))
		})
	})
}

// runScenarioFixture runs the embedded suite against a read-only API. Preset
// discovery succeeds, but scenario resource creation must fail and be reported.
func runScenarioFixture(t *testing.T) {
	g := NewWithT(t)
	directory := os.Getenv("KDEN_CONFORMANCE_COMMAND_FIXTURE_DIR")
	server := presetAPIServer()
	defer server.Close()
	files := map[string]string{
		"kubeconfig": fmt.Sprintf(`
apiVersion: v1
kind: Config
clusters:
- name: test
  cluster:
    server: %s
contexts:
- name: test
  context:
    cluster: test
current-context: test
`, server.URL),
	}
	for name, data := range files {
		g.Expect(os.WriteFile(filepath.Join(directory, name), []byte(data), 0600)).To(Succeed())
	}
	command := NewCommand()
	command.SetArgs([]string{
		"run",
		"--kubeconfig", filepath.Join(directory, "kubeconfig"),
		"--preset-namespace", "preset",
		"--report-dir", filepath.Join(directory, "reports"),
		"--timeout", "11s",
		"--cleanup-timeout", "3s",
	})
	var output bytes.Buffer
	command.SetOut(&output)
	g.Expect(command.Execute()).NotTo(Succeed())
	g.Expect(output.String()).To(ContainSubstring("Reports:"))
	for _, name := range []string{"junit.xml", "report.json"} {
		_, err := os.Stat(filepath.Join(directory, "reports", name))
		g.Expect(err).NotTo(HaveOccurred(), "missing report %s", name)
	}
	data, err := os.ReadFile(filepath.Join(directory, "reports", "report.json"))
	g.Expect(err).NotTo(HaveOccurred())
	var reports []struct {
		SuiteSucceeded bool
	}
	g.Expect(json.Unmarshal(data, &reports)).To(Succeed())
	g.Expect(reports).To(HaveLen(1))
	g.Expect(reports[0].SuiteSucceeded).To(BeFalse())
}

// presetAPIServer exposes a read-only Kubernetes API for the command integration
// fixture, including discovery endpoints used by controller-runtime's mapper.
func presetAPIServer() *httptest.Server {
	groupVersion := "konfidence.cloud/v1alpha1"
	group := metav1.APIGroup{
		Name:             "konfidence.cloud",
		Versions:         []metav1.GroupVersionForDiscovery{{GroupVersion: groupVersion, Version: "v1alpha1"}},
		PreferredVersion: metav1.GroupVersionForDiscovery{GroupVersion: groupVersion, Version: "v1alpha1"},
	}
	resources := map[string]any{
		"/api":  &metav1.APIVersions{TypeMeta: metav1.TypeMeta{Kind: "APIVersions", APIVersion: "v1"}, Versions: []string{"v1"}},
		"/apis": &metav1.APIGroupList{TypeMeta: metav1.TypeMeta{Kind: "APIGroupList", APIVersion: "v1"}, Groups: []metav1.APIGroup{group}},
		"/api/v1": &metav1.APIResourceList{GroupVersion: "v1", APIResources: []metav1.APIResource{
			{Name: "namespaces", Kind: "Namespace"},
			{Name: "configmaps", Kind: "ConfigMap", Namespaced: true},
			{Name: "secrets", Kind: "Secret", Namespaced: true},
		}},
		"/apis/konfidence.cloud/v1alpha1": &metav1.APIResourceList{GroupVersion: groupVersion, APIResources: []metav1.APIResource{
			{Name: "deploymenttargets", Kind: "DeploymentTarget", Namespaced: true},
		}},
		"/api/v1/namespaces/preset": &corev1.Namespace{
			TypeMeta:   metav1.TypeMeta{Kind: "Namespace", APIVersion: "v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "preset"},
		},
		"/api/v1/namespaces/preset/configmaps": &corev1.ConfigMapList{
			TypeMeta: metav1.TypeMeta{Kind: "ConfigMapList", APIVersion: "v1"},
			Items: []corev1.ConfigMap{{
				ObjectMeta: metav1.ObjectMeta{Name: "artifact", Namespace: "preset",
					Annotations: map[string]string{setup.ConformanceAnnotation: "artifact"}},
				Data: map[string]string{"artifactReference": "registry.example.com/app:1.0.0"},
			}},
		},
		"/apis/konfidence.cloud/v1alpha1/namespaces/preset/deploymenttargets": &konfidence.DeploymentTargetList{
			TypeMeta: metav1.TypeMeta{Kind: "DeploymentTargetList", APIVersion: groupVersion},
			Items: []konfidence.DeploymentTarget{{
				ObjectMeta: metav1.ObjectMeta{Name: "target", Namespace: "preset",
					Annotations: map[string]string{setup.ConformanceAnnotation: "deployment-target"}},
				Spec: konfidence.DeploymentTargetSpec{ArtifactType: "app.example.com"},
			}},
		},
		"/api/v1/namespaces/preset/secrets": &corev1.SecretList{
			TypeMeta: metav1.TypeMeta{Kind: "SecretList", APIVersion: "v1"},
		},
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		object, ok := resources[request.URL.Path]
		if !ok {
			http.NotFound(w, request)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(object)
	}))
}

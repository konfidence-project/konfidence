package cmd_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/cmd/konfidence/cmd"
)

// runAsBinary makes the test binary act as `konfidence`, so a test can start
// replicas as processes of their own.
const runAsBinary = "KONFIDENCE_TEST_RUN_AS_BINARY"

func TestMain(m *testing.M) {
	if os.Getenv(runAsBinary) == "1" {
		os.Exit(runBinary(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// runBinary does what main of konfidence does, and returns its exit code.
func runBinary(args []string) int {
	root := cmd.NewCommand(cmd.Deps{Version: "test"})
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}

func TestCommands(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "konfidence commands")
}

// execute runs konfidence with args the way a shell would and returns what it
// printed to stdout.
func execute(deps cmd.Deps, args ...string) (string, error) {
	root := cmd.NewCommand(deps)
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	err := root.Execute()
	return stdout.String(), err
}

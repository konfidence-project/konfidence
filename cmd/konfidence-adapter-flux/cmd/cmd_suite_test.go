package cmd_test

import (
	"bytes"
	"io"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"git.konfidence.cloud/cmd/konfidence-adapter-flux/cmd"
)

func TestCommands(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "konfidence-adapter-flux commands")
}

// execute runs konfidence-adapter-flux with args the way a shell would and returns what it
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

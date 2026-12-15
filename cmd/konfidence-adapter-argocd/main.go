package main

import (
	"os"

	"git.konfidence.cloud/cmd/konfidence-adapter-argocd/cmd"
)

// The linker sets version through -ldflags "-X main.version=...", and -X
// only reaches a package-level string variable.
var version = "dev"

func main() {
	if err := cmd.NewCommand(cmd.Deps{Version: version}).Execute(); err != nil {
		os.Exit(1)
	}
}

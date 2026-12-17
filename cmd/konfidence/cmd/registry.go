package cmd

import (
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/issuer"
	"konfidence.cloud/controlplane/keyring"
	"konfidence.cloud/internal/runtime"
)

// registry lists the components of this binary (D-600).
func registry() []runtime.Component {
	return []runtime.Component{core.Component(), issuer.Component(), keyring.Component()}
}

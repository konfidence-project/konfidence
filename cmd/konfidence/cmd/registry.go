package cmd

import (
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/internal/runtime"
)

// registry lists the components of this binary. P1 has only the core (D-588).
func registry() []runtime.Component {
	return []runtime.Component{core.Component()}
}

// Package deps carries what the commands of konfidence need from the outside.
package deps

import "konfidence.cloud/internal/runtime"

// Deps carries what the commands of konfidence need from the outside.
type Deps struct {
	// Version is the version the binary was built with.
	Version string
	// Registry lists the components the binary can run. The root fills it
	// when it is nil.
	Registry []runtime.Component
}

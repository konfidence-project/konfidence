package core

import (
	"io/fs"

	"connectrpc.com/connect/v2"

	"konfidence.cloud/internal/runtime"
)

// NewTestComponent builds the core with public methods that only tests
// register, such as the chain test service of D-577, and with the UI files a
// test chooses. A nil ui keeps the embedded UI of the binary.
func NewTestComponent(publicMethods []connect.Method, ui fs.FS) runtime.Component {
	return newComponent(options{publicMethods: publicMethods, ui: ui})
}

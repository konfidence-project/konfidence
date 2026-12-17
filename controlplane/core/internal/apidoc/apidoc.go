// Package apidoc holds the OpenAPI description of the public API, generated
// by protoc-gen-connect-openapi (D-544).
package apidoc

import _ "embed"

//go:embed openapi.json
var openapi []byte

// JSON returns the OpenAPI document. The caller must not change it.
func JSON() []byte {
	return openapi
}

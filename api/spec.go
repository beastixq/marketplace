// Package api embeds the canonical external HTTP specification.
package api

import _ "embed"

// Specification is the single source served by Swagger UI.
//
//go:embed openapi.yaml
var Specification []byte

// Package protocol provides the Workstave v1 contracts without a runtime dependency.
package protocol

import _ "embed"

//go:embed schemas/main-reply.schema.json
var mainReply string

// MainReplySchema returns the strict JSON Schema used for structured Main replies.
func MainReplySchema() string { return mainReply }

//go:embed openapi.json
var openAPI string

// OpenAPI returns the OpenAPI 3.1 document for the local HTTP and SSE binding.
func OpenAPI() string { return openAPI }

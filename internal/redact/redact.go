// Package redact masks supported credential formats in Harness output before it is retained.
package redact

import "regexp"

var credential = regexp.MustCompile(`\b(sk-|gh[pousr]_|github_pat_)[A-Za-z0-9*_-]{6,}`)
var bearer = regexp.MustCompile(`(?i)(\bBearer[ \t]+)[A-Za-z0-9._~+/*=-]+`)

// Bytes masks sk-style keys, GitHub tokens and Bearer credentials. It preserves the credential
// prefix so error messages remain identifiable. Unknown credential formats require new coverage.
// Bearer values are opaque, so a following word that matches token syntax is also masked.
func Bytes(value []byte) []byte {
	value = bearer.ReplaceAll(value, []byte("${1}<redacted>"))
	return credential.ReplaceAll(value, []byte("${1}<redacted>"))
}

// String applies the same masking to text responses and error messages.
func String(value string) string { return string(Bytes([]byte(value))) }

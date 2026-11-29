package codex

import (
	"strings"
	"testing"
)

func TestRedactSupportedCredentials(t *testing.T) {
	for _, value := range []string{
		"sk-" + strings.Repeat("example", 4),
		"ghp_" + strings.Repeat("example", 5),
		"github_pat_" + strings.Repeat("example", 8),
		"Bearer " + strings.Repeat("example", 4),
	} {
		masked := string(Redact([]byte(value)))
		if strings.Contains(masked, "example") {
			t.Error("supported synthetic credential was retained")
		}
		if again := string(Redact([]byte(masked))); again != masked {
			t.Error("redacting twice changed the masked result")
		}
	}
}

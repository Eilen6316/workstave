package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSupportedFormats(t *testing.T) {
	for _, prefix := range []string{"sk-", "sk-ant-", "sk-proj-", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "Bearer ", "bearer\t"} {
		t.Run(prefix, func(t *testing.T) {
			value := prefix + strings.Repeat("example", 8)
			masked := String(value)
			if strings.Contains(masked, "example") || !strings.Contains(masked, "<redacted>") {
				t.Fatal("supported synthetic credential was retained")
			}
			if String(masked) != masked {
				t.Fatal("redaction is not idempotent")
			}
		})
	}
}

func TestRedactionPreservesJSONAndOrdinaryText(t *testing.T) {
	ordinary := "JWT is required. GitHub authentication is supported. task-review task-0123456789ab flask-server"
	if String(ordinary) != ordinary {
		t.Fatalf("ordinary text changed: %q", String(ordinary))
	}
	// The Bearer scheme accepts opaque values, including this syntactically valid word.
	if String("Bearer authentication") != "Bearer <redacted>" {
		t.Fatal("a syntactically valid Bearer value was retained")
	}
	encoded, err := json.Marshal(map[string]string{"message": "Bearer sk-" + strings.Repeat("example", 5)})
	if err != nil {
		t.Fatal(err)
	}
	masked := Bytes(encoded)
	var decoded map[string]string
	if err := json.Unmarshal(masked, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["message"] != "Bearer <redacted>" {
		t.Fatal("JSON string credential was retained or masking changed the prefix")
	}
}

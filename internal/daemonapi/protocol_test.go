package daemonapi

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Eilen6316/workstave/protocol"
)

func TestOpenAPIRoutes(t *testing.T) {
	srv, _, _ := openTestAPI(t)
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(protocol.OpenAPI()), &doc); err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	seen := make(map[string]bool)
	for path, methods := range doc.Paths {
		for method, op := range methods {
			if op.OperationID == "" || seen[op.OperationID] {
				t.Fatalf("missing or duplicate operation ID for %s %s", method, path)
			}
			seen[op.OperationID] = true
			req := httptest.NewRequest(strings.ToUpper(method), param.ReplaceAllString(path, "example"), nil)
			_, pattern := srv.mux.Handler(req)
			if want := req.Method + " " + path; pattern != want {
				t.Errorf("route = %q, want %q", pattern, want)
			}
		}
	}
	if len(seen) != 42 {
		t.Fatalf("got %d documented operations, want 42", len(seen))
	}
}

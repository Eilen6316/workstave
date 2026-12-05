package appserver

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestCallRedactsResultsNotificationsAndErrors(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "requests")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	value := strings.Repeat("example", 8)
	stream := `{"method":"item/completed","params":{"text":"ghp_` + value + `"}}` + "\n" +
		`{"id":1,"result":{"text":"github_pat_` + value + `"}}` + "\n" +
		`{"id":2,"error":{"code":-1,"message":"Bearer ` + value + `"}}` + "\n"
	client := &Client{in: in, sc: bufio.NewScanner(strings.NewReader(stream))}
	result, err := client.Call("first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(result), "example") || !strings.Contains(string(result), "<redacted>") {
		t.Fatal("RPC result retained a synthetic credential")
	}
	if len(client.Notes) != 1 || strings.Contains(string(client.Notes[0].Params), "example") {
		t.Fatal("RPC notification retained a synthetic credential")
	}
	if _, err := client.Call("second", nil); err == nil || strings.Contains(err.Error(), "example") || !strings.Contains(err.Error(), "<redacted>") {
		t.Fatal("RPC error was absent or retained a synthetic credential")
	}
}

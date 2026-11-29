package appserver

import (
	"encoding/json"
	"testing"
)

func TestCompletedUserMessagesUseItemType(t *testing.T) {
	notes := []Msg{
		{Method: "item/completed", Params: json.RawMessage(`{"item":{"type":"agentMessage","text":"userMessage"}}`)},
		{Method: "item/completed", Params: json.RawMessage(`{ "item": { "type": "userMessage" } }`)},
		{Method: "item/started", Params: json.RawMessage(`{"item":{"type":"userMessage"}}`)},
	}
	count, err := countCompletedUserMessages(notes)
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v, want 1", count, err)
	}
	if _, err := countCompletedUserMessages([]Msg{{Method: "item/completed", Params: json.RawMessage(`{`)}}); err == nil {
		t.Fatal("malformed completed item was accepted")
	}
}

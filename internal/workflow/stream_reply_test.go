package workflow

import (
	"strings"
	"testing"
)

func TestReplyStreamExtractorHandlesChunksEscapesAndFences(t *testing.T) {
	chunks := []string{
		"```json\n{\"rep",
		"ly\": \"已确认 ",
		"JWT。\\n\\u4f8b\\u5982: \\\"Bearer\\\"",
		" 令牌\",\"changes\":[],\"input_assessment\":\"explicit_requirement\"}\n```",
	}
	var ex ReplyStreamExtractor
	var out strings.Builder
	for _, c := range chunks {
		out.WriteString(ex.Feed(c))
	}
	want := "已确认 JWT。\n例如: \"Bearer\" 令牌"
	if out.String() != want {
		t.Fatalf("extracted=%q, want %q", out.String(), want)
	}
}

func TestReplyStreamExtractorHandlesSplitUnicodeEscape(t *testing.T) {
	var ex ReplyStreamExtractor
	var out strings.Builder
	for _, c := range []string{`{"reply":"hi \u4f`, `60!","changes":[]}`} {
		out.WriteString(ex.Feed(c))
	}
	if out.String() != "hi 你!" {
		t.Fatalf("extracted=%q, want %q", out.String(), "hi 你!")
	}
}

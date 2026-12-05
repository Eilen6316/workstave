package workflow

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// ReplyStreamExtractor incrementally extracts the decoded text of the top-level JSON "reply"
// string field from a streaming Main LLM response, so clients can render natural-language
// replies progressively without showing raw JSON syntax or markdown code fences.
type ReplyStreamExtractor struct {
	buf       strings.Builder
	started   bool
	done      bool
	scanIdx   int // byte offset into buf where reply string content scanning continues
	inEscape  bool
	unicodeN  int
	unicodeRx [4]byte
}

// Feed appends one raw model chunk and returns any newly decoded characters of the "reply" field.
func (e *ReplyStreamExtractor) Feed(chunk string) string {
	if e.done || chunk == "" {
		return ""
	}
	e.buf.WriteString(chunk)
	s := e.buf.String()

	if !e.started {
		idx := findReplyValueStart(s)
		if idx < 0 {
			return ""
		}
		e.started = true
		e.scanIdx = idx
	}

	var out strings.Builder
	for e.scanIdx < len(s) && !e.done {
		if e.unicodeN > 0 {
			need := 4 - e.unicodeN
			if len(s)-e.scanIdx < need {
				break
			}
			for e.unicodeN < 4 {
				e.unicodeRx[e.unicodeN] = s[e.scanIdx]
				e.unicodeN++
				e.scanIdx++
			}
			if v, err := strconv.ParseUint(string(e.unicodeRx[:]), 16, 32); err == nil {
				out.WriteRune(rune(v))
			}
			e.unicodeN = 0
			continue
		}
		if e.inEscape {
			b := s[e.scanIdx]
			e.scanIdx++
			e.inEscape = false
			switch b {
			case '"', '\\', '/':
				out.WriteByte(b)
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			case 'b':
				out.WriteByte('\b')
			case 'f':
				out.WriteByte('\f')
			case 'u':
				e.unicodeN = 0
				if len(s)-e.scanIdx >= 4 {
					if v, err := strconv.ParseUint(s[e.scanIdx:e.scanIdx+4], 16, 32); err == nil {
						out.WriteRune(rune(v))
					}
					e.scanIdx += 4
				} else {
					for e.scanIdx < len(s) {
						e.unicodeRx[e.unicodeN] = s[e.scanIdx]
						e.unicodeN++
						e.scanIdx++
					}
				}
			default:
				out.WriteByte(b)
			}
			continue
		}
		b := s[e.scanIdx]
		if b == '\\' {
			e.inEscape = true
			e.scanIdx++
			continue
		}
		if b == '"' {
			e.done = true
			e.scanIdx++
			break
		}
		// Ensure we don't slice a multi-byte UTF-8 rune in half across chunks.
		if b >= 0x80 {
			r, size := utf8.DecodeRuneInString(s[e.scanIdx:])
			if r == utf8.RuneError && size == 1 && len(s)-e.scanIdx < 4 {
				break
			}
			out.WriteRune(r)
			e.scanIdx += size
			continue
		}
		out.WriteByte(b)
		e.scanIdx++
	}
	return out.String()
}

// findReplyValueStart locates `"reply" : "` and returns the byte index immediately after the
// opening quote of the reply string value, or -1 if not yet present.
func findReplyValueStart(s string) int {
	const key = `"reply"`
	offset := 0
	for {
		pos := strings.Index(s[offset:], key)
		if pos < 0 {
			return -1
		}
		i := offset + pos + len(key)
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
		if i >= len(s) {
			return -1
		}
		if s[i] != ':' {
			offset = offset + pos + len(key)
			continue
		}
		i++
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
		if i >= len(s) {
			return -1
		}
		if s[i] == '"' {
			return i + 1
		}
		offset = offset + pos + len(key)
	}
}

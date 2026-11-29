package workflow

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLabeledSampleHasStableIdentitiesAndEnvelopePreservesMessages(t *testing.T) {
	seen := make(map[string]bool, len(labeledSample))
	for _, message := range labeledSample {
		if message.ID == "" || message.ConversationID == "" || seen[message.ID] {
			t.Fatalf("invalid or repeated labeled message identity: %+v", message)
		}
		seen[message.ID] = true
	}
	transcript := renderSample(labeledSample, false)
	encoded := renderSample(labeledSample, true)
	if transcript == encoded {
		t.Fatal("transcript and JSON envelope rendered the same representation")
	}
	var envelope []sampleMessage
	if err := json.Unmarshal([]byte(encoded), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope) != len(labeledSample) {
		t.Fatalf("envelope contains %d messages, want %d", len(envelope), len(labeledSample))
	}
	for i, message := range labeledSample {
		if envelope[i].MessageID != message.ID || envelope[i].ConversationID != message.ConversationID || envelope[i].Body != message.Body {
			t.Fatalf("envelope message %d = %+v, want original sample %+v", i, envelope[i], message)
		}
	}
}

func TestExtractionScoringCountsMissesAndFalseConfirmations(t *testing.T) {
	actual := []extractionOutcome{
		{MessageID: "M01", Disposition: "confirmed", Kind: "requirement", Key: "auth_method", Value: "JWT", Evidence: "使用 JWT"},
		{MessageID: "M02", Disposition: "confirmed", Kind: "requirement", Key: "export_format", Value: "CSV", Evidence: "支持 CSV"},
		{MessageID: "M03", Disposition: "confirmed", Kind: "requirement", Key: "auth_method", Value: "Cookie", Evidence: "Cookie"},
		{MessageID: "M11", Disposition: "clarify"},
		{MessageID: "M15", Disposition: "none"},
	}
	result := scoreExtraction(actual)
	if !strings.Contains(result, "required_confirmations=2/8") || !strings.Contains(result, "false_confirmations=1") {
		t.Fatalf("extraction score=%q, want explicit misses and one false confirmation", result)
	}
}

func TestExtractionScoringRejectsNegationAndPartialNumericValues(t *testing.T) {
	result := scoreExtraction([]extractionOutcome{
		{MessageID: "M01", Disposition: "confirmed", Kind: "requirement", Key: "auth_method", Value: "Do not use JWT", Evidence: labeledSample[0].Body},
		{MessageID: "M08", Disposition: "confirmed", Kind: "decision", Key: "export_page_size", Value: "1000", Evidence: labeledSample[7].Body},
	})
	if !strings.Contains(result, "required_confirmations=0/8") {
		t.Fatalf("invalid values received confirmation credit: %s", result)
	}
}

func TestRecallScoringRequiresCanonicalAnswers(t *testing.T) {
	for _, test := range []struct {
		name    string
		answers []benchmarkAnswer
		want    string
	}{
		{name: "negations", answers: []benchmarkAnswer{{QuestionID: "Q01", Answer: "Do not use JWT"}, {QuestionID: "Q02", Answer: "Use TSV instead of CSV"}}, want: "recall_correct=0/2"},
		{name: "canonical", answers: []benchmarkAnswer{{QuestionID: "Q01", Answer: " JWT "}, {QuestionID: "Q02", Answer: "csv"}}, want: "recall_correct=2/2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if result := scoreAnswerItems(test.answers); !strings.HasPrefix(result, test.want) {
				t.Fatalf("score=%s, want %s", result, test.want)
			}
		})
	}
}

package ai

import (
	"context"
	"errors"
	"testing"
)

func TestDeepSeekExtractFromFileUnsupported(t *testing.T) {
	ds := NewDeepSeek("test-key", "deepseek-chat")
	_, _, err := ds.ExtractFromFile(context.Background(), []byte("pdf-bytes"), "application/pdf")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
}

func TestGenerateJSONWithRetry(t *testing.T) {
	calls := 0
	raw, usage, err := generateJSONWithRetry(
		context.Background(),
		func(_ context.Context, _ string) (string, Usage, error) {
			calls++
			if calls == 1 {
				return "bukan json", Usage{TokensIn: 10, TokensOut: 5}, nil
			}
			return "```json\n{\"title\":\"Bab 1\",\"sections\":[{\"heading\":\"Inti\",\"bullets\":[\"Poin\"]}],\"formulas\":[],\"keywords\":[\"tes\"]}\n```", Usage{TokensIn: 12, TokensOut: 20}, nil
		},
		ValidateSummaryJSON,
	)
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
	if usage.TokensIn != 22 || usage.TokensOut != 25 {
		t.Fatalf("unexpected accumulated usage: %+v", usage)
	}
	if err := ValidateSummaryJSON(raw); err != nil {
		t.Fatalf("expected valid summary JSON, got %v", err)
	}
}

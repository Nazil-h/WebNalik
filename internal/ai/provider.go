package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const DefaultTimeout = 60 * time.Second

var ErrUnsupported = errors.New("tidak didukung")

type Usage struct {
	TokensIn  int `json:"tokens_in"`
	TokensOut int `json:"tokens_out"`
}

// AIProvider defines the backend abstraction for LLM providers.
type AIProvider interface {
	Name() string
	GenerateText(ctx context.Context, system, prompt string) (string, Usage, error)
	GenerateJSON(ctx context.Context, system, prompt string, validate func([]byte) error) (json.RawMessage, Usage, error)
	ExtractFromFile(ctx context.Context, data []byte, mimeType string) (string, Usage, error)
}

// cleanJSONText strips optional markdown code fences around JSON output.
func cleanJSONText(raw string) []byte {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.IndexByte(s, '\n'); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	return []byte(s)
}

// generateJSONWithRetry runs rawGen up to 2 times if JSON parsing or validation fails.
func generateJSONWithRetry(
	ctx context.Context,
	rawGen func(ctx context.Context, promptSuffix string) (string, Usage, error),
	validate func([]byte) error,
) (json.RawMessage, Usage, error) {
	var total Usage
	var lastErr error

	for attempt := 0; attempt < 2; attempt++ {
		suffix := ""
		if attempt == 1 {
			suffix = "\n\nPENTING: Pastikan keluaran hanya berupa JSON valid sesuai skema tanpa teks tambahan."
		}
		text, u, err := rawGen(ctx, suffix)
		total.TokensIn += u.TokensIn
		total.TokensOut += u.TokensOut
		if err != nil {
			return nil, total, err
		}

		cleaned := cleanJSONText(text)
		if !json.Valid(cleaned) {
			lastErr = fmt.Errorf("respons AI bukan JSON valid")
			continue
		}
		if validate != nil {
			if err := validate(cleaned); err != nil {
				lastErr = fmt.Errorf("struktur JSON AI tidak sesuai: %w", err)
				continue
			}
		}

		var compacted bytes.Buffer
		if err := json.Compact(&compacted, cleaned); err != nil {
			return json.RawMessage(cleaned), total, nil
		}
		return json.RawMessage(compacted.Bytes()), total, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("respons AI tidak valid")
	}
	return nil, total, lastErr
}

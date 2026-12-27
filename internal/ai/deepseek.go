package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type DeepSeekProvider struct {
	APIKey  string
	Model   string
	BaseURL string
	Client  *http.Client
}

func NewDeepSeek(apiKey, model string) *DeepSeekProvider {
	if model == "" {
		model = "deepseek-chat"
	}
	return &DeepSeekProvider{
		APIKey:  apiKey,
		Model:   model,
		BaseURL: "https://api.deepseek.com",
		Client:  &http.Client{Timeout: DefaultTimeout},
	}
}

func (d *DeepSeekProvider) Name() string {
	return "deepseek"
}

type deepSeekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type deepSeekThinking struct {
	Type string `json:"type"`
}

type deepSeekRequest struct {
	Model          string            `json:"model"`
	Messages       []deepSeekMessage `json:"messages"`
	ResponseFormat *struct {
		Type string `json:"type"`
	} `json:"response_format,omitempty"`
	Thinking *deepSeekThinking `json:"thinking,omitempty"`
}

type deepSeekResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (d *DeepSeekProvider) GenerateText(ctx context.Context, system, prompt string) (string, Usage, error) {
	msgs := make([]deepSeekMessage, 0, 2)
	if system != "" {
		msgs = append(msgs, deepSeekMessage{Role: "system", Content: system})
	}
	msgs = append(msgs, deepSeekMessage{Role: "user", Content: prompt})

	return d.call(ctx, deepSeekRequest{
		Model:    d.Model,
		Messages: msgs,
	})
}

func (d *DeepSeekProvider) GenerateJSON(ctx context.Context, system, prompt string, validate func([]byte) error) (json.RawMessage, Usage, error) {
	return generateJSONWithRetry(ctx, func(ctx context.Context, suffix string) (string, Usage, error) {
		msgs := make([]deepSeekMessage, 0, 2)
		if system != "" {
			msgs = append(msgs, deepSeekMessage{Role: "system", Content: system})
		}
		msgs = append(msgs, deepSeekMessage{Role: "user", Content: prompt + suffix})

		return d.call(ctx, deepSeekRequest{
			Model:    d.Model,
			Messages: msgs,
			ResponseFormat: &struct {
				Type string `json:"type"`
			}{Type: "json_object"},
		})
	}, validate)
}

func (d *DeepSeekProvider) ExtractFromFile(_ context.Context, _ []byte, _ string) (string, Usage, error) {
	return "", Usage{}, fmt.Errorf("%w: DeepSeek hanya mendukung teks dan tidak dapat mengekstrak PDF atau gambar", ErrUnsupported)
}

func (d *DeepSeekProvider) call(ctx context.Context, payload deepSeekRequest) (string, Usage, error) {
	if d.APIKey == "" {
		return "", Usage{}, fmt.Errorf("DEEPSEEK_API_KEY belum diatur di .env")
	}
	if d.Model == "" {
		return "", Usage{}, fmt.Errorf("DEEPSEEK_MODEL belum diatur di .env")
	}

	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()

	// Nalik hanya membutuhkan jawaban akhir, jadi mode thinking selalu dimatikan.
	payload.Thinking = &deepSeekThinking{Type: "disabled"}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal menyiapkan permintaan DeepSeek: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal membuat permintaan HTTP DeepSeek: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+d.APIKey)

	client := d.Client
	if client == nil {
		client = &http.Client{Timeout: DefaultTimeout}
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal menghubungi DeepSeek: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal membaca respons DeepSeek: %w", err)
	}

	var parsed deepSeekResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", Usage{}, fmt.Errorf("respons DeepSeek tidak dapat dibaca (status %d)", resp.StatusCode)
	}

	usage := Usage{
		TokensIn:  parsed.Usage.PromptTokens,
		TokensOut: parsed.Usage.CompletionTokens,
	}

	if parsed.Error != nil {
		return "", usage, fmt.Errorf("DeepSeek error: %s", parsed.Error.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", usage, fmt.Errorf("DeepSeek mengembalikan status %d", resp.StatusCode)
	}
	if len(parsed.Choices) == 0 {
		return "", usage, fmt.Errorf("DeepSeek tidak mengembalikan keluaran")
	}

	return parsed.Choices[0].Message.Content, usage, nil
}

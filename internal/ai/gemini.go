package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type GeminiProvider struct {
	APIKey  string
	Model   string
	BaseURL string
	Client  *http.Client
}

func NewGemini(apiKey, model string) *GeminiProvider {
	if model == "" {
		model = "gemini-2.5-flash"
	}
	return &GeminiProvider{
		APIKey:  apiKey,
		Model:   model,
		BaseURL: "https://generativelanguage.googleapis.com/v1beta",
		Client:  &http.Client{Timeout: DefaultTimeout},
	}
}

func (g *GeminiProvider) Name() string {
	return "gemini"
}

type geminiRequest struct {
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  *geminiGenCfg   `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *geminiInlineData `json:"inlineData,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiGenCfg struct {
	ResponseMimeType string `json:"responseMimeType,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (g *GeminiProvider) GenerateText(ctx context.Context, system, prompt string) (string, Usage, error) {
	req := geminiRequest{
		Contents: []geminiContent{
			{Role: "user", Parts: []geminiPart{{Text: prompt}}},
		},
	}
	if system != "" {
		req.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: system}}}
	}
	return g.call(ctx, req)
}

func (g *GeminiProvider) GenerateJSON(ctx context.Context, system, prompt string, validate func([]byte) error) (json.RawMessage, Usage, error) {
	return generateJSONWithRetry(ctx, func(ctx context.Context, suffix string) (string, Usage, error) {
		req := geminiRequest{
			Contents: []geminiContent{
				{Role: "user", Parts: []geminiPart{{Text: prompt + suffix}}},
			},
			GenerationConfig: &geminiGenCfg{ResponseMimeType: "application/json"},
		}
		if system != "" {
			req.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: system}}}
		}
		return g.call(ctx, req)
	}, validate)
}

func (g *GeminiProvider) ExtractFromFile(ctx context.Context, data []byte, mimeType string) (string, Usage, error) {
	system, prompt := BuildExtractionPrompts(mimeType)
	encoded := base64.StdEncoding.EncodeToString(data)

	req := geminiRequest{
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: system}}},
		Contents: []geminiContent{
			{
				Role: "user",
				Parts: []geminiPart{
					{Text: prompt},
					{InlineData: &geminiInlineData{MimeType: mimeType, Data: encoded}},
				},
			},
		},
	}
	return g.call(ctx, req)
}

func (g *GeminiProvider) call(ctx context.Context, payload geminiRequest) (string, Usage, error) {
	if g.APIKey == "" {
		return "", Usage{}, fmt.Errorf("GEMINI_API_KEY belum diatur di .env")
	}
	if g.Model == "" {
		return "", Usage{}, fmt.Errorf("GEMINI_MODEL belum diatur di .env")
	}

	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()

	body, err := json.Marshal(payload)
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal menyiapkan permintaan Gemini: %w", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", g.BaseURL, url.PathEscape(g.Model), url.QueryEscape(g.APIKey))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal membuat permintaan HTTP Gemini: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: DefaultTimeout}
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal menghubungi Gemini: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", Usage{}, fmt.Errorf("gagal membaca respons Gemini: %w", err)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", Usage{}, fmt.Errorf("respons Gemini tidak dapat dibaca (status %d)", resp.StatusCode)
	}

	usage := Usage{
		TokensIn:  parsed.UsageMetadata.PromptTokenCount,
		TokensOut: parsed.UsageMetadata.CandidatesTokenCount,
	}

	if parsed.Error != nil {
		return "", usage, fmt.Errorf("Gemini error (%d): %s", parsed.Error.Code, parsed.Error.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", usage, fmt.Errorf("Gemini mengembalikan status %d", resp.StatusCode)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", usage, fmt.Errorf("Gemini tidak mengembalikan teks keluaran")
	}

	var out string
	for _, p := range parsed.Candidates[0].Content.Parts {
		out += p.Text
	}
	return out, usage, nil
}

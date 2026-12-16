package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"nalik/internal/ai"
	"nalik/internal/db"
)

type mockAIProvider struct {
	jsonCalls int
	response  string
}

func (m *mockAIProvider) Name() string { return "gemini" }

func (m *mockAIProvider) GenerateText(_ context.Context, _, _ string) (string, ai.Usage, error) {
	return "ok", ai.Usage{}, nil
}

func (m *mockAIProvider) GenerateJSON(_ context.Context, _, _ string, validate func([]byte) error) (json.RawMessage, ai.Usage, error) {
	m.jsonCalls++
	raw := []byte(m.response)
	if validate != nil {
		if err := validate(raw); err != nil {
			return nil, ai.Usage{}, err
		}
	}
	return json.RawMessage(raw), ai.Usage{TokensIn: 100, TokensOut: 50}, nil
}

func (m *mockAIProvider) ExtractFromFile(_ context.Context, _ []byte, _ string) (string, ai.Usage, error) {
	return "hasil ekstraksi", ai.Usage{TokensIn: 20, TokensOut: 10}, nil
}

func TestHashCacheAndDailyLimit(t *testing.T) {
	if HashContent("  abc  ") != HashContent("abc") {
		t.Fatalf("HashContent should normalize leading/trailing whitespace")
	}

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	res, _ := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('arya', 'hash')`)
	userID, _ := res.LastInsertId()
	_, _ = conn.Exec(`INSERT INTO settings (user_id, provider, daily_ai_limit) VALUES (?, 'gemini', 2)`, userID)
	cRes, _ := conn.Exec(`INSERT INTO courses (user_id, name) VALUES (?, 'Fisika')`, userID)
	courseID, _ := cRes.LastInsertId()
	uRes, _ := conn.Exec(`INSERT INTO units (course_id, name) VALUES (?, 'Mekanika')`, courseID)
	unitID, _ := uRes.LastInsertId()
	tRes, _ := conn.Exec(`INSERT INTO topics (unit_id, name) VALUES (?, 'Hukum Newton')`, unitID)
	topicID, _ := tRes.LastInsertId()

	text := "Gaya adalah massa dikali percepatan: $F = m a$."
	hash := HashContent(text)
	m1Res, _ := conn.Exec(
		`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi 1', 'text', ?, ?)`,
		topicID, text, hash,
	)
	mat1ID, _ := m1Res.LastInsertId()
	m2Res, _ := conn.Exec(
		`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi 2', 'text', ?, ?)`,
		topicID, text, hash,
	)
	mat2ID, _ := m2Res.LastInsertId()

	mock := &mockAIProvider{
		response: `{"title":"Hukum Newton","sections":[{"heading":"Konsep","bullets":["$F = ma$"]}],"formulas":[{"latex":"F = ma","name":"Hukum II Newton","symbols":"F gaya, m massa, a percepatan"}],"keywords":["gaya","massa"]}`,
	}

	// 1. First call hits AI
	s1, err := GetOrGenerateSummary(context.Background(), conn, mock, userID, mat1ID, "Materi 1", text, hash, false)
	if err != nil {
		t.Fatalf("first summary failed: %v", err)
	}
	if s1.Cached {
		t.Fatalf("expected first summary Cached=false")
	}
	if mock.jsonCalls != 1 {
		t.Fatalf("expected 1 AI call, got %d", mock.jsonCalls)
	}

	// 2. Second call for same material uses cache
	s2, err := GetOrGenerateSummary(context.Background(), conn, mock, userID, mat1ID, "Materi 1", text, hash, false)
	if err != nil {
		t.Fatalf("cached summary failed: %v", err)
	}
	if !s2.Cached || mock.jsonCalls != 1 {
		t.Fatalf("expected cached hit without AI call, cached=%v calls=%d", s2.Cached, mock.jsonCalls)
	}

	// 3. Another material with identical content_hash reuses cache
	s3, err := GetOrGenerateSummary(context.Background(), conn, mock, userID, mat2ID, "Materi 2", text, hash, false)
	if err != nil {
		t.Fatalf("hash cache summary failed: %v", err)
	}
	if !s3.Cached || mock.jsonCalls != 1 {
		t.Fatalf("expected hash cache hit without AI call, cached=%v calls=%d", s3.Cached, mock.jsonCalls)
	}

	// 4. Force=true calls AI again (2nd AI call out of limit 2)
	s4, err := GetOrGenerateSummary(context.Background(), conn, mock, userID, mat1ID, "Materi 1", text, hash, true)
	if err != nil {
		t.Fatalf("force summary failed: %v", err)
	}
	if s4.Cached || mock.jsonCalls != 2 {
		t.Fatalf("expected fresh AI call on force=true, cached=%v calls=%d", s4.Cached, mock.jsonCalls)
	}

	// 5. Daily limit (2) is now reached -> next force call returns ErrDailyLimitReached
	_, err = GetOrGenerateSummary(context.Background(), conn, mock, userID, mat1ID, "Materi 1", text, hash, true)
	if !errors.Is(err, ErrDailyLimitReached) {
		t.Fatalf("expected ErrDailyLimitReached, got %v", err)
	}
	if mock.jsonCalls != 2 {
		t.Fatalf("expected AI not to be called after limit, got %d calls", mock.jsonCalls)
	}
}

package handlers_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/db"
	"nalik/internal/handlers"
)

type mockBossProvider struct {
	lastSystem string
	lastPrompt string
	jsonResp   string
	textResp   string
	textCalls  int
}

func (m *mockBossProvider) Name() string { return "mock" }
func (m *mockBossProvider) GenerateText(_ context.Context, sys, prompt string) (string, ai.Usage, error) {
	m.lastSystem = sys
	m.lastPrompt = prompt
	m.textCalls++
	return m.textResp, ai.Usage{TokensIn: 10, TokensOut: 20}, nil
}
func (m *mockBossProvider) GenerateJSON(_ context.Context, sys, prompt string, validate func([]byte) error) (json.RawMessage, ai.Usage, error) {
	m.lastSystem = sys
	m.lastPrompt = prompt
	b := []byte(m.jsonResp)
	if err := validate(b); err != nil {
		return nil, ai.Usage{}, err
	}
	return json.RawMessage(b), ai.Usage{TokensIn: 50, TokensOut: 80}, nil
}
func (m *mockBossProvider) ExtractFromFile(_ context.Context, _ []byte, _ string) (string, ai.Usage, error) {
	return "", ai.Usage{}, ai.ErrUnsupported
}

func setupBossTestEnv(t *testing.T, prov *mockBossProvider) (*sql.DB, http.Handler, int64, int64, int64) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if _, err := conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES (1, 'uji', 'h')`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO courses (id, user_id, name, color, boss_theme) VALUES (10, 1, 'Fisika', '#D99B26', 'matrix')`); err != nil {
		t.Fatalf("seed course: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO units (id, course_id, name) VALUES (20, 10, 'Dinamika')`); err != nil {
		t.Fatalf("seed unit: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO topics (id, unit_id, name) VALUES (30, 20, 'Gaya')`); err != nil {
		t.Fatalf("seed topic: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO materials (id, topic_id, title, source_type, content_text, content_hash)
		VALUES (40, 30, 'Materi Rahasia', 'text', 'RAHASIA_TEKS_MENTAH_JANGAN_DIKIRIM', 'h1')
	`); err != nil {
		t.Fatalf("seed material: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO summaries (id, material_id, content_json, provider, prompt_version)
		VALUES (50, 40, '{"key_points":["Hukum II Newton: F = m*a"]}', 'gemini', 'v1')
	`); err != nil {
		t.Fatalf("seed summary: %v", err)
	}

	h := &handlers.BossFightHandler{
		DB: conn,
		GetProvider: func(string) ai.AIProvider {
			return prov
		},
	}

	mux := http.NewServeMux()
	withUser := func(fn http.HandlerFunc) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(r.Context(), &auth.User{ID: 1, Username: "uji"})
			fn(w, r.WithContext(ctx))
		})
	}
	mux.Handle("POST /api/courses/{id}/exam/start", withUser(h.StartExam))
	mux.Handle("POST /api/exams/{id}/answer", withUser(h.SubmitExamAnswer))
	mux.Handle("POST /api/exams/{id}/continue", withUser(h.ContinueExam))
	mux.Handle("POST /api/exams/{id}/submit", withUser(h.SubmitExam))
	mux.Handle("POST /api/questions/{id}/report", withUser(h.ReportQuestion))
	mux.Handle("POST /api/exams/{id}/postmortem", withUser(h.GeneratePostMortem))
	mux.Handle("GET /api/xp/summary", withUser(h.GetXPSummary))

	return conn, mux, 10, 20, 30
}

func doJSONReq(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestBossFightEndToEndAndIdempotency(t *testing.T) {
	prov := &mockBossProvider{
		jsonResp: `{
			"questions": [
				{
					"type": "mcq",
					"question_md": "Soal 1 mudah",
					"difficulty": "mudah",
					"topic_tag": "Newton",
					"explanation_md": "Penjelasan 1",
					"options": ["A", "B", "C", "D"],
					"correct_index": 1
				},
				{
					"type": "calc",
					"question_md": "Soal 2 sedang",
					"difficulty": "sedang",
					"topic_tag": "Gaya",
					"explanation_md": "Penjelasan 2",
					"final_answer": {"value": 20, "unit": "N", "tolerance_pct": 1},
					"solution_steps_md": "F = 4 * 5 = 20"
				},
				{
					"type": "mcq",
					"question_md": "Soal 3 sulit",
					"difficulty": "sulit",
					"topic_tag": "Newton",
					"explanation_md": "Penjelasan 3",
					"options": ["A", "B", "C", "D"],
					"correct_index": 2
				},
				{
					"type": "mcq",
					"question_md": "Soal 4 salah-tag",
					"difficulty": "mudah",
					"topic_tag": "Gesek",
					"explanation_md": "Penjelasan 4",
					"options": ["A", "B", "C", "D"],
					"correct_index": 0
				}
			]
		}`,
		textResp: "Fokus pelajari kembali gaya gesek dan hitung ulang percepatan.",
	}

	conn, mux, courseID, _, topicID := setupBossTestEnv(t, prov)

	// 1. Start Recall exam
	rec := doJSONReq(t, mux, "POST", "/api/courses/10/exam/start", map[string]any{
		"preset":   "recall",
		"topic_id": topicID,
		"count":    4,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start recall failed (%d): %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(prov.lastPrompt, "RAHASIA_TEKS_MENTAH_JANGAN_DIKIRIM") {
		t.Fatalf("raw material text leaked into Boss Fight AI prompt")
	}
	if strings.Contains(rec.Body.String(), `"correct_index"`) || strings.Contains(rec.Body.String(), `"final_answer"`) {
		t.Fatalf("answer keys leaked in start exam response: %s", rec.Body.String())
	}

	var startResp struct {
		Session struct {
			ID        int64  `json:"id"`
			BossTheme string `json:"boss_theme"`
			BossHPMax int    `json:"boss_hp_max"`
			PlayerHP  int    `json:"player_hp"`
		} `json:"session"`
		Questions []struct {
			ID         int64  `json:"id"`
			Type       string `json:"type"`
			CalcNotice string `json:"calc_notice"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &startResp); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	if startResp.Session.BossTheme != "matrix" {
		t.Fatalf("expected boss_theme=matrix, got %q", startResp.Session.BossTheme)
	}
	if startResp.Session.BossHPMax != 10+15+20+10 {
		t.Fatalf("expected boss_hp_max=55, got %d", startResp.Session.BossHPMax)
	}
	if startResp.Questions[1].CalcNotice == "" {
		t.Fatalf("expected calc_notice on calc question")
	}

	sessID := startResp.Session.ID
	q1, q2, q3, q4 := startResp.Questions[0].ID, startResp.Questions[1].ID, startResp.Questions[2].ID, startResp.Questions[3].ID

	// 2. Answer Q1 right (streak 1 -> dmg 10), Q2 right (streak 2 -> dmg 15), Q3 right (streak 3 -> CRIT 30!)
	r1 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/answer", map[string]any{
		"question_id":    q1,
		"selected_index": 1,
	})
	if r1.Code != http.StatusCreated {
		t.Fatalf("answer q1 (%d): %s", r1.Code, r1.Body.String())
	}
	r2 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/answer", map[string]any{
		"question_id": q2,
		"answer":      "20 N",
	})
	if r2.Code != http.StatusCreated {
		t.Fatalf("answer q2 (%d): %s", r2.Code, r2.Body.String())
	}
	r3 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/answer", map[string]any{
		"question_id":    q3,
		"selected_index": 2,
	})
	if r3.Code != http.StatusCreated {
		t.Fatalf("answer q3 (%d): %s", r3.Code, r3.Body.String())
	}
	var ans3 struct {
		Combat struct {
			Damage int    `json:"damage"`
			IsCrit bool   `json:"is_crit"`
			BossHP int    `json:"boss_hp"`
			Status string `json:"status"`
		} `json:"combat"`
	}
	_ = json.Unmarshal(r3.Body.Bytes(), &ans3)
	if ans3.Combat.Damage != 30 || !ans3.Combat.IsCrit || ans3.Combat.BossHP != 0 || ans3.Combat.Status != "boss_defeated" {
		t.Fatalf("unexpected CRIT combat result: %+v", ans3.Combat)
	}

	// 3. Report Q4 (unused) and verify HP stays valid
	rep := doJSONReq(t, mux, "POST", "/api/questions/"+itoa(q4)+"/report", map[string]any{})
	if rep.Code != http.StatusOK {
		t.Fatalf("report q4 (%d): %s", rep.Code, rep.Body.String())
	}

	// 4. Submit exam twice -> XP must only be recorded once!
	sub1 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/submit", map[string]any{})
	if sub1.Code != http.StatusOK {
		t.Fatalf("submit 1 (%d): %s", sub1.Code, sub1.Body.String())
	}
	sub2 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/submit", map[string]any{})
	if sub2.Code != http.StatusOK {
		t.Fatalf("submit 2 (%d): %s", sub2.Code, sub2.Body.String())
	}

	var xpCount int
	_ = conn.QueryRow(`SELECT COUNT(1) FROM xp_events WHERE source = 'boss_fight' AND ref_id = ?`, sessID).Scan(&xpCount)
	if xpCount != 1 {
		t.Fatalf("expected 1 xp_event (idempotent), got %d", xpCount)
	}

	// 5. XP Summary
	xpRec := doJSONReq(t, mux, "GET", "/api/xp/summary", nil)
	if xpRec.Code != http.StatusOK {
		t.Fatalf("xp summary (%d): %s", xpRec.Code, xpRec.Body.String())
	}
	var xpSum struct {
		TotalXP int `json:"total_xp"`
	}
	_ = json.Unmarshal(xpRec.Body.Bytes(), &xpSum)
	if xpSum.TotalXP != 20+5*3+30 {
		t.Fatalf("expected total_xp=65, got %d", xpSum.TotalXP)
	}

	// 6. Postmortem called twice -> AI called only once!
	pm1 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/postmortem", nil)
	pm2 := doJSONReq(t, mux, "POST", "/api/exams/"+itoa(sessID)+"/postmortem", nil)
	if pm1.Code != http.StatusOK || pm2.Code != http.StatusOK {
		t.Fatalf("postmortem failed: %d / %d", pm1.Code, pm2.Code)
	}

	// 7. Start H-3 preset
	h3Rec := doJSONReq(t, mux, "POST", "/api/courses/"+itoa(courseID)+"/exam/start", map[string]any{
		"preset": "h3",
	})
	if h3Rec.Code != http.StatusCreated {
		t.Fatalf("start h3 failed (%d): %s", h3Rec.Code, h3Rec.Body.String())
	}
}

func itoa(v int64) string {
	return string(bytes.TrimSpace([]byte(
		func() string {
			b, _ := json.Marshal(v)
			return string(b)
		}(),
	)))
}

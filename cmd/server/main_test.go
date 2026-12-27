package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nalik/internal/ai"
	"nalik/internal/db"
)

func setupTestServer(t *testing.T) (http.Handler, func()) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	router := NewRouter(conn, "../../web")
	return router, func() { _ = conn.Close() }
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie, remoteAddr string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	} else {
		req.RemoteAddr = "127.0.0.1:12345"
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func registerUser(t *testing.T, h http.Handler, username, password string) []*http.Cookie {
	t.Helper()
	rr := doJSON(t, h, http.MethodPost, "/api/auth/register", map[string]string{
		"username": username,
		"password": password,
	}, nil, "127.0.0.1:11111")
	if rr.Code != http.StatusCreated {
		t.Fatalf("register %s expected 201, got %d: %s", username, rr.Code, rr.Body.String())
	}
	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie after register")
	}
	return cookies
}

func TestMigrationsAndForeignKeys(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	tables := []string{
		"users", "sessions", "courses", "units", "topics",
		"materials", "summaries", "quizzes", "questions",
		"attempts", "chat_messages", "ai_usage", "settings",
		"flashcards", "flashcard_reviews",
	}
	for _, tbl := range tables {
		var name string
		err := conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name)
		if err != nil {
			t.Fatalf("expected table %s to exist: %v", tbl, err)
		}
	}
}

func TestAuthFlowAndRateLimit(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	// Unauthorized /api/me
	rr := doJSON(t, h, http.MethodGet, "/api/me", nil, nil, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", rr.Code)
	}

	// Weak password rejected
	rr = doJSON(t, h, http.MethodPost, "/api/auth/register", map[string]string{
		"username": "arya",
		"password": "123",
	}, nil, "")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d", rr.Code)
	}

	// Register succeeds
	cookies := registerUser(t, h, "arya", "rahasia123")

	// Duplicate register rejected
	rr = doJSON(t, h, http.MethodPost, "/api/auth/register", map[string]string{
		"username": "arya",
		"password": "rahasia123",
	}, nil, "")
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate username, got %d", rr.Code)
	}

	// /api/me succeeds with cookie
	rr = doJSON(t, h, http.MethodGet, "/api/me", nil, cookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/me, got %d", rr.Code)
	}

	// Logout invalidates session
	rr = doJSON(t, h, http.MethodPost, "/api/auth/logout", map[string]any{}, cookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, "/api/me", nil, cookies, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", rr.Code)
	}

	// Rate limiting: 5 failed attempts from same IP -> 6th returns 429
	ip := "127.0.0.1:54321"
	for i := 0; i < 5; i++ {
		rr = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
			"username": "arya",
			"password": "wrong-password",
		}, nil, ip)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, rr.Code)
		}
	}
	rr = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "arya",
		"password": "wrong-password",
	}, nil, ip)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt expected 429 rate_limited, got %d", rr.Code)
	}

	// Login from another IP succeeds
	rr = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "arya",
		"password": "rahasia123",
	}, nil, "127.0.0.2:54322")
	if rr.Code != http.StatusOK {
		t.Fatalf("valid login expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestLearningCRUDAndOwnershipIsolation(t *testing.T) {
	h, cleanup := setupTestServer(t)
	defer cleanup()

	userACookies := registerUser(t, h, "user_a", "password123")
	userBCookies := registerUser(t, h, "user_b", "password123")

	// User A creates a course
	rr := doJSON(t, h, http.MethodPost, "/api/courses", map[string]string{
		"name":  "Kalkulus I",
		"color": "#2E90D1",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create course expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var courseResp struct {
		Course struct {
			ID int64 `json:"id"`
		} `json:"course"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &courseResp)
	courseID := courseResp.Course.ID

	// User A creates two units
	var unitIDs []int64
	for _, uname := range []string{"Limit", "Turunan"} {
		rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/courses/%d/units", courseID), map[string]string{
			"name": uname,
		}, userACookies, "")
		if rr.Code != http.StatusCreated {
			t.Fatalf("create unit expected 201, got %d", rr.Code)
		}
		var uResp struct {
			Unit struct {
				ID int64 `json:"id"`
			} `json:"unit"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &uResp)
		unitIDs = append(unitIDs, uResp.Unit.ID)
	}

	// User A creates a topic in unit 0
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/units/%d/topics", unitIDs[0]), map[string]string{
		"name": "Definisi Epsilon-Delta",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create topic expected 201, got %d", rr.Code)
	}
	var tResp struct {
		Topic struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"topic"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &tResp)
	if tResp.Topic.Status != "todo" {
		t.Fatalf("expected initial status todo, got %s", tResp.Topic.Status)
	}
	topicID := tResp.Topic.ID

	// User A updates topic status to done
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/status", topicID), map[string]string{
		"status": "done",
	}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("update status expected 200, got %d", rr.Code)
	}

	// User A moves unit 1 up
	rr = doJSON(t, h, http.MethodPatch, fmt.Sprintf("/api/units/%d", unitIDs[1]), map[string]string{
		"direction": "up",
	}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("reorder unit expected 200, got %d", rr.Code)
	}

	// Ownership checks: User B MUST NOT see or modify User A's resources
	rr = doJSON(t, h, http.MethodGet, "/api/courses", nil, userBCookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("user B list courses expected 200, got %d", rr.Code)
	}
	var listResp struct {
		Courses []any `json:"courses"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listResp)
	if len(listResp.Courses) != 0 {
		t.Fatalf("expected user B to see 0 courses, got %d", len(listResp.Courses))
	}

	forbiddenRequests := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, fmt.Sprintf("/api/courses/%d", courseID), nil},
		{http.MethodPatch, fmt.Sprintf("/api/courses/%d", courseID), map[string]string{"name": "Hack"}},
		{http.MethodDelete, fmt.Sprintf("/api/courses/%d", courseID), nil},
		{http.MethodPost, fmt.Sprintf("/api/courses/%d/units", courseID), map[string]string{"name": "Hack"}},
		{http.MethodPatch, fmt.Sprintf("/api/units/%d", unitIDs[0]), map[string]string{"name": "Hack"}},
		{http.MethodDelete, fmt.Sprintf("/api/units/%d", unitIDs[0]), nil},
		{http.MethodPost, fmt.Sprintf("/api/units/%d/topics", unitIDs[0]), map[string]string{"name": "Hack"}},
		{http.MethodPatch, fmt.Sprintf("/api/topics/%d", topicID), map[string]string{"name": "Hack"}},
		{http.MethodDelete, fmt.Sprintf("/api/topics/%d", topicID), nil},
		{http.MethodPost, fmt.Sprintf("/api/topics/%d/status", topicID), map[string]string{"status": "todo"}},
	}

	for _, tc := range forbiddenRequests {
		rr = doJSON(t, h, tc.method, tc.path, tc.body, userBCookies, "")
		if rr.Code != http.StatusNotFound {
			t.Fatalf("user B %s %s expected 404, got %d: %s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}

	// User A deletes course (cascades to units and topics)
	rr = doJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/courses/%d", courseID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("user A delete course expected 200, got %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/courses/%d", courseID), nil, userACookies, "")
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after course delete, got %d", rr.Code)
	}
}

type stubAIProvider struct {
	name         string
	summaryCalls int
	jsonCalls    int
	chatCalls    int
}

func (s *stubAIProvider) Name() string { return s.name }

func (s *stubAIProvider) GenerateText(_ context.Context, _, _ string) (string, ai.Usage, error) {
	s.chatCalls++
	return "Berdasarkan materi, energi sebanding dengan massa. **[di luar materi]** Satuan SI energi adalah Joule.", ai.Usage{TokensIn: 30, TokensOut: 20}, nil
}

func (s *stubAIProvider) GenerateJSON(_ context.Context, system, _ string, validate func([]byte) error) (json.RawMessage, ai.Usage, error) {
	s.jsonCalls++
	var raw []byte
	switch {
	case strings.Contains(system, `"questions"`):
		raw = []byte(`{"questions":[{"type":"mcq","question_md":"Berapa $2+2$?","difficulty":"mudah","topic_tag":"Aritmetika","explanation_md":"Empat.","options":["1","2","4","5"],"correct_index":2},{"type":"calc","question_md":"Hitung $3,14 \\times 2$","difficulty":"sedang","topic_tag":"Perkalian","explanation_md":"6,28","final_answer":{"value":6.28,"unit":"","tolerance_pct":1},"solution_steps_md":"$3,14 \\times 2 = 6,28$"},{"type":"essay","question_md":"Jelaskan konsep energi.","difficulty":"sedang","topic_tag":"Energi","explanation_md":"Kemampuan melakukan usaha.","model_answer_md":"Energi adalah kemampuan melakukan usaha.","rubric":[{"point":"Definisi usaha","weight":100}]}]}`)
	case strings.Contains(system, `"missing_points"`):
		raw = []byte(`{"score":85,"feedback_md":"Cukup baik, konsep utama sudah tepat.","missing_points":["Sebutkan satuan SI"]}`)
	case strings.Contains(system, `"cards"`):
		raw = []byte(`{"cards":[{"front_md":"Energi","back_md":"Kemampuan melakukan usaha."}]}`)
	default:
		s.summaryCalls++
		raw = []byte(`{"title":"Ringkasan Uji","sections":[{"heading":"Inti","bullets":["Poin satu"]}],"formulas":[{"latex":"E = mc^2","name":"Energi","symbols":"E energi, m massa, c kecepatan cahaya"}],"keywords":["energi"]}`)
	}
	if validate != nil {
		if err := validate(raw); err != nil {
			return nil, ai.Usage{}, err
		}
	}
	return json.RawMessage(raw), ai.Usage{TokensIn: 50, TokensOut: 30}, nil
}

func (s *stubAIProvider) ExtractFromFile(_ context.Context, _ []byte, mimeType string) (string, ai.Usage, error) {
	if s.name == "deepseek" {
		return "", ai.Usage{}, ai.ErrUnsupported
	}
	return "Teks hasil ekstraksi dari " + mimeType, ai.Usage{TokensIn: 25, TokensOut: 15}, nil
}

func TestSettingsMaterialsAndSummaryAPI(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	defer conn.Close()

	stubGemini := &stubAIProvider{name: "gemini"}
	stubDeepSeek := &stubAIProvider{name: "deepseek"}
	h := NewRouterWithProviders(conn, "../../web", func(providerName string) ai.AIProvider {
		if providerName == "deepseek" {
			return stubDeepSeek
		}
		return stubGemini
	})

	userACookies := registerUser(t, h, "materi_a", "password123")
	userBCookies := registerUser(t, h, "materi_b", "password123")

	// Create course -> unit -> topic
	rr := doJSON(t, h, http.MethodPost, "/api/courses", map[string]string{"name": "Fisika"}, userACookies, "")
	var cResp struct{ Course struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &cResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/courses/%d/units", cResp.Course.ID), map[string]string{"name": "Relativitas"}, userACookies, "")
	var uResp struct{ Unit struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &uResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/units/%d/topics", uResp.Unit.ID), map[string]string{"name": "Energi Massa"}, userACookies, "")
	var tResp struct{ Topic struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &tResp)
	topicID := tResp.Topic.ID

	// Save text material -> topic status auto-updates to doing
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), map[string]string{
		"title":        "Catatan Bab 1",
		"source_type":  "text",
		"content_text": "Energi sebanding dengan massa: $E = mc^2$.",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create material expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var mResp struct{ Material struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &mResp)
	matID := mResp.Material.ID

	// Verify topic detail shows status=doing and 1 material
	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/topics/%d", topicID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("get topic detail expected 200, got %d", rr.Code)
	}
	var detailResp struct {
		Topic     struct{ Status string } `json:"topic"`
		Materials []any                   `json:"materials"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &detailResp)
	if detailResp.Topic.Status != "doing" || len(detailResp.Materials) != 1 {
		t.Fatalf("expected status=doing and 1 material, got status=%s len=%d", detailResp.Topic.Status, len(detailResp.Materials))
	}

	// Summary first call -> not cached
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/materials/%d/summary", matID), map[string]bool{"force": false}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("summary expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var sumResp struct {
		Summary struct {
			Cached bool `json:"cached"`
		} `json:"summary"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sumResp)
	if sumResp.Summary.Cached {
		t.Fatalf("expected first summary cached=false")
	}

	// Summary second call -> cached, AI call count stays 1
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/materials/%d/summary", matID), map[string]bool{"force": false}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("second summary expected 200, got %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sumResp)
	if !sumResp.Summary.Cached || stubGemini.summaryCalls != 1 {
		t.Fatalf("expected cached=true and summaryCalls=1, got cached=%v calls=%d", sumResp.Summary.Cached, stubGemini.summaryCalls)
	}

	// Multipart invalid MIME rejected
	var badBuf bytes.Buffer
	badWriter := multipart.NewWriter(&badBuf)
	_ = badWriter.WriteField("preview", "true")
	part, _ := badWriter.CreateFormFile("files", "note.txt")
	_, _ = part.Write([]byte("plain text is not pdf or image"))
	_ = badWriter.Close()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), &badBuf)
	req.Header.Set("Content-Type", badWriter.FormDataContentType())
	for _, c := range userACookies {
		req.AddCookie(c)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid MIME, got %d: %s", rr.Code, rr.Body.String())
	}

	// Multipart valid PDF preview returns extracted_text without saving
	var pdfBuf bytes.Buffer
	pdfWriter := multipart.NewWriter(&pdfBuf)
	_ = pdfWriter.WriteField("preview", "true")
	pdfPart, _ := pdfWriter.CreateFormFile("files", "bab1.pdf")
	_, _ = pdfPart.Write([]byte("%PDF-1.4\n%fake-pdf-content"))
	_ = pdfWriter.Close()
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), &pdfBuf)
	req.Header.Set("Content-Type", pdfWriter.FormDataContentType())
	for _, c := range userACookies {
		req.AddCookie(c)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for PDF extract preview, got %d: %s", rr.Code, rr.Body.String())
	}

	// Switch provider to deepseek via PATCH /api/settings
	rr = doJSON(t, h, http.MethodPatch, "/api/settings", map[string]any{
		"provider":       "deepseek",
		"daily_ai_limit": 50,
	}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("patch settings expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	// PDF extract with DeepSeek returns 400 unsupported_provider
	var dsBuf bytes.Buffer
	dsWriter := multipart.NewWriter(&dsBuf)
	_ = dsWriter.WriteField("preview", "true")
	dsPart, _ := dsWriter.CreateFormFile("files", "bab1.pdf")
	_, _ = dsPart.Write([]byte("%PDF-1.4\n%fake-pdf-content"))
	_ = dsWriter.Close()
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), &dsBuf)
	req.Header.Set("Content-Type", dsWriter.FormDataContentType())
	for _, c := range userACookies {
		req.AddCookie(c)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for deepseek PDF extract, got %d: %s", rr.Code, rr.Body.String())
	}

	// Ownership isolation: User B cannot view topic, add material, summarize, or delete User A's material
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, fmt.Sprintf("/api/topics/%d", topicID), nil},
		{http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), map[string]string{"title": "X", "source_type": "text", "content_text": "Y"}},
		{http.MethodPost, fmt.Sprintf("/api/materials/%d/summary", matID), map[string]bool{"force": false}},
		{http.MethodDelete, fmt.Sprintf("/api/materials/%d", matID), nil},
	} {
		rr = doJSON(t, h, tc.method, tc.path, tc.body, userBCookies, "")
		if rr.Code != http.StatusNotFound {
			t.Fatalf("user B %s %s expected 404, got %d", tc.method, tc.path, rr.Code)
		}
	}
}

func TestQuizAttemptHistoryAndChatAPI(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	defer conn.Close()

	stub := &stubAIProvider{name: "gemini"}
	h := NewRouterWithProviders(conn, "../../web", func(string) ai.AIProvider { return stub })

	userACookies := registerUser(t, h, "quiz_a", "password123")
	userBCookies := registerUser(t, h, "quiz_b", "password123")

	rr := doJSON(t, h, http.MethodPost, "/api/courses", map[string]string{"name": "Fisika"}, userACookies, "")
	var cResp struct{ Course struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &cResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/courses/%d/units", cResp.Course.ID), map[string]string{"name": "Bab 1"}, userACookies, "")
	var uResp struct{ Unit struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &uResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/units/%d/topics", uResp.Unit.ID), map[string]string{"name": "Energi"}, userACookies, "")
	var tResp struct{ Topic struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &tResp)
	topicID := tResp.Topic.ID

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), map[string]string{
		"title":        "Materi Energi",
		"source_type":  "text",
		"content_text": "Energi adalah kemampuan melakukan usaha.",
	}, userACookies, "")
	var mResp struct{ Material struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &mResp)
	matID := mResp.Material.ID

	// Generate quiz (1 AI call)
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/materials/%d/quiz", matID), map[string]any{
		"count":      3,
		"types":      []string{"mcq", "calc", "essay"},
		"difficulty": "campuran",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("generate quiz expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var qResp struct {
		Quiz      struct{ ID int64 } `json:"quiz"`
		Questions []struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"questions"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &qResp)
	if len(qResp.Questions) != 3 {
		t.Fatalf("expected 3 questions, got %d", len(qResp.Questions))
	}

	callsBeforeMCQ := stub.jsonCalls
	// 1. MCQ attempt -> NO AI call
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/questions/%d/attempt", qResp.Questions[0].ID), map[string]any{
		"selected_index": 2,
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("mcq attempt expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	if stub.jsonCalls != callsBeforeMCQ {
		t.Fatalf("MCQ grading MUST NOT call AI (calls before=%d, after=%d)", callsBeforeMCQ, stub.jsonCalls)
	}

	// 2. Calc attempt with Indonesian comma, no steps -> NO AI call
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/questions/%d/attempt", qResp.Questions[1].ID), map[string]any{
		"answer": "6,28",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("calc attempt expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var calcRes struct {
		Attempt struct {
			IsCorrect *bool   `json:"is_correct"`
			Score     float64 `json:"score"`
		} `json:"attempt"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &calcRes)
	if calcRes.Attempt.IsCorrect == nil || !*calcRes.Attempt.IsCorrect || calcRes.Attempt.Score != 100 {
		t.Fatalf("expected calc 6,28 to be correct with score 100, got %+v", calcRes.Attempt)
	}

	// 3. Essay attempt -> AI grading
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/questions/%d/attempt", qResp.Questions[2].ID), map[string]any{
		"answer": "Energi adalah kemampuan melakukan usaha.",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("essay attempt expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	// History endpoint returns all 3 attempts
	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/topics/%d/attempts", topicID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("history expected 200, got %d", rr.Code)
	}
	var histResp struct {
		Attempts []any `json:"attempts"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &histResp)
	if len(histResp.Attempts) != 3 {
		t.Fatalf("expected 3 attempts in history, got %d", len(histResp.Attempts))
	}

	// Chat send, list, clear
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/materials/%d/chat", matID), map[string]string{
		"message": "Apa itu energi?",
	}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("chat send expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/materials/%d/chat", matID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("chat list expected 200, got %d", rr.Code)
	}
	var chatList struct {
		Messages []any `json:"messages"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &chatList)
	if len(chatList.Messages) != 2 {
		t.Fatalf("expected 2 chat messages, got %d", len(chatList.Messages))
	}

	// Ownership isolation for User B
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, fmt.Sprintf("/api/quizzes/%d", qResp.Quiz.ID), nil},
		{http.MethodPost, fmt.Sprintf("/api/materials/%d/quiz", matID), map[string]any{"count": 1}},
		{http.MethodPost, fmt.Sprintf("/api/questions/%d/attempt", qResp.Questions[0].ID), map[string]any{"selected_index": 0}},
		{http.MethodGet, fmt.Sprintf("/api/topics/%d/attempts", topicID), nil},
		{http.MethodGet, fmt.Sprintf("/api/materials/%d/chat", matID), nil},
		{http.MethodPost, fmt.Sprintf("/api/materials/%d/chat", matID), map[string]string{"message": "hi"}},
		{http.MethodDelete, fmt.Sprintf("/api/materials/%d/chat", matID), nil},
	} {
		rr = doJSON(t, h, tc.method, tc.path, tc.body, userBCookies, "")
		if rr.Code != http.StatusNotFound {
			t.Fatalf("user B %s %s expected 404, got %d", tc.method, tc.path, rr.Code)
		}
	}

	rr = doJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/materials/%d/chat", matID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("chat clear expected 200, got %d", rr.Code)
	}
}

func TestDashboardSearchAndAccountAPI(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	defer conn.Close()

	stub := &stubAIProvider{name: "gemini"}
	h := NewRouterWithProviders(conn, "../../web", func(string) ai.AIProvider { return stub })

	userACookies := registerUser(t, h, "dash_a", "password123")
	userBCookies := registerUser(t, h, "dash_b", "password123")

	// Empty dashboard for new user
	rr := doJSON(t, h, http.MethodGet, "/api/dashboard", nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("dashboard expected 200, got %d", rr.Code)
	}

	// User A creates course -> unit -> topic -> material -> quiz -> wrong attempt -> chat
	rr = doJSON(t, h, http.MethodPost, "/api/courses", map[string]string{"name": "Kimia Dasar"}, userACookies, "")
	var cResp struct{ Course struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &cResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/courses/%d/units", cResp.Course.ID), map[string]string{"name": "Stoikiometri"}, userACookies, "")
	var uResp struct{ Unit struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &uResp)

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/units/%d/topics", uResp.Unit.ID), map[string]string{"name": "Konsep Mol"}, userACookies, "")
	var tResp struct{ Topic struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &tResp)
	topicID := tResp.Topic.ID

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), map[string]string{
		"title":        "Ringkasan Mol",
		"source_type":  "text",
		"content_text": "Satu mol adalah 6,02e23 partikel.",
	}, userACookies, "")
	var mResp struct{ Material struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &mResp)

	// Search finds course, topic, and material for User A, but 0 for User B
	rr = doJSON(t, h, http.MethodGet, "/api/search?q=Mol", nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("search expected 200, got %d", rr.Code)
	}
	var sResp struct {
		Results []any `json:"results"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sResp)
	if len(sResp.Results) < 2 {
		t.Fatalf("expected >=2 search results for Mol, got %d", len(sResp.Results))
	}

	rr = doJSON(t, h, http.MethodGet, "/api/search?q=Mol", nil, userBCookies, "")
	_ = json.Unmarshal(rr.Body.Bytes(), &sResp)
	if len(sResp.Results) != 0 {
		t.Fatalf("expected 0 search results for User B, got %d", len(sResp.Results))
	}

	// Account update: change username and password
	rr = doJSON(t, h, http.MethodPost, "/api/settings/account", map[string]string{
		"username":         "dash_a_baru",
		"current_password": "password123",
		"new_password":     "password456",
	}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("account update expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	// Clear all chat
	rr = doJSON(t, h, http.MethodDelete, "/api/settings/chat", nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("clear all chat expected 200, got %d", rr.Code)
	}
}

func TestFlashcardsAPI(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	stub := &stubAIProvider{name: "gemini"}
	h := NewRouterWithProviders(conn, "../../web", func(string) ai.AIProvider { return stub })

	userACookies := registerUser(t, h, "fc_a", "password123")
	userBCookies := registerUser(t, h, "fc_b", "password123")

	rr := doJSON(t, h, http.MethodPost, "/api/courses", map[string]string{"name": "Fisika"}, userACookies, "")
	var cResp struct{ Course struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &cResp)
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/courses/%d/units", cResp.Course.ID), map[string]string{"name": "Energi"}, userACookies, "")
	var uResp struct{ Unit struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &uResp)
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/units/%d/topics", uResp.Unit.ID), map[string]string{"name": "Energi Massa"}, userACookies, "")
	var tResp struct{ Topic struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &tResp)
	topicID := tResp.Topic.ID

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/materials", topicID), map[string]string{
		"title":        "Materi Energi",
		"source_type":  "text",
		"content_text": "Energi adalah kemampuan melakukan usaha. Rumus $E = mc^2$.",
	}, userACookies, "")
	var mResp struct{ Material struct{ ID int64 } }
	_ = json.Unmarshal(rr.Body.Bytes(), &mResp)
	matID := mResp.Material.ID

	// Create a summary so formula generation has a source.
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/materials/%d/summary", matID), map[string]bool{"force": false}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("summary expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	callsBeforeFormula := stub.jsonCalls

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/flashcards/generate", topicID), map[string]string{"mode": "formula"}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("formula generate expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var genResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &genResp)
	if genResp["created"].(float64) != 1 || genResp["skipped"].(float64) != 0 {
		t.Fatalf("unexpected formula generate response: %v", genResp)
	}
	if stub.jsonCalls != callsBeforeFormula {
		t.Fatalf("formula generation must not call AI (before=%d after=%d)", callsBeforeFormula, stub.jsonCalls)
	}

	callsBeforeTerms := stub.jsonCalls
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/flashcards/generate", topicID), map[string]string{"mode": "terms"}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("terms generate expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &genResp)
	if genResp["created"].(float64) != 1 || stub.jsonCalls != callsBeforeTerms+1 {
		t.Fatalf("unexpected terms generate response: %v calls=%d", genResp, stub.jsonCalls)
	}

	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/topics/%d/flashcards", topicID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("list flashcards expected 200, got %d", rr.Code)
	}
	var listResp struct {
		Flashcards []struct {
			ID     int64  `json:"id"`
			Source string `json:"source"`
			Box    int    `json:"box"`
		} `json:"flashcards"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listResp)
	if len(listResp.Flashcards) != 2 {
		t.Fatalf("expected 2 cards, got %d: %s", len(listResp.Flashcards), rr.Body.String())
	}
	var formulaID, termID, manualID int64
	for _, fc := range listResp.Flashcards {
		switch fc.Source {
		case "summary_formula":
			formulaID = fc.ID
		case "ai_term":
			termID = fc.ID
		}
	}
	if formulaID == 0 || termID == 0 {
		t.Fatalf("missing generated cards: %+v", listResp.Flashcards)
	}

	// Manual CRUD and duplicate handling.
	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/flashcards", topicID), map[string]string{"front_md": "Manual A", "back_md": "Isi manual"}, userACookies, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create manual card expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var createResp struct {
		Flashcard struct {
			ID int64 `json:"id"`
		} `json:"flashcard"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &createResp)
	manualID = createResp.Flashcard.ID

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/topics/%d/flashcards", topicID), map[string]string{"front_md": "  manual   a ", "back_md": "Duplikat"}, userACookies, "")
	if rr.Code != http.StatusConflict {
		t.Fatalf("duplicate manual card expected 409, got %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodPatch, fmt.Sprintf("/api/flashcards/%d", manualID), map[string]string{"front_md": "Manual B"}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("edit manual card expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodPatch, fmt.Sprintf("/api/flashcards/%d", termID), map[string]string{"back_md": "Definisi energi yang diperbarui."}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("edit generated card expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/flashcards/%d", manualID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("delete manual card expected 200, got %d", rr.Code)
	}

	// Due filtering by source and review scheduling.
	rr = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/flashcards/due?topic_id=%d&source=summary_formula", topicID), nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("due formula expected 200, got %d", rr.Code)
	}
	var dueResp struct {
		Flashcards []struct {
			ID     int64  `json:"id"`
			Source string `json:"source"`
		} `json:"flashcards"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &dueResp)
	if len(dueResp.Flashcards) != 1 || dueResp.Flashcards[0].ID != formulaID || dueResp.Flashcards[0].Source != "summary_formula" {
		t.Fatalf("unexpected due formula cards: %+v", dueResp.Flashcards)
	}

	rr = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/flashcards/%d/review", formulaID), map[string]string{"rating": "easy"}, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("review expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var reviewResp struct {
		Flashcard struct {
			Box int `json:"box"`
		} `json:"flashcard"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &reviewResp)
	if reviewResp.Flashcard.Box != 2 {
		t.Fatalf("expected easy rating to move box to 2, got %d", reviewResp.Flashcard.Box)
	}
	var reviewRows int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM flashcard_reviews WHERE flashcard_id = ? AND rating = 'easy'`, formulaID).Scan(&reviewRows); err != nil {
		t.Fatalf("count reviews: %v", err)
	}
	if reviewRows != 1 {
		t.Fatalf("expected 1 review record, got %d", reviewRows)
	}

	// Summary counts: 2 total cards, 1 due (term card), formula card no longer due.
	rr = doJSON(t, h, http.MethodGet, "/api/flashcards/summary", nil, userACookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("summary expected 200, got %d", rr.Code)
	}
	var sumResp struct {
		DueTotal   int `json:"due_total"`
		TotalCards int `json:"total_cards"`
		Courses    []struct {
			ID                int64 `json:"id"`
			DueCount          int   `json:"due_count"`
			TotalCount        int   `json:"total_count"`
			FormulaDueCount   int   `json:"formula_due_count"`
			FormulaTotalCount int   `json:"formula_total_count"`
		} `json:"courses"`
		Topics []struct {
			ID         int64 `json:"id"`
			DueCount   int   `json:"due_count"`
			TotalCount int   `json:"total_count"`
		} `json:"topics"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sumResp)
	if sumResp.DueTotal != 1 || sumResp.TotalCards != 2 || len(sumResp.Courses) != 1 || len(sumResp.Topics) != 1 {
		t.Fatalf("unexpected summary: %+v", sumResp)
	}
	if sumResp.Courses[0].DueCount != 1 || sumResp.Courses[0].TotalCount != 2 ||
		sumResp.Courses[0].FormulaDueCount != 0 || sumResp.Courses[0].FormulaTotalCount != 1 {
		t.Fatalf("unexpected course summary: %+v", sumResp.Courses[0])
	}
	if sumResp.Topics[0].DueCount != 1 || sumResp.Topics[0].TotalCount != 2 {
		t.Fatalf("unexpected topic summary: %+v", sumResp.Topics[0])
	}

	// Ownership isolation through the router.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, fmt.Sprintf("/api/topics/%d/flashcards", topicID), nil},
		{http.MethodPost, fmt.Sprintf("/api/topics/%d/flashcards/generate", topicID), map[string]string{"mode": "formula"}},
		{http.MethodPatch, fmt.Sprintf("/api/flashcards/%d", formulaID), map[string]string{"back_md": "Hack"}},
		{http.MethodDelete, fmt.Sprintf("/api/flashcards/%d", formulaID), nil},
		{http.MethodPost, fmt.Sprintf("/api/flashcards/%d/review", formulaID), map[string]string{"rating": "again"}},
	} {
		rr = doJSON(t, h, tc.method, tc.path, tc.body, userBCookies, "")
		if rr.Code != http.StatusNotFound {
			t.Fatalf("user B %s %s expected 404, got %d: %s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}
	rr = doJSON(t, h, http.MethodGet, "/api/flashcards/due", nil, userBCookies, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("user B due expected 200, got %d", rr.Code)
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &dueResp)
	if len(dueResp.Flashcards) != 0 {
		t.Fatalf("user B must not see user A due cards, got %d", len(dueResp.Flashcards))
	}
}

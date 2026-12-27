package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/db"
)

type flashcardStubProvider struct {
	name       string
	calls      int
	response   string
	usage      ai.Usage
	lastSystem string
	lastPrompt string
}

func (s *flashcardStubProvider) Name() string { return s.name }

func (s *flashcardStubProvider) GenerateText(context.Context, string, string) (string, ai.Usage, error) {
	return "", ai.Usage{}, ai.ErrUnsupported
}

func (s *flashcardStubProvider) GenerateJSON(_ context.Context, system, prompt string, validate func([]byte) error) (json.RawMessage, ai.Usage, error) {
	s.calls++
	s.lastSystem = system
	s.lastPrompt = prompt
	if s.response == "" {
		return nil, s.usage, errors.New("stub response kosong")
	}
	raw := []byte(s.response)
	if validate != nil {
		if err := validate(raw); err != nil {
			return nil, s.usage, err
		}
	}
	return json.RawMessage(raw), s.usage, nil
}

func (s *flashcardStubProvider) ExtractFromFile(context.Context, []byte, string) (string, ai.Usage, error) {
	return "", ai.Usage{}, ai.ErrUnsupported
}

func flashcardTestRequest(method, target, body, pathName, pathValue string, user *auth.User) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	if pathName != "" {
		req.SetPathValue(pathName, pathValue)
	}
	return req.WithContext(auth.WithUser(req.Context(), user))
}

func TestFlashcardOwnership(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	mustExec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}

	user1 := mustExec(`INSERT INTO users (username, password_hash) VALUES ('owner_one', 'x')`)
	user2 := mustExec(`INSERT INTO users (username, password_hash) VALUES ('owner_two', 'x')`)
	course1 := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Fisika', '#D99B26')`, user1)
	unit1 := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab 1')`, course1)
	topic1 := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Gerak', 0, 'doing')`, unit1)
	material1 := mustExec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi Fisika', 'text', 'F = m a', 'hash1')`, topic1)
	summaryJSON := `{"title":"Gerak","sections":[{"heading":"Hukum","bullets":["F = m a"]}],"formulas":[{"latex":"F = m a","name":"Newton","symbols":"F = gaya"}],"keywords":[]}`
	mustExec(`INSERT INTO summaries (material_id, content_json, provider, prompt_version) VALUES (?, ?, 'gemini', 'v1')`, material1, summaryJSON)

	course2 := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Kimia', '#34A867')`, user2)
	unit2 := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab Lain')`, course2)
	topic2 := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Atom', 0, 'doing')`, unit2)
	material2 := mustExec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi Kimia', 'text', 'Atom', 'hash2')`, topic2)
	card1 := mustExec(`INSERT INTO flashcards (topic_id, source, front_md, back_md, dedupe_key, box, due_at) VALUES (?, 'manual', 'A', 'B', 'key1', 0, datetime('now'))`, topic1)
	card2 := mustExec(`INSERT INTO flashcards (topic_id, source, front_md, back_md, dedupe_key, box, due_at) VALUES (?, 'manual', 'Rahasia', 'Milik orang lain', 'key2', 0, datetime('now'))`, topic2)
	mustExec(`INSERT INTO flashcards (topic_id, source, front_md, back_md, dedupe_key, box, due_at) VALUES (?, 'summary_formula', 'Rumus: Newton', '$$F = m a$$', 'key3', 0, datetime('now'))`, topic2)

	stub := &flashcardStubProvider{name: "stub", response: `{"cards":[{"front_md":"Atom","back_md":"Partikel"}]}`}
	h := &FlashcardHandler{DB: conn, GetProvider: func(string) ai.AIProvider { return stub }}
	ownerOne := &auth.User{ID: user1, Username: "owner_one"}

	// Topic-scoped endpoints must reject another user's topic.
	rr := httptest.NewRecorder()
	h.ListTopicFlashcards(rr, flashcardTestRequest(http.MethodGet, "/api/topics/"+itoa64(topic2)+"/flashcards", "", "id", itoa64(topic2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("list other topic: got %d, want 404", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.CreateFlashcard(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topic2)+"/flashcards", `{"front_md":"X","back_md":"Y"}`, "id", itoa64(topic2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("create on other topic: got %d, want 404", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.GenerateFlashcards(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topic2)+"/flashcards/generate", `{"mode":"formula"}`, "id", itoa64(topic2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("generate on other topic: got %d, want 404", rr.Code)
	}

	// Card-scoped endpoints must reject another user's flashcards.
	rr = httptest.NewRecorder()
	h.UpdateFlashcard(rr, flashcardTestRequest(http.MethodPatch, "/api/flashcards/"+itoa64(card2), `{"front_md":"Dibajak"}`, "id", itoa64(card2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("update other card: got %d, want 404", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.DeleteFlashcard(rr, flashcardTestRequest(http.MethodDelete, "/api/flashcards/"+itoa64(card2), "", "id", itoa64(card2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("delete other card: got %d, want 404", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ReviewFlashcard(rr, flashcardTestRequest(http.MethodPost, "/api/flashcards/"+itoa64(card2)+"/review", `{"rating":"good"}`, "id", itoa64(card2), ownerOne))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("review other card: got %d, want 404", rr.Code)
	}

	var otherReviews int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM flashcard_reviews WHERE flashcard_id = ?`, card2).Scan(&otherReviews); err != nil {
		t.Fatalf("count reviews: %v", err)
	}
	if otherReviews != 0 {
		t.Fatalf("expected no review inserted for other user's card, got %d", otherReviews)
	}

	// Due list must only include cards owned by the authenticated user.
	rr = httptest.NewRecorder()
	h.ListDueFlashcards(rr, flashcardTestRequest(http.MethodGet, "/api/flashcards/due", "", "", "", ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("due list status: %d", rr.Code)
	}
	var dueResp struct {
		Flashcards []Flashcard `json:"flashcards"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &dueResp); err != nil {
		t.Fatalf("decode due list: %v", err)
	}
	if len(dueResp.Flashcards) != 1 || dueResp.Flashcards[0].ID != card1 {
		t.Fatalf("expected only own card %d, got %+v", card1, dueResp.Flashcards)
	}

	// Filtering due cards by another user's course/topic must never leak cards.
	rr = httptest.NewRecorder()
	h.ListDueFlashcards(rr, flashcardTestRequest(http.MethodGet, "/api/flashcards/due?course_id="+itoa64(course2), "", "", "", ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("due list other course status: %d", rr.Code)
	}
	dueResp.Flashcards = nil
	if err := json.Unmarshal(rr.Body.Bytes(), &dueResp); err != nil {
		t.Fatalf("decode due list other course: %v", err)
	}
	if len(dueResp.Flashcards) != 0 {
		t.Fatalf("expected no cards for other user's course, got %d", len(dueResp.Flashcards))
	}

	// Summary must only count the authenticated user's cards.
	rr = httptest.NewRecorder()
	h.GetFlashcardsSummary(rr, flashcardTestRequest(http.MethodGet, "/api/flashcards/summary", "", "", "", ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("summary status: %d", rr.Code)
	}
	var summaryResp struct {
		DueTotal int                      `json:"due_total"`
		Total    int                      `json:"total_cards"`
		Courses  []flashcardCourseSummary `json:"courses"`
		Topics   []flashcardTopicSummary  `json:"topics"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &summaryResp); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if summaryResp.DueTotal != 1 || summaryResp.Total != 1 {
		t.Fatalf("unexpected own summary counts: due=%d total=%d", summaryResp.DueTotal, summaryResp.Total)
	}
	if len(summaryResp.Courses) != 1 || summaryResp.Courses[0].ID != course1 {
		t.Fatalf("unexpected courses in summary: %+v", summaryResp.Courses)
	}
	if len(summaryResp.Topics) != 1 || summaryResp.Topics[0].ID != topic1 {
		t.Fatalf("unexpected topics in summary: %+v", summaryResp.Topics)
	}

	// Owner CRUD: manual card create, duplicate dedupe, edit, delete.
	rr = httptest.NewRecorder()
	h.CreateFlashcard(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topic1)+"/flashcards", `{"front_md":"Manual Baru","back_md":"Isi kartu"}`, "id", itoa64(topic1), ownerOne))
	if rr.Code != http.StatusCreated {
		t.Fatalf("create own manual card: got %d body=%s", rr.Code, rr.Body.String())
	}
	var createdResp struct {
		Flashcard Flashcard `json:"flashcard"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("decode created card: %v", err)
	}
	manualID := createdResp.Flashcard.ID
	if manualID == 0 || createdResp.Flashcard.Source != "manual" {
		t.Fatalf("unexpected created manual card: %+v", createdResp.Flashcard)
	}

	rr = httptest.NewRecorder()
	h.CreateFlashcard(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topic1)+"/flashcards", `{"front_md":"  manual   baru ","back_md":"Duplikat"}`, "id", itoa64(topic1), ownerOne))
	if rr.Code != http.StatusConflict {
		t.Fatalf("duplicate manual card: got %d want 409", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.UpdateFlashcard(rr, flashcardTestRequest(http.MethodPatch, "/api/flashcards/"+itoa64(manualID), `{"front_md":"Manual Diubah","back_md":"Isi baru"}`, "id", itoa64(manualID), ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("update own manual card: got %d body=%s", rr.Code, rr.Body.String())
	}
	var updatedResp struct {
		Flashcard Flashcard `json:"flashcard"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &updatedResp); err != nil {
		t.Fatalf("decode updated card: %v", err)
	}
	if updatedResp.Flashcard.FrontMD != "Manual Diubah" || updatedResp.Flashcard.BackMD != "Isi baru" {
		t.Fatalf("unexpected updated card: %+v", updatedResp.Flashcard)
	}

	rr = httptest.NewRecorder()
	h.DeleteFlashcard(rr, flashcardTestRequest(http.MethodDelete, "/api/flashcards/"+itoa64(manualID), "", "id", itoa64(manualID), ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("delete own manual card: got %d", rr.Code)
	}

	// Owner review updates schedule and stores review history.
	rr = httptest.NewRecorder()
	h.ReviewFlashcard(rr, flashcardTestRequest(http.MethodPost, "/api/flashcards/"+itoa64(card1)+"/review", `{"rating":"good"}`, "id", itoa64(card1), ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("review own card: got %d body=%s", rr.Code, rr.Body.String())
	}
	var reviewResp struct {
		Flashcard Flashcard `json:"flashcard"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &reviewResp); err != nil {
		t.Fatalf("decode review result: %v", err)
	}
	if reviewResp.Flashcard.Box != 1 || reviewResp.Flashcard.LastReviewedAt == nil {
		t.Fatalf("unexpected reviewed card: %+v", reviewResp.Flashcard)
	}
	var reviewRating string
	if err := conn.QueryRow(`SELECT rating FROM flashcard_reviews WHERE flashcard_id = ? ORDER BY id DESC LIMIT 1`, card1).Scan(&reviewRating); err != nil {
		t.Fatalf("load review history: %v", err)
	}
	if reviewRating != "good" {
		t.Fatalf("expected review rating good, got %q", reviewRating)
	}

	// Reviewed card is no longer due immediately.
	rr = httptest.NewRecorder()
	h.ListDueFlashcards(rr, flashcardTestRequest(http.MethodGet, "/api/flashcards/due?topic_id="+itoa64(topic1), "", "", "", ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("due list after review status: %d", rr.Code)
	}
	dueResp.Flashcards = nil
	if err := json.Unmarshal(rr.Body.Bytes(), &dueResp); err != nil {
		t.Fatalf("decode due list after review: %v", err)
	}
	if len(dueResp.Flashcards) != 0 {
		t.Fatalf("expected reviewed card not due, got %d", len(dueResp.Flashcards))
	}

	// Deleting a card cascades its review history.
	rr = httptest.NewRecorder()
	h.DeleteFlashcard(rr, flashcardTestRequest(http.MethodDelete, "/api/flashcards/"+itoa64(card1), "", "id", itoa64(card1), ownerOne))
	if rr.Code != http.StatusOK {
		t.Fatalf("delete reviewed card: got %d", rr.Code)
	}
	var reviewCount int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM flashcard_reviews WHERE flashcard_id = ?`, card1).Scan(&reviewCount); err != nil {
		t.Fatalf("count reviews after cascade: %v", err)
	}
	if reviewCount != 0 {
		t.Fatalf("expected cascade delete of reviews, got %d", reviewCount)
	}

	_ = material2
}

func TestGenerateFormulaCardsWithoutAIAndDedupe(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	mustExec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}

	userID := mustExec(`INSERT INTO users (username, password_hash) VALUES ('formula_user', 'x')`)
	courseID := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Fisika', '#D99B26')`, userID)
	unitID := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab 1')`, courseID)
	topicID := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Mekanika', 0, 'doing')`, unitID)
	matID := mustExec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Mekanika', 'text', 'Isi materi', 'hash')`, topicID)
	summaryJSON := `{"title":"Mekanika","sections":[{"heading":"Hukum","bullets":["F = m a"]}],"formulas":[{"latex":"F = m a","name":"Hukum Newton","symbols":"F = gaya, m = massa, a = percepatan"},{"latex":"E = mc^2","name":"Relativitas","symbols":"E = energi"},{"latex":"F = m a","name":"Hukum Newton","symbols":"duplikat"}],"keywords":[]}`
	mustExec(`INSERT INTO summaries (material_id, content_json, provider, prompt_version) VALUES (?, ?, 'gemini', 'v1')`, matID, summaryJSON)
	// Formula generation must work even when the daily AI limit is exhausted.
	mustExec(`INSERT INTO settings (user_id, provider, daily_ai_limit) VALUES (?, 'gemini', 0)`, userID)

	stub := &flashcardStubProvider{name: "stub", response: `{"cards":[{"front_md":"Tidak boleh dipanggil","back_md":"x"}]}`}
	h := &FlashcardHandler{DB: conn, GetProvider: func(string) ai.AIProvider { return stub }}
	user := &auth.User{ID: userID, Username: "formula_user"}

	callGenerate := func() (int, map[string]any) {
		t.Helper()
		rr := httptest.NewRecorder()
		h.GenerateFlashcards(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topicID)+"/flashcards/generate", `{"mode":"formula"}`, "id", itoa64(topicID), user))
		var body map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		return rr.Code, body
	}

	code, body := callGenerate()
	if code != http.StatusOK {
		t.Fatalf("first generate status: %d body=%v", code, body)
	}
	if body["created"].(float64) != 2 || body["skipped"].(float64) != 1 {
		t.Fatalf("expected 2 created and 1 skipped, got %v", body)
	}
	if stub.calls != 0 {
		t.Fatalf("formula generation must not call AI, got %d calls", stub.calls)
	}
	var usageCount int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM ai_usage WHERE user_id = ?`, userID).Scan(&usageCount); err != nil {
		t.Fatalf("count ai_usage: %v", err)
	}
	if usageCount != 0 {
		t.Fatalf("formula generation must not record AI usage, got %d", usageCount)
	}

	code, body = callGenerate()
	if code != http.StatusOK {
		t.Fatalf("second generate status: %d", code)
	}
	if body["created"].(float64) != 0 || body["skipped"].(float64) != 3 {
		t.Fatalf("expected 0 created and 3 skipped on second run, got %v", body)
	}
	var cardCount int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM flashcards WHERE topic_id = ?`, topicID).Scan(&cardCount); err != nil {
		t.Fatalf("count cards: %v", err)
	}
	if cardCount != 2 {
		t.Fatalf("expected no duplicate cards, got %d", cardCount)
	}

	var front, back, source string
	var box int
	if err := conn.QueryRow(`SELECT front_md, back_md, source, box FROM flashcards WHERE topic_id = ? ORDER BY id ASC LIMIT 1`, topicID).Scan(&front, &back, &source, &box); err != nil {
		t.Fatalf("load formula card: %v", err)
	}
	if front != "Rumus: Hukum Newton" {
		t.Fatalf("unexpected front: %q", front)
	}
	if source != "summary_formula" || box != 0 {
		t.Fatalf("unexpected source/box: %s/%d", source, box)
	}
	if !strings.Contains(back, "$$") || !strings.Contains(back, "F = m a") || !strings.Contains(back, "F = gaya") {
		t.Fatalf("unexpected formula back: %q", back)
	}
}

func TestGenerateTermCardsUsesOneAIAndDailyLimit(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	mustExec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}

	userID := mustExec(`INSERT INTO users (username, password_hash) VALUES ('term_user', 'x')`)
	courseID := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Biologi', '#34A867')`, userID)
	unitID := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab 1')`, courseID)
	topicID := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Fotosintesis', 0, 'doing')`, unitID)
	mustExec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Fotosintesis', 'text', 'Fotosintesis menghasilkan glukosa dengan bantuan klorofil.', 'hash')`, topicID)

	aiJSON := `{"cards":[{"front_md":"Apa itu fotosintesis?","back_md":"Proses tumbuhan membuat makanan."},{"front_md":"Klorofil","back_md":"Pigmen hijau pada tumbuhan."}]}`
	stub := &flashcardStubProvider{
		name:     "stub",
		response: aiJSON,
		usage:    ai.Usage{TokensIn: 11, TokensOut: 22},
	}
	h := &FlashcardHandler{DB: conn, GetProvider: func(string) ai.AIProvider { return stub }}
	user := &auth.User{ID: userID, Username: "term_user"}

	callTerms := func() (int, map[string]any) {
		t.Helper()
		rr := httptest.NewRecorder()
		h.GenerateFlashcards(rr, flashcardTestRequest(http.MethodPost, "/api/topics/"+itoa64(topicID)+"/flashcards/generate", `{"mode":"terms"}`, "id", itoa64(topicID), user))
		var body map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		return rr.Code, body
	}

	code, body := callTerms()
	if code != http.StatusOK {
		t.Fatalf("terms generate status: %d body=%v", code, body)
	}
	if stub.calls != 1 {
		t.Fatalf("expected exactly one AI call, got %d", stub.calls)
	}
	if body["created"].(float64) != 2 {
		t.Fatalf("expected 2 created term cards, got %v", body)
	}
	if !strings.Contains(stub.lastPrompt, "Fotosintesis menghasilkan glukosa") {
		t.Fatalf("prompt should include material text, got %q", stub.lastPrompt)
	}
	if !strings.Contains(stub.lastSystem, `"cards"`) {
		t.Fatalf("system prompt should describe cards JSON schema, got %q", stub.lastSystem)
	}

	var usageCount, usageIn, usageOut int
	if err := conn.QueryRow(`SELECT COUNT(1), COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0) FROM ai_usage WHERE user_id = ? AND kind = 'flashcard'`, userID).Scan(&usageCount, &usageIn, &usageOut); err != nil {
		t.Fatalf("load ai_usage: %v", err)
	}
	if usageCount != 1 || usageIn != 11 || usageOut != 22 {
		t.Fatalf("unexpected ai_usage: count=%d in=%d out=%d", usageCount, usageIn, usageOut)
	}

	// Running again calls AI once more but skips all duplicates.
	code, body = callTerms()
	if code != http.StatusOK {
		t.Fatalf("second terms generate status: %d", code)
	}
	if stub.calls != 2 {
		t.Fatalf("expected second AI call, got %d", stub.calls)
	}
	if body["created"].(float64) != 0 || body["skipped"].(float64) != 2 {
		t.Fatalf("expected 0 created and 2 skipped, got %v", body)
	}
	var cardCount int
	if err := conn.QueryRow(`SELECT COUNT(1) FROM flashcards WHERE topic_id = ? AND source = 'ai_term'`, topicID).Scan(&cardCount); err != nil {
		t.Fatalf("count term cards: %v", err)
	}
	if cardCount != 2 {
		t.Fatalf("expected 2 unique term cards, got %d", cardCount)
	}

	// Daily limit blocks term generation before calling AI.
	mustExec(`INSERT INTO settings (user_id, provider, daily_ai_limit) VALUES (?, 'gemini', 1) ON CONFLICT(user_id) DO UPDATE SET daily_ai_limit = 1`, userID)
	callsBefore := stub.calls
	code, _ = callTerms()
	if code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when daily limit reached, got %d", code)
	}
	if stub.calls != callsBefore {
		t.Fatalf("AI provider must not be called when daily limit reached")
	}
}

func TestFormulaGenerationIgnoresDailyLimitAndTermOneToTenValidation(t *testing.T) {
	// ValidateFlashcardsJSON enforces max 10 and non-empty fronts/backs.
	tooMany := `{"cards":[` + strings.Repeat(`{"front_md":"A","back_md":"B"},`, 10) + `{"front_md":"A","back_md":"B"}]}`
	if err := ai.ValidateFlashcardsJSON([]byte(tooMany)); err == nil {
		t.Fatalf("expected >10 cards to be rejected")
	}
	if err := ai.ValidateFlashcardsJSON([]byte(`{"cards":[{"front_md":"","back_md":"B"}]}`)); err == nil {
		t.Fatalf("expected empty front to be rejected")
	}
	if err := ai.ValidateFlashcardsJSON([]byte(`{"cards":[{"front_md":"A","back_md":"B"}]}`)); err != nil {
		t.Fatalf("expected valid card JSON, got %v", err)
	}
}

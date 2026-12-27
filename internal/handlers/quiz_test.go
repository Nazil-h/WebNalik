package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"nalik/internal/auth"
	"nalik/internal/db"
)

func TestTagFiltersAndWrongByTag(t *testing.T) {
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

	userID := mustExec(`INSERT INTO users (username, password_hash) VALUES ('tag_user', 'x')`)
	otherUserID := mustExec(`INSERT INTO users (username, password_hash) VALUES ('other_user', 'x')`)

	courseID := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Matematika', '#D99B26')`, userID)
	unitID := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab 1')`, courseID)
	topic1 := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Topik 1', 0, 'doing')`, unitID)
	topic2 := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Topik 2', 1, 'todo')`, unitID)

	matID := mustExec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi', 'text', 'isi', 'hash')`, topic1)
	quiz1 := mustExec(`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, '{}')`, topic1, matID)
	quiz2 := mustExec(`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, '{}')`, topic2, matID)

	// q1 has a wrong attempt followed by a correct latest attempt (should not show as wrong).
	q1 := mustExec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Aljabar')`, quiz1)
	mustExec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '0', 0, 0)`, q1)
	mustExec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '1', 1, 100)`, q1)

	q2 := mustExec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Geometri')`, quiz1)
	mustExec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '2', 0, 40)`, q2)

	q3 := mustExec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Aljabar')`, quiz2)
	mustExec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '3', 0, 30)`, q3)

	// Other user's wrong Aljabar question must not leak into results.
	otherCourse := mustExec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Lain', '#34A867')`, otherUserID)
	otherUnit := mustExec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab Lain')`, otherCourse)
	otherTopic := mustExec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Topik Lain', 0, 'doing')`, otherUnit)
	otherQuiz := mustExec(`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, '{}')`, otherTopic, matID)
	otherQ := mustExec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Aljabar')`, otherQuiz)
	mustExec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '0', 0, 10)`, otherQ)

	h := &QuizHandler{DB: conn}
	user := &auth.User{ID: userID, Username: "tag_user"}

	// Filter tag on existing topic attempts endpoint.
	req := httptest.NewRequest(http.MethodGet, "/api/topics/"+strconv.FormatInt(topic1, 10)+"/attempts?tag=Aljabar", nil)
	req.SetPathValue("id", strconv.FormatInt(topic1, 10))
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rr := httptest.NewRecorder()
	h.ListTopicAttempts(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("attempts filter status %d: %s", rr.Code, rr.Body.String())
	}
	var attemptsResp struct {
		Attempts []struct {
			QuestionID int64  `json:"question_id"`
			TopicTag   string `json:"topic_tag"`
		} `json:"attempts"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &attemptsResp); err != nil {
		t.Fatalf("decode attempts: %v", err)
	}
	if len(attemptsResp.Attempts) != 2 {
		t.Fatalf("expected 2 Aljabar attempts on topic 1, got %d", len(attemptsResp.Attempts))
	}
	for _, it := range attemptsResp.Attempts {
		if it.QuestionID != q1 || it.TopicTag != "Aljabar" {
			t.Fatalf("unexpected filtered attempt: %+v", it)
		}
	}

	// Cross-topic wrong questions by tag should only include latest-wrong questions owned by user.
	req = httptest.NewRequest(http.MethodGet, "/api/attempts/wrong?tag=Aljabar", nil)
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rr = httptest.NewRecorder()
	h.ListWrongByTag(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("wrong-by-tag status %d: %s", rr.Code, rr.Body.String())
	}
	var wrongResp struct {
		Questions []struct {
			QuestionID int64  `json:"question_id"`
			TopicTag   string `json:"topic_tag"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &wrongResp); err != nil {
		t.Fatalf("decode wrong questions: %v", err)
	}
	if len(wrongResp.Questions) != 1 || wrongResp.Questions[0].QuestionID != q3 {
		t.Fatalf("expected only question %d, got %+v", q3, wrongResp.Questions)
	}

	// Missing tag should return 400.
	req = httptest.NewRequest(http.MethodGet, "/api/attempts/wrong", nil)
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rr = httptest.NewRecorder()
	h.ListWrongByTag(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing tag, got %d", rr.Code)
	}
}

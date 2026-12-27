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

func TestGetCourseTopicAggregates(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	res, err := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('agg_user', 'x')`)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	userID, _ := res.LastInsertId()

	res, err = conn.Exec(`INSERT INTO courses (user_id, name, color) VALUES (?, 'Fisika', '#D99B26')`, userID)
	if err != nil {
		t.Fatalf("insert course: %v", err)
	}
	courseID, _ := res.LastInsertId()

	res, err = conn.Exec(`INSERT INTO units (course_id, name) VALUES (?, 'Bab 1')`, courseID)
	if err != nil {
		t.Fatalf("insert unit: %v", err)
	}
	unitID, _ := res.LastInsertId()

	res, err = conn.Exec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Energi', 0, 'doing')`, unitID)
	if err != nil {
		t.Fatalf("insert topic 1: %v", err)
	}
	topic1, _ := res.LastInsertId()

	res, err = conn.Exec(`INSERT INTO topics (unit_id, name, position, status) VALUES (?, 'Usaha', 1, 'todo')`, unitID)
	if err != nil {
		t.Fatalf("insert topic 2: %v", err)
	}
	topic2, _ := res.LastInsertId()

	// Topic 1: two materials.
	for _, title := range []string{"Materi A", "Materi B"} {
		if _, err := conn.Exec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, ?, 'text', 'isi', 'hash')`, topic1, title); err != nil {
			t.Fatalf("insert material: %v", err)
		}
	}

	// Topic 1 has an older quiz and a newest quiz. Only the newest quiz counts.
	matRes, err := conn.Exec(`INSERT INTO materials (topic_id, title, source_type, content_text, content_hash) VALUES (?, 'Materi C', 'text', 'isi', 'hash')`, topic1)
	if err != nil {
		t.Fatalf("insert material C: %v", err)
	}
	matID, _ := matRes.LastInsertId()

	oldQuizRes, _ := conn.Exec(`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, '{}')`, topic1, matID)
	oldQuizID, _ := oldQuizRes.LastInsertId()
	oldQRes, _ := conn.Exec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Energi')`, oldQuizID)
	oldQID, _ := oldQRes.LastInsertId()
	if _, err := conn.Exec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '0', 1, 100)`, oldQID); err != nil {
		t.Fatalf("insert old attempt: %v", err)
	}

	newQuizRes, _ := conn.Exec(`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, '{}')`, topic1, matID)
	newQuizID, _ := newQuizRes.LastInsertId()
	q1Res, _ := conn.Exec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'mcq', '{}', 'Energi')`, newQuizID)
	q1ID, _ := q1Res.LastInsertId()
	q2Res, _ := conn.Exec(`INSERT INTO questions (quiz_id, type, data_json, topic_tag) VALUES (?, 'calc', '{}', 'Usaha')`, newQuizID)
	q2ID, _ := q2Res.LastInsertId()

	// Latest attempt for q1 is 80 (earlier 40 must be ignored); q2 latest is 30.
	// Latest quiz score = round((80 + 30) / 2) = 55.
	attempts := []struct {
		questionID int64
		score      int
	}{
		{q1ID, 40},
		{q1ID, 80},
		{q2ID, 30},
	}
	for _, a := range attempts {
		if _, err := conn.Exec(`INSERT INTO attempts (question_id, user_answer, is_correct, score) VALUES (?, '0', 0, ?)`, a.questionID, a.score); err != nil {
			t.Fatalf("insert attempt: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/courses/"+strconv.FormatInt(courseID, 10), nil)
	req.SetPathValue("id", strconv.FormatInt(courseID, 10))
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: userID, Username: "agg_user"}))
	rr := httptest.NewRecorder()

	h := &LearningHandler{DB: conn}
	h.GetCourse(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp struct {
		Units []struct {
			Topics []Topic `json:"topics"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Units) != 1 || len(resp.Units[0].Topics) != 2 {
		t.Fatalf("expected 1 unit with 2 topics, got %+v", resp)
	}

	t1 := resp.Units[0].Topics[0]
	if t1.ID != topic1 {
		t.Fatalf("expected topic id %d, got %d", topic1, t1.ID)
	}
	if t1.MaterialCount != 3 {
		t.Fatalf("expected material_count=3, got %d", t1.MaterialCount)
	}
	if t1.LastScore == nil || *t1.LastScore != 55 {
		t.Fatalf("expected last_score=55, got %v", t1.LastScore)
	}

	t2 := resp.Units[0].Topics[1]
	if t2.ID != topic2 {
		t.Fatalf("expected topic id %d, got %d", topic2, t2.ID)
	}
	if t2.MaterialCount != 0 {
		t.Fatalf("expected material_count=0, got %d", t2.MaterialCount)
	}
	if t2.LastScore != nil {
		t.Fatalf("expected last_score=nil, got %d", *t2.LastScore)
	}
}

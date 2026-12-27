package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/service"
)

type QuizHandler struct {
	DB          *sql.DB
	GetProvider ProviderFactory
}

type QuestionDTO struct {
	ID         int64           `json:"id"`
	QuizID     int64           `json:"quiz_id"`
	Type       string          `json:"type"`
	Data       json.RawMessage `json:"data"`
	TopicTag   string          `json:"topic_tag"`
	Difficulty string          `json:"difficulty"`
	Position   int             `json:"position"`
}

func (h *QuizHandler) GenerateQuiz(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	var req struct {
		Count      int      `json:"count"`
		Types      []string `json:"types"`
		Difficulty string   `json:"difficulty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format konfigurasi soal tidak valid.")
		return
	}

	if req.Count == 0 {
		req.Count = 5
	}
	if req.Count < 1 || req.Count > 15 {
		writeError(w, http.StatusBadRequest, "invalid_count", "Jumlah soal harus antara 1 sampai 15.")
		return
	}
	if len(req.Types) == 0 {
		req.Types = []string{"mcq", "calc", "essay"}
	}
	for _, tp := range req.Types {
		if tp != "mcq" && tp != "calc" && tp != "essay" {
			writeError(w, http.StatusBadRequest, "invalid_type", "Tipe soal harus mcq, calc, atau essay.")
			return
		}
	}
	diff := strings.TrimSpace(req.Difficulty)
	if diff == "" {
		diff = "campuran"
	}

	var topicID int64
	var topicStatus, title, contentText string
	err := h.DB.QueryRow(`
		SELECT t.id, t.status, m.title, m.content_text
		FROM materials m
		JOIN topics t ON t.id = m.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE m.id = ? AND c.user_id = ?
	`, matID, user.ID).Scan(&topicID, &topicStatus, &title, &contentText)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat materi.")
		return
	}

	allowed, _, _, err := service.CheckDailyLimit(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa batas harian AI.")
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis. Tombol AI dinonaktifkan sampai besok.")
		return
	}

	settings, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
		return
	}
	provider := h.GetProvider(settings.Provider)

	sysPrompt, userPrompt := ai.BuildQuizPrompts(title, contentText, req.Count, req.Types, diff)
	rawJSON, usage, err := provider.GenerateJSON(r.Context(), sysPrompt, userPrompt, ai.ValidateQuizJSON)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Gagal membuat latihan soal: "+err.Error())
		return
	}
	_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "quiz", usage.TokensIn, usage.TokensOut)

	var generated ai.GeneratedQuiz
	if err := json.Unmarshal(rawJSON, &generated); err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Format soal dari AI tidak dapat dibaca.")
		return
	}

	cfgBytes, _ := json.Marshal(map[string]any{
		"count":          req.Count,
		"types":          req.Types,
		"difficulty":     diff,
		"prompt_version": ai.QuizPromptVersion,
	})

	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan kuis.")
		return
	}

	qRes, err := tx.Exec(
		`INSERT INTO quizzes (topic_id, material_id, config_json) VALUES (?, ?, ?)`,
		topicID, matID, string(cfgBytes),
	)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan kuis.")
		return
	}
	quizID, _ := qRes.LastInsertId()

	questions := make([]QuestionDTO, 0, len(generated.Questions))
	for idx, item := range generated.Questions {
		dataBytes, _ := json.Marshal(item)
		res, err := tx.Exec(`
			INSERT INTO questions (quiz_id, type, data_json, topic_tag, difficulty, position)
			VALUES (?, ?, ?, ?, ?, ?)
		`, quizID, item.Type, string(dataBytes), item.TopicTag, item.Difficulty, idx)
		if err != nil {
			_ = tx.Rollback()
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan butir soal.")
			return
		}
		qID, _ := res.LastInsertId()
		questions = append(questions, QuestionDTO{
			ID:         qID,
			QuizID:     quizID,
			Type:       item.Type,
			Data:       json.RawMessage(dataBytes),
			TopicTag:   item.TopicTag,
			Difficulty: item.Difficulty,
			Position:   idx,
		})
	}

	if topicStatus == "todo" {
		_, _ = tx.Exec(`UPDATE topics SET status = 'doing', last_opened_at = CURRENT_TIMESTAMP WHERE id = ?`, topicID)
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan penyimpanan kuis.")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"quiz": map[string]any{
			"id":          quizID,
			"topic_id":    topicID,
			"material_id": matID,
			"config":      json.RawMessage(cfgBytes),
		},
		"questions": questions,
	})
}

func (h *QuizHandler) GetQuiz(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	quizID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID kuis tidak valid.")
		return
	}

	var topicID, matID int64
	var cfgJSON, createdAt string
	err := h.DB.QueryRow(`
		SELECT q.topic_id, q.material_id, q.config_json, q.created_at
		FROM quizzes q
		JOIN topics t ON t.id = q.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE q.id = ? AND c.user_id = ?
	`, quizID, user.ID).Scan(&topicID, &matID, &cfgJSON, &createdAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Kuis tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat kuis.")
		return
	}

	rows, err := h.DB.Query(`
		SELECT id, quiz_id, type, data_json, topic_tag, difficulty, position
		FROM questions
		WHERE quiz_id = ?
		ORDER BY position ASC, id ASC
	`, quizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat daftar soal.")
		return
	}
	defer rows.Close()

	questions := []QuestionDTO{}
	for rows.Next() {
		var q QuestionDTO
		var raw string
		if err := rows.Scan(&q.ID, &q.QuizID, &q.Type, &raw, &q.TopicTag, &q.Difficulty, &q.Position); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca soal.")
			return
		}
		q.Data = json.RawMessage(raw)
		questions = append(questions, q)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"quiz": map[string]any{
			"id":          quizID,
			"topic_id":    topicID,
			"material_id": matID,
			"config":      json.RawMessage(cfgJSON),
			"created_at":  createdAt,
		},
		"questions": questions,
	})
}

func (h *QuizHandler) SubmitAttempt(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	questionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID soal tidak valid.")
		return
	}

	var req struct {
		SelectedIndex *int   `json:"selected_index"`
		Answer        string `json:"answer"`
		Steps         string `json:"steps"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format jawaban tidak valid.")
		return
	}

	var qType, dataJSON string
	err := h.DB.QueryRow(`
		SELECT qs.type, qs.data_json
		FROM questions qs
		JOIN quizzes qz ON qz.id = qs.quiz_id
		JOIN topics t ON t.id = qz.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE qs.id = ? AND c.user_id = ?
	`, questionID, user.ID).Scan(&qType, &dataJSON)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Soal tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat soal.")
		return
	}

	var q ai.GeneratedQuestion
	if err := json.Unmarshal([]byte(dataJSON), &q); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Data soal rusak.")
		return
	}

	var userAnswerStored string
	var isCorrect *bool
	var score float64
	var feedbackMD string
	var missingPoints []string

	switch qType {
	case "mcq":
		if req.SelectedIndex == nil || *req.SelectedIndex < 0 || *req.SelectedIndex > 3 {
			writeError(w, http.StatusBadRequest, "invalid_answer", "Pilih salah satu opsi (0-3).")
			return
		}
		ok, sc, fb := service.GradeMCQ(q, *req.SelectedIndex)
		isCorrect = &ok
		score = sc
		feedbackMD = fb
		userAnswerStored = strconv.Itoa(*req.SelectedIndex)

	case "calc":
		ans := strings.TrimSpace(req.Answer)
		if ans == "" {
			writeError(w, http.StatusBadRequest, "invalid_answer", "Jawaban akhir wajib diisi.")
			return
		}
		ok, sc, _, err := service.GradeCalcLocal(q, ans)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_number", "Format angka jawaban tidak dikenali: "+err.Error())
			return
		}
		isCorrect = &ok
		score = sc
		feedbackMD = q.SolutionStepsMD
		if feedbackMD == "" {
			feedbackMD = q.ExplanationMD
		}

		steps := strings.TrimSpace(req.Steps)
		if steps != "" {
			userAnswerStored = ans + "\n\nLangkah:\n" + steps
			allowed, _, _, lErr := service.CheckDailyLimit(h.DB, user.ID)
			if lErr == nil && allowed {
				settings, _ := service.GetUserSettings(h.DB, user.ID)
				provider := h.GetProvider(settings.Provider)
				expectedStr := fmt.Sprintf("%v %s", q.FinalAnswer.Value, q.FinalAnswer.Unit)
				sysP, usrP := ai.BuildGradeCalcStepsPrompts(q.QuestionMD, q.SolutionStepsMD, expectedStr, ans, steps)
				if rawGrade, usage, gErr := provider.GenerateJSON(r.Context(), sysP, usrP, ai.ValidateGradeJSON); gErr == nil {
					_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "grade_calc", usage.TokensIn, usage.TokensOut)
					var gr ai.GradeResult
					if json.Unmarshal(rawGrade, &gr) == nil {
						feedbackMD = gr.FeedbackMD
						missingPoints = gr.MissingPoints
					}
				}
			}
		} else {
			userAnswerStored = ans
		}

	case "essay":
		ans := strings.TrimSpace(req.Answer)
		if ans == "" {
			writeError(w, http.StatusBadRequest, "invalid_answer", "Jawaban uraian tidak boleh kosong.")
			return
		}
		userAnswerStored = ans

		allowed, _, _, err := service.CheckDailyLimit(h.DB, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa batas harian AI.")
			return
		}
		if !allowed {
			writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis. Penilaian uraian membutuhkan AI.")
			return
		}

		settings, err := service.GetUserSettings(h.DB, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
			return
		}
		provider := h.GetProvider(settings.Provider)

		sysP, usrP := ai.BuildGradeEssayPrompts(q.QuestionMD, q.ModelAnswerMD, q.Rubric, ans)
		rawGrade, usage, err := provider.GenerateJSON(r.Context(), sysP, usrP, ai.ValidateGradeJSON)
		if err != nil {
			writeError(w, http.StatusBadGateway, "ai_error", "Gagal menilai jawaban uraian: "+err.Error())
			return
		}
		_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "grade_essay", usage.TokensIn, usage.TokensOut)

		var gr ai.GradeResult
		if err := json.Unmarshal(rawGrade, &gr); err != nil {
			writeError(w, http.StatusBadGateway, "ai_error", "Format penilaian AI tidak valid.")
			return
		}
		score = gr.Score
		feedbackMD = gr.FeedbackMD
		missingPoints = gr.MissingPoints

	default:
		writeError(w, http.StatusBadRequest, "invalid_type", "Tipe soal tidak dikenal.")
		return
	}

	var isCorrectSQL sql.NullInt64
	if isCorrect != nil {
		isCorrectSQL.Valid = true
		if *isCorrect {
			isCorrectSQL.Int64 = 1
		}
	}

	res, err := h.DB.Exec(`
		INSERT INTO attempts (question_id, user_answer, is_correct, score, feedback_md)
		VALUES (?, ?, ?, ?, ?)
	`, questionID, userAnswerStored, isCorrectSQL, score, feedbackMD)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan hasil penilaian.")
		return
	}
	attemptID, _ := res.LastInsertId()

	writeJSON(w, http.StatusCreated, map[string]any{
		"attempt": map[string]any{
			"id":          attemptID,
			"question_id": questionID,
			"user_answer": userAnswerStored,
			"is_correct":  isCorrect,
			"score":       score,
			"feedback_md": feedbackMD,
		},
		"missing_points": missingPoints,
		"explanation_md": q.ExplanationMD,
		"correct_index":  q.CorrectIndex,
		"final_answer":   q.FinalAnswer,
		"model_answer":   q.ModelAnswerMD,
	})
}

func (h *QuizHandler) ListTopicAttempts(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	var ownerCheck int64
	err := h.DB.QueryRow(`
		SELECT t.id
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE t.id = ? AND c.user_id = ?
	`, topicID, user.ID).Scan(&ownerCheck)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa topik.")
		return
	}

	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	query := `
		SELECT a.id, a.question_id, qs.quiz_id, qs.type, qs.data_json, qs.topic_tag, qs.difficulty,
		       a.user_answer, a.is_correct, a.score, a.feedback_md, a.created_at
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		JOIN quizzes qz ON qz.id = qs.quiz_id
		WHERE qz.topic_id = ?`
	args := []any{topicID}
	if tag != "" {
		query += ` AND qs.topic_tag = ?`
		args = append(args, tag)
	}
	query += ` ORDER BY a.id DESC`

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat riwayat latihan.")
		return
	}
	defer rows.Close()

	type AttemptHistoryItem struct {
		ID           int64           `json:"id"`
		QuestionID   int64           `json:"question_id"`
		QuizID       int64           `json:"quiz_id"`
		QuestionType string          `json:"question_type"`
		QuestionData json.RawMessage `json:"question_data"`
		TopicTag     string          `json:"topic_tag"`
		Difficulty   string          `json:"difficulty"`
		UserAnswer   string          `json:"user_answer"`
		IsCorrect    *bool           `json:"is_correct"`
		Score        float64         `json:"score"`
		FeedbackMD   string          `json:"feedback_md"`
		CreatedAt    string          `json:"created_at"`
	}

	items := []AttemptHistoryItem{}
	for rows.Next() {
		var it AttemptHistoryItem
		var rawData string
		var isCorr sql.NullInt64
		if err := rows.Scan(
			&it.ID, &it.QuestionID, &it.QuizID, &it.QuestionType, &rawData, &it.TopicTag, &it.Difficulty,
			&it.UserAnswer, &isCorr, &it.Score, &it.FeedbackMD, &it.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca riwayat latihan.")
			return
		}
		it.QuestionData = json.RawMessage(rawData)
		if isCorr.Valid {
			b := isCorr.Int64 == 1
			it.IsCorrect = &b
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{"attempts": items})
}

func (h *QuizHandler) ListWrongByTag(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if tag == "" {
		writeError(w, http.StatusBadRequest, "invalid_tag", "Tag topik wajib diisi.")
		return
	}

	rows, err := h.DB.Query(`
		SELECT qs.id, qs.quiz_id, qz.topic_id, t.name, qs.type, qs.data_json, qs.topic_tag, qs.difficulty,
		       a.user_answer, a.is_correct, a.score, a.feedback_md, a.created_at
		FROM questions qs
		JOIN quizzes qz ON qz.id = qs.quiz_id
		JOIN topics t ON t.id = qz.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		JOIN attempts a ON a.id = (
			SELECT a2.id FROM attempts a2
			WHERE a2.question_id = qs.id
			ORDER BY a2.id DESC
			LIMIT 1
		)
		WHERE c.user_id = ? AND qs.topic_tag = ? AND (a.is_correct = 0 OR a.score < 60)
		ORDER BY a.id DESC
	`, user.ID, tag)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat soal yang salah.")
		return
	}
	defer rows.Close()

	type WrongQuestionItem struct {
		QuestionID   int64           `json:"question_id"`
		QuizID       int64           `json:"quiz_id"`
		TopicID      int64           `json:"topic_id"`
		TopicName    string          `json:"topic_name"`
		QuestionType string          `json:"question_type"`
		QuestionData json.RawMessage `json:"question_data"`
		TopicTag     string          `json:"topic_tag"`
		Difficulty   string          `json:"difficulty"`
		UserAnswer   string          `json:"user_answer"`
		IsCorrect    *bool           `json:"is_correct"`
		Score        float64         `json:"score"`
		FeedbackMD   string          `json:"feedback_md"`
		CreatedAt    string          `json:"created_at"`
	}

	items := []WrongQuestionItem{}
	for rows.Next() {
		var it WrongQuestionItem
		var rawData string
		var isCorr sql.NullInt64
		if err := rows.Scan(
			&it.QuestionID, &it.QuizID, &it.TopicID, &it.TopicName, &it.QuestionType, &rawData,
			&it.TopicTag, &it.Difficulty, &it.UserAnswer, &isCorr, &it.Score, &it.FeedbackMD, &it.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca soal yang salah.")
			return
		}
		it.QuestionData = json.RawMessage(rawData)
		if isCorr.Valid {
			b := isCorr.Int64 == 1
			it.IsCorrect = &b
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{"questions": items})
}

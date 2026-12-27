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

type BossFightHandler struct {
	DB          *sql.DB
	GetProvider ProviderFactory
}

type examSessionConfig struct {
	Preset       string   `json:"preset"`
	TopicID      int64    `json:"topic_id,omitempty"`
	UnitID       int64    `json:"unit_id,omitempty"`
	Count        int      `json:"count"`
	IncludeEssay bool     `json:"include_essay"`
	FocusTag     string   `json:"focus_tag,omitempty"`
	PromptVer    string   `json:"prompt_version"`
	QuizID       int64    `json:"quiz_id"`
	Streak       int      `json:"streak"`
	HealsUsed    int      `json:"heals_used"`
	WeakTags     []string `json:"weak_tags,omitempty"`
}

type sanitizedQuestion struct {
	ID         int64    `json:"id"`
	QuizID     int64    `json:"quiz_id"`
	Type       string   `json:"type"`
	QuestionMD string   `json:"question_md"`
	Options    []string `json:"options,omitempty"`
	TopicTag   string   `json:"topic_tag"`
	Difficulty string   `json:"difficulty"`
	Weight     int      `json:"weight"`
	Position   int      `json:"position"`
	CalcNotice string   `json:"calc_notice,omitempty"`
}

func sanitizeQuestionForClient(id, quizID int64, q ai.GeneratedQuestion, pos int) sanitizedQuestion {
	sq := sanitizedQuestion{
		ID:         id,
		QuizID:     quizID,
		Type:       q.Type,
		QuestionMD: q.QuestionMD,
		TopicTag:   q.TopicTag,
		Difficulty: q.Difficulty,
		Weight:     service.QuestionWeight(q.Difficulty),
		Position:   pos,
	}
	if q.Type == "mcq" {
		sq.Options = q.Options
	}
	if q.Type == "calc" {
		sq.CalcNotice = "Dibuat AI, periksa ulang perhitungannya."
	}
	return sq
}

func (h *BossFightHandler) StartExam(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	courseID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID mata kuliah tidak valid.")
		return
	}

	var req struct {
		Preset       string `json:"preset"`
		TopicID      int64  `json:"topic_id"`
		UnitID       int64  `json:"unit_id"`
		Count        int    `json:"count"`
		IncludeEssay bool   `json:"include_essay"`
		FocusTag     string `json:"focus_tag"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format permintaan Boss Fight tidak valid.")
		return
	}

	preset := strings.ToLower(strings.TrimSpace(req.Preset))
	if preset == "" {
		preset = "recall"
	}
	if preset != "recall" && preset != "h3" {
		writeError(w, http.StatusBadRequest, "invalid_preset", "Preset harus recall atau h3.")
		return
	}

	count := req.Count
	if count == 0 {
		if preset == "h3" {
			count = 12
		} else {
			count = 5
		}
	}
	if count < 1 || count > 20 {
		writeError(w, http.StatusBadRequest, "invalid_count", "Jumlah soal harus antara 1 sampai 20.")
		return
	}

	var courseName, bossTheme string
	err := h.DB.QueryRow(
		`SELECT name, boss_theme FROM courses WHERE id = ? AND user_id = ?`,
		courseID, user.ID,
	).Scan(&courseName, &bossTheme)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Mata kuliah tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat mata kuliah.")
		return
	}

	// Load summaries ONLY (never raw material text).
	var sumRows *sql.Rows
	if preset == "recall" {
		if req.TopicID <= 0 && req.UnitID <= 0 {
			writeError(w, http.StatusBadRequest, "missing_scope", "Preset recall memerlukan topic_id atau unit_id.")
			return
		}
		if req.TopicID > 0 {
			var exists int
			if err := h.DB.QueryRow(`
				SELECT 1 FROM topics t
				JOIN units u ON u.id = t.unit_id
				WHERE t.id = ? AND u.course_id = ?
			`, req.TopicID, courseID).Scan(&exists); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_topic", "Topik tidak ditemukan di mata kuliah ini.")
				return
			}
			sumRows, err = h.DB.Query(`
				SELECT s.content_json
				FROM summaries s
				JOIN materials m ON m.id = s.material_id
				WHERE m.topic_id = ?
				ORDER BY s.id DESC
			`, req.TopicID)
		} else {
			var exists int
			if err := h.DB.QueryRow(`SELECT 1 FROM units WHERE id = ? AND course_id = ?`, req.UnitID, courseID).Scan(&exists); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_unit", "Unit tidak ditemukan di mata kuliah ini.")
				return
			}
			sumRows, err = h.DB.Query(`
				SELECT s.content_json
				FROM summaries s
				JOIN materials m ON m.id = s.material_id
				JOIN topics t ON t.id = m.topic_id
				WHERE t.unit_id = ?
				ORDER BY s.id DESC
			`, req.UnitID)
		}
	} else {
		sumRows, err = h.DB.Query(`
			SELECT s.content_json
			FROM summaries s
			JOIN materials m ON m.id = s.material_id
			JOIN topics t ON t.id = m.topic_id
			JOIN units u ON u.id = t.unit_id
			WHERE u.course_id = ?
			ORDER BY s.id DESC
		`, courseID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat ringkasan materi.")
		return
	}
	var summaries []string
	for sumRows.Next() {
		var cj string
		if scanErr := sumRows.Scan(&cj); scanErr == nil && strings.TrimSpace(cj) != "" {
			summaries = append(summaries, cj)
		}
	}
	_ = sumRows.Close()

	if len(summaries) == 0 {
		writeError(w, http.StatusBadRequest, "no_summary", "Belum ada ringkasan materi pada cakupan ini. Buat ringkasan di tab Ringkasan topik terlebih dahulu.")
		return
	}

	// Collect weak topic_tags from attempts in this course.
	weakTags := []string{}
	seenTags := map[string]bool{}
	if tag := strings.TrimSpace(req.FocusTag); tag != "" {
		weakTags = append(weakTags, tag)
		seenTags[strings.ToLower(tag)] = true
	}
	if preset == "h3" || len(weakTags) == 0 {
		wRows, wErr := h.DB.Query(`
			SELECT qs.topic_tag, COUNT(a.id) AS wrong_cnt
			FROM attempts a
			JOIN questions qs ON qs.id = a.question_id
			JOIN quizzes qz ON qz.id = qs.quiz_id
			LEFT JOIN topics t ON t.id = qz.topic_id
			LEFT JOIN units u ON u.id = t.unit_id
			WHERE COALESCE(qz.course_id, u.course_id) = ?
			  AND qs.reported_at IS NULL
			  AND qs.topic_tag != ''
			  AND (a.is_correct = 0 OR a.score < 60)
			GROUP BY qs.topic_tag
			ORDER BY wrong_cnt DESC, qs.topic_tag ASC
			LIMIT 5
		`, courseID)
		if wErr == nil {
			for wRows.Next() {
				var tag string
				var cnt int
				if wRows.Scan(&tag, &cnt) == nil && tag != "" && !seenTags[strings.ToLower(tag)] {
					weakTags = append(weakTags, tag)
					seenTags[strings.ToLower(tag)] = true
				}
			}
			_ = wRows.Close()
		}
	}

	// Collect up to 3 old questions as mutation patterns.
	sampleQuestions := []string{}
	qRows, qErr := h.DB.Query(`
		SELECT qs.data_json
		FROM questions qs
		JOIN quizzes qz ON qz.id = qs.quiz_id
		LEFT JOIN topics t ON t.id = qz.topic_id
		LEFT JOIN units u ON u.id = t.unit_id
		WHERE COALESCE(qz.course_id, u.course_id) = ? AND qs.reported_at IS NULL
		ORDER BY qs.id DESC
		LIMIT 3
	`, courseID)
	if qErr == nil {
		for qRows.Next() {
			var dj string
			if qRows.Scan(&dj) == nil && dj != "" {
				sampleQuestions = append(sampleQuestions, dj)
			}
		}
		_ = qRows.Close()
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

	sysPrompt, userPrompt := ai.BuildBossFightPrompts(
		courseName, preset, count, req.IncludeEssay, summaries, weakTags, sampleQuestions,
	)
	rawJSON, usage, err := provider.GenerateJSON(r.Context(), sysPrompt, userPrompt, ai.ValidateQuizJSON)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Gagal membuat soal Boss Fight: "+err.Error())
		return
	}
	_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "boss_fight", usage.TokensIn, usage.TokensOut)

	var generated ai.GeneratedQuiz
	if err := json.Unmarshal(rawJSON, &generated); err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Format soal dari AI tidak dapat dibaca.")
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memulai penyimpanan sesi.")
		return
	}

	quizCfgBytes, _ := json.Marshal(map[string]any{
		"preset":         preset,
		"topic_id":       req.TopicID,
		"unit_id":        req.UnitID,
		"count":          count,
		"include_essay":  req.IncludeEssay,
		"prompt_version": ai.BossPromptVersion,
	})
	qRes, err := tx.Exec(
		`INSERT INTO quizzes (topic_id, material_id, course_id, source, config_json) VALUES (NULL, NULL, ?, 'boss_fight', ?)`,
		courseID, string(quizCfgBytes),
	)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan kuis Boss Fight.")
		return
	}
	quizID, _ := qRes.LastInsertId()

	sanitized := make([]sanitizedQuestion, 0, len(generated.Questions))
	questionIDs := make([]int64, 0, len(generated.Questions))
	difficulties := make([]string, 0, len(generated.Questions))

	for idx, item := range generated.Questions {
		if !req.IncludeEssay && item.Type == "essay" {
			continue
		}
		if strings.TrimSpace(item.Difficulty) == "" {
			item.Difficulty = "sedang"
		}
		dataBytes, _ := json.Marshal(item)
		res, err := tx.Exec(`
			INSERT INTO questions (quiz_id, type, data_json, topic_tag, difficulty, position)
			VALUES (?, ?, ?, ?, ?, ?)
		`, quizID, item.Type, string(dataBytes), item.TopicTag, item.Difficulty, idx)
		if err != nil {
			_ = tx.Rollback()
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan soal Boss Fight.")
			return
		}
		qID, _ := res.LastInsertId()
		questionIDs = append(questionIDs, qID)
		difficulties = append(difficulties, item.Difficulty)
		sanitized = append(sanitized, sanitizeQuestionForClient(qID, quizID, item, idx))
	}

	if len(questionIDs) == 0 {
		_ = tx.Rollback()
		writeError(w, http.StatusBadGateway, "ai_error", "AI tidak menghasilkan soal yang sesuai tipe yang diminta.")
		return
	}

	bossHPMax := service.ComputeBossHPMax(difficulties)
	sessCfg := examSessionConfig{
		Preset:       preset,
		TopicID:      req.TopicID,
		UnitID:       req.UnitID,
		Count:        count,
		IncludeEssay: req.IncludeEssay,
		FocusTag:     strings.TrimSpace(req.FocusTag),
		PromptVer:    ai.BossPromptVersion,
		QuizID:       quizID,
		Streak:       0,
		HealsUsed:    0,
		WeakTags:     weakTags,
	}
	sessCfgBytes, _ := json.Marshal(sessCfg)
	qIDsBytes, _ := json.Marshal(questionIDs)

	sRes, err := tx.Exec(`
		INSERT INTO exam_sessions (user_id, course_id, preset, config_json, question_ids_json, score, player_hp, boss_hp_max, boss_hp)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?)
	`, user.ID, courseID, preset, string(sessCfgBytes), string(qIDsBytes), service.DefaultPlayerHP, bossHPMax, bossHPMax)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat sesi Boss Fight.")
		return
	}
	sessionID, _ := sRes.LastInsertId()

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan pembuatan sesi Boss Fight.")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"session": map[string]any{
			"id":          sessionID,
			"course_id":   courseID,
			"course_name": courseName,
			"boss_theme":  bossTheme,
			"preset":      preset,
			"player_hp":   service.DefaultPlayerHP,
			"boss_hp_max": bossHPMax,
			"boss_hp":     bossHPMax,
			"streak":      0,
			"status":      "active",
		},
		"questions": sanitized,
	})
}

func (h *BossFightHandler) SubmitExamAnswer(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	sessionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID sesi tidak valid.")
		return
	}

	var req struct {
		QuestionID    int64  `json:"question_id"`
		SelectedIndex *int   `json:"selected_index"`
		Answer        string `json:"answer"`
		Steps         string `json:"steps"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format jawaban tidak valid.")
		return
	}
	if req.QuestionID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_question", "question_id wajib diisi.")
		return
	}

	var courseID int64
	var cfgRaw, qIDsRaw string
	var playerHP, bossHPMax, bossHP int
	var finishedAt sql.NullString
	err := h.DB.QueryRow(`
		SELECT course_id, config_json, question_ids_json, player_hp, boss_hp_max, boss_hp, finished_at
		FROM exam_sessions
		WHERE id = ? AND user_id = ?
	`, sessionID, user.ID).Scan(&courseID, &cfgRaw, &qIDsRaw, &playerHP, &bossHPMax, &bossHP, &finishedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Sesi Boss Fight tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat sesi Boss Fight.")
		return
	}
	if finishedAt.Valid {
		writeError(w, http.StatusBadRequest, "session_finished", "Sesi Boss Fight sudah selesai.")
		return
	}
	if playerHP <= 0 {
		writeError(w, http.StatusBadRequest, "boss_mundur", "HP pemain habis. Pilih Lanjut atau Selesai.")
		return
	}
	if bossHP <= 0 {
		writeError(w, http.StatusBadRequest, "boss_defeated", "Boss sudah dikalahkan.")
		return
	}

	var qIDs []int64
	_ = json.Unmarshal([]byte(qIDsRaw), &qIDs)
	belongs := false
	for _, id := range qIDs {
		if id == req.QuestionID {
			belongs = true
			break
		}
	}
	if !belongs {
		writeError(w, http.StatusBadRequest, "invalid_question", "Soal tidak termasuk dalam sesi ini.")
		return
	}

	var qType, dataJSON, difficulty string
	var reportedAt sql.NullString
	err = h.DB.QueryRow(`
		SELECT type, data_json, difficulty, reported_at
		FROM questions
		WHERE id = ?
	`, req.QuestionID).Scan(&qType, &dataJSON, &difficulty, &reportedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Soal tidak ditemukan.")
		return
	}
	if reportedAt.Valid {
		writeError(w, http.StatusBadRequest, "question_reported", "Soal ini sudah dilaporkan salah.")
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
		pass := score >= service.EssayPassScore
		isCorrect = &pass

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
		INSERT INTO attempts (question_id, user_answer, is_correct, score, feedback_md, exam_session_id)
		VALUES (?, ?, ?, ?, ?, ?)
	`, req.QuestionID, userAnswerStored, isCorrectSQL, score, feedbackMD, sessionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan jawaban.")
		return
	}
	attemptID, _ := res.LastInsertId()

	var cfg examSessionConfig
	_ = json.Unmarshal([]byte(cfgRaw), &cfg)

	hit := service.IsAnswerCorrect(qType, isCorrect, score)
	damage := 0
	isCrit := false
	attackType := ""

	if hit {
		cfg.Streak++
		damage, isCrit, attackType = service.CalculateDamage(difficulty, cfg.Streak)
		bossHP -= damage
		if bossHP < 0 {
			bossHP = 0
		}
	} else {
		cfg.Streak = 0
		playerHP -= service.WrongAnswerDmg
		if playerHP < 0 {
			playerHP = 0
		}
	}

	updatedCfgBytes, _ := json.Marshal(cfg)
	if _, err := h.DB.Exec(`
		UPDATE exam_sessions SET player_hp = ?, boss_hp = ?, config_json = ? WHERE id = ?
	`, playerHP, bossHP, string(updatedCfgBytes), sessionID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui status pertarungan.")
		return
	}

	// Check if all active questions have been answered.
	var answeredActiveCount, totalActiveCount int
	_ = h.DB.QueryRow(`
		SELECT COUNT(DISTINCT qs.id)
		FROM questions qs
		JOIN attempts a ON a.question_id = qs.id AND a.exam_session_id = ?
		WHERE qs.quiz_id = ? AND qs.reported_at IS NULL
	`, sessionID, cfg.QuizID).Scan(&answeredActiveCount)
	_ = h.DB.QueryRow(`
		SELECT COUNT(1) FROM questions WHERE quiz_id = ? AND reported_at IS NULL
	`, cfg.QuizID).Scan(&totalActiveCount)

	status := "active"
	if bossHP <= 0 {
		status = "boss_defeated"
	} else if playerHP <= 0 {
		status = "boss_mundur"
	} else if totalActiveCount > 0 && answeredActiveCount >= totalActiveCount {
		status = "questions_completed"
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"attempt": map[string]any{
			"id":          attemptID,
			"question_id": req.QuestionID,
			"user_answer": userAnswerStored,
			"is_correct":  hit,
			"score":       score,
			"feedback_md": feedbackMD,
		},
		"missing_points": missingPoints,
		"explanation_md": q.ExplanationMD,
		"correct_index":  q.CorrectIndex,
		"final_answer":   q.FinalAnswer,
		"model_answer":   q.ModelAnswerMD,
		"combat": map[string]any{
			"hit":         hit,
			"damage":      damage,
			"is_crit":     isCrit,
			"attack_type": attackType,
			"streak":      cfg.Streak,
			"player_hp":   playerHP,
			"boss_hp":     bossHP,
			"boss_hp_max": bossHPMax,
			"status":      status,
		},
	})
}

func (h *BossFightHandler) ContinueExam(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	sessionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID sesi tidak valid.")
		return
	}

	var cfgRaw string
	var playerHP int
	var finishedAt sql.NullString
	err := h.DB.QueryRow(`
		SELECT config_json, player_hp, finished_at
		FROM exam_sessions
		WHERE id = ? AND user_id = ?
	`, sessionID, user.ID).Scan(&cfgRaw, &playerHP, &finishedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Sesi Boss Fight tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat sesi.")
		return
	}
	if finishedAt.Valid {
		writeError(w, http.StatusBadRequest, "session_finished", "Sesi sudah selesai.")
		return
	}
	if playerHP > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"player_hp": playerHP, "status": "active"})
		return
	}

	var cfg examSessionConfig
	_ = json.Unmarshal([]byte(cfgRaw), &cfg)
	cfg.HealsUsed++
	updatedCfg, _ := json.Marshal(cfg)

	if _, err := h.DB.Exec(`
		UPDATE exam_sessions SET player_hp = ?, config_json = ? WHERE id = ?
	`, service.ContinueHealHP, string(updatedCfg), sessionID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memulihkan HP pemain.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"player_hp": service.ContinueHealHP,
		"status":    "active",
	})
}

func (h *BossFightHandler) SubmitExam(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	sessionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID sesi tidak valid.")
		return
	}

	var courseID int64
	var cfgRaw string
	err := h.DB.QueryRow(`
		SELECT course_id, config_json
		FROM exam_sessions
		WHERE id = ? AND user_id = ?
	`, sessionID, user.ID).Scan(&courseID, &cfgRaw)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Sesi Boss Fight tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat sesi.")
		return
	}

	var cfg examSessionConfig
	_ = json.Unmarshal([]byte(cfgRaw), &cfg)

	state, totalActive, err := h.recomputeSession(sessionID, cfg.QuizID, cfg.HealsUsed)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghitung skor akhir.")
		return
	}

	cfg.Streak = state.Streak
	updatedCfg, _ := json.Marshal(cfg)

	if _, err := h.DB.Exec(`
		UPDATE exam_sessions
		SET score = ?, player_hp = ?, boss_hp_max = ?, boss_hp = ?, config_json = ?,
		    finished_at = COALESCE(finished_at, CURRENT_TIMESTAMP)
		WHERE id = ?
	`, state.Score, state.PlayerHP, state.BossHPMax, state.BossHP, string(updatedCfg), sessionID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menutup sesi Boss Fight.")
		return
	}

	xpAmount := service.CalculateBossFightXP(state.CorrectCount, state.BossHP)
	if _, err := h.DB.Exec(`
		INSERT OR IGNORE INTO xp_events (user_id, course_id, source, ref_id, amount)
		VALUES (?, ?, 'boss_fight', ?, ?)
	`, user.ID, courseID, sessionID, xpAmount); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal mencatat XP sesi.")
		return
	}

	// Collect wrong topic_tags ("Jurus Boss yang paling sering masuk") & wrong question IDs.
	type weakTagCount struct {
		TopicTag   string `json:"topic_tag"`
		WrongCount int    `json:"wrong_count"`
	}
	weakTags := []weakTagCount{}
	wRows, wErr := h.DB.Query(`
		SELECT qs.topic_tag, COUNT(a.id) AS wrong_cnt
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		WHERE a.exam_session_id = ?
		  AND qs.reported_at IS NULL
		  AND qs.topic_tag != ''
		  AND (a.is_correct = 0 OR a.score < 60)
		GROUP BY qs.topic_tag
		ORDER BY wrong_cnt DESC, qs.topic_tag ASC
	`, sessionID)
	if wErr == nil {
		for wRows.Next() {
			var wt weakTagCount
			if wRows.Scan(&wt.TopicTag, &wt.WrongCount) == nil {
				weakTags = append(weakTags, wt)
			}
		}
		_ = wRows.Close()
	}

	wrongQIDs := []int64{}
	qRows, qErr := h.DB.Query(`
		SELECT DISTINCT qs.id
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		WHERE a.exam_session_id = ?
		  AND qs.reported_at IS NULL
		  AND (a.is_correct = 0 OR a.score < 60)
		ORDER BY qs.position ASC
	`, sessionID)
	if qErr == nil {
		for qRows.Next() {
			var id int64
			if qRows.Scan(&id) == nil {
				wrongQIDs = append(wrongQIDs, id)
			}
		}
		_ = qRows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"session_id":         sessionID,
		"score":              state.Score,
		"boss_hp":            state.BossHP,
		"boss_hp_max":        state.BossHPMax,
		"player_hp":          state.PlayerHP,
		"boss_defeated":      state.BossHP <= 0,
		"correct_count":      state.CorrectCount,
		"total_questions":    totalActive,
		"xp_earned":          xpAmount,
		"weak_tags":          weakTags,
		"wrong_question_ids": wrongQIDs,
	})
}

func (h *BossFightHandler) recomputeSession(sessionID, quizID int64, healsUsed int) (service.CombatState, int, error) {
	qRows, err := h.DB.Query(`
		SELECT difficulty
		FROM questions
		WHERE quiz_id = ? AND reported_at IS NULL
		ORDER BY position ASC, id ASC
	`, quizID)
	if err != nil {
		return service.CombatState{}, 0, err
	}
	var activeDiffs []string
	for qRows.Next() {
		var d string
		if qRows.Scan(&d) == nil {
			activeDiffs = append(activeDiffs, d)
		}
	}
	_ = qRows.Close()

	aRows, err := h.DB.Query(`
		SELECT qs.type, qs.difficulty, a.is_correct, a.score
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		WHERE a.exam_session_id = ? AND qs.reported_at IS NULL
		ORDER BY a.id ASC
	`, sessionID)
	if err != nil {
		return service.CombatState{}, 0, err
	}
	var steps []service.CombatStepInput
	for aRows.Next() {
		var qType, diff string
		var isCorr sql.NullInt64
		var sc float64
		if aRows.Scan(&qType, &diff, &isCorr, &sc) == nil {
			var corrPtr *bool
			if isCorr.Valid {
				b := isCorr.Int64 == 1
				corrPtr = &b
			}
			steps = append(steps, service.CombatStepInput{
				Difficulty: diff,
				Correct:    service.IsAnswerCorrect(qType, corrPtr, sc),
				Score:      sc,
			})
		}
	}
	_ = aRows.Close()

	state := service.RecomputeCombatState(activeDiffs, steps, healsUsed)
	return state, len(activeDiffs), nil
}

func (h *BossFightHandler) ReportQuestion(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	questionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID soal tidak valid.")
		return
	}

	var quizID int64
	err := h.DB.QueryRow(`
		SELECT qs.quiz_id
		FROM questions qs
		JOIN quizzes qz ON qz.id = qs.quiz_id
		LEFT JOIN topics t ON t.id = qz.topic_id
		LEFT JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = COALESCE(qz.course_id, u.course_id)
		WHERE qs.id = ? AND c.user_id = ?
	`, questionID, user.ID).Scan(&quizID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Soal tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa soal.")
		return
	}

	if _, err := h.DB.Exec(`
		UPDATE questions SET reported_at = COALESCE(reported_at, CURRENT_TIMESTAMP) WHERE id = ?
	`, questionID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal melaporkan soal.")
		return
	}

	// If this question belongs to an exam_session, recompute HP & score.
	var sessionID int64
	var cfgRaw string
	err = h.DB.QueryRow(`
		SELECT id, config_json
		FROM exam_sessions
		WHERE user_id = ? AND (
			question_ids_json LIKE '%,' || ? || ',%' OR
			question_ids_json LIKE '[' || ? || ',%' OR
			question_ids_json LIKE '%,' || ? || ']' OR
			question_ids_json = '[' || ? || ']'
		)
		ORDER BY id DESC
		LIMIT 1
	`, user.ID, questionID, questionID, questionID, questionID).Scan(&sessionID, &cfgRaw)

	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "question_id": questionID})
		return
	}

	var cfg examSessionConfig
	_ = json.Unmarshal([]byte(cfgRaw), &cfg)
	state, totalActive, rErr := h.recomputeSession(sessionID, quizID, cfg.HealsUsed)
	if rErr != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghitung ulang status sesi.")
		return
	}
	cfg.Streak = state.Streak
	updatedCfg, _ := json.Marshal(cfg)

	_, _ = h.DB.Exec(`
		UPDATE exam_sessions
		SET score = ?, player_hp = ?, boss_hp_max = ?, boss_hp = ?, config_json = ?
		WHERE id = ?
	`, state.Score, state.PlayerHP, state.BossHPMax, state.BossHP, string(updatedCfg), sessionID)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"question_id": questionID,
		"session_id":  sessionID,
		"combat": map[string]any{
			"score":           state.Score,
			"player_hp":       state.PlayerHP,
			"boss_hp":         state.BossHP,
			"boss_hp_max":     state.BossHPMax,
			"streak":          state.Streak,
			"total_questions": totalActive,
		},
	})
}

func (h *BossFightHandler) GeneratePostMortem(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	sessionID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID sesi tidak valid.")
		return
	}

	var courseName, preset, existingPM string
	err := h.DB.QueryRow(`
		SELECT c.name, es.preset, es.postmortem_md
		FROM exam_sessions es
		JOIN courses c ON c.id = es.course_id
		WHERE es.id = ? AND es.user_id = ?
	`, sessionID, user.ID).Scan(&courseName, &preset, &existingPM)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Sesi Boss Fight tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat sesi.")
		return
	}

	if strings.TrimSpace(existingPM) != "" {
		writeJSON(w, http.StatusOK, map[string]any{"postmortem_md": existingPM})
		return
	}

	rows, err := h.DB.Query(`
		SELECT qs.topic_tag, qs.data_json, a.user_answer
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		WHERE a.exam_session_id = ?
		  AND qs.reported_at IS NULL
		  AND (a.is_correct = 0 OR a.score < 60)
		ORDER BY a.id ASC
	`, sessionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat daftar kesalahan.")
		return
	}
	var wrongItems []ai.PostMortemWrongItem
	for rows.Next() {
		var tag, dj, ans string
		if rows.Scan(&tag, &dj, &ans) == nil {
			var q ai.GeneratedQuestion
			_ = json.Unmarshal([]byte(dj), &q)
			wrongItems = append(wrongItems, ai.PostMortemWrongItem{
				TopicTag:   tag,
				QuestionMD: q.QuestionMD,
				UserAnswer: ans,
			})
		}
	}
	_ = rows.Close()

	if len(wrongItems) == 0 {
		msg := "Semua soal pada sesi ini dijawab dengan benar. Pertahankan pemahaman Anda dan lanjutkan ke topik berikutnya."
		_, _ = h.DB.Exec(`UPDATE exam_sessions SET postmortem_md = ? WHERE id = ?`, msg, sessionID)
		writeJSON(w, http.StatusOK, map[string]any{"postmortem_md": msg})
		return
	}

	allowed, _, _, err := service.CheckDailyLimit(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa batas harian AI.")
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis.")
		return
	}

	settings, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
		return
	}
	provider := h.GetProvider(settings.Provider)

	sysP, usrP := ai.BuildPostMortemPrompts(courseName, preset, wrongItems)
	text, usage, err := provider.GenerateText(r.Context(), sysP, usrP)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Gagal membuat evaluasi belajar: "+err.Error())
		return
	}
	_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "postmortem", usage.TokensIn, usage.TokensOut)

	text = strings.TrimSpace(text)
	_, _ = h.DB.Exec(`UPDATE exam_sessions SET postmortem_md = ? WHERE id = ?`, text, sessionID)
	writeJSON(w, http.StatusOK, map[string]any{"postmortem_md": text})
}

func (h *BossFightHandler) GetXPSummary(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	rows, err := h.DB.Query(`
		SELECT c.id, c.name, c.color, COALESCE(SUM(x.amount), 0) AS total_xp
		FROM courses c
		LEFT JOIN xp_events x ON x.course_id = c.id AND x.user_id = ?
		WHERE c.user_id = ?
		GROUP BY c.id
		ORDER BY c.position ASC, c.id ASC
	`, user.ID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat ringkasan XP.")
		return
	}
	defer rows.Close()

	type courseXP struct {
		CourseID   int64             `json:"course_id"`
		CourseName string            `json:"course_name"`
		Color      string            `json:"color"`
		Level      service.LevelInfo `json:"level"`
	}

	courses := []courseXP{}
	totalXP := 0
	for rows.Next() {
		var id int64
		var name, color string
		var xp int
		if err := rows.Scan(&id, &name, &color, &xp); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca data XP.")
			return
		}
		totalXP += xp
		courses = append(courses, courseXP{
			CourseID:   id,
			CourseName: name,
			Color:      color,
			Level:      service.ComputeLevel(xp),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_xp": totalXP,
		"courses":  courses,
	})
}

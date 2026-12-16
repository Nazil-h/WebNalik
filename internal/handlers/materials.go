package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"unicode/utf8"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/service"
)

const (
	maxUploadFileSize = 10 << 20 // 10 MB per file
	maxMaterialChars  = 60000
)

type MaterialHandler struct {
	DB          *sql.DB
	GetProvider ProviderFactory
}

type MaterialItem struct {
	ID          int64                  `json:"id"`
	TopicID     int64                  `json:"topic_id"`
	Title       string                 `json:"title"`
	SourceType  string                 `json:"source_type"`
	ContentText string                 `json:"content_text"`
	ContentHash string                 `json:"content_hash"`
	CreatedAt   string                 `json:"created_at"`
	Summary     *service.SummaryRecord `json:"summary,omitempty"`
}

func (h *MaterialHandler) GetTopicDetail(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	var t Topic
	var lastOpened sql.NullString
	var unitID, courseID int64
	var unitName, courseName, courseColor string

	err := h.DB.QueryRow(`
		SELECT t.id, t.unit_id, t.name, t.position, t.status, t.last_opened_at,
		       u.id, u.name, c.id, c.name, c.color
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE t.id = ? AND c.user_id = ?
	`, topicID, user.ID).Scan(
		&t.ID, &t.UnitID, &t.Name, &t.Position, &t.Status, &lastOpened,
		&unitID, &unitName, &courseID, &courseName, &courseColor,
	)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat detail topik.")
		return
	}
	if lastOpened.Valid {
		t.LastOpenedAt = &lastOpened.String
	}

	_, _ = h.DB.Exec(`UPDATE topics SET last_opened_at = CURRENT_TIMESTAMP WHERE id = ?`, topicID)

	rows, err := h.DB.Query(`
		SELECT m.id, m.topic_id, m.title, m.source_type, m.content_text, m.content_hash, m.created_at,
		       s.id, s.content_json, s.provider, s.prompt_version, s.created_at
		FROM materials m
		LEFT JOIN summaries s ON s.material_id = m.id AND s.prompt_version = ?
		WHERE m.topic_id = ?
		ORDER BY m.id DESC
	`, ai.SummaryPromptVersion, topicID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat materi topik.")
		return
	}
	defer rows.Close()

	materials := []MaterialItem{}
	for rows.Next() {
		var m MaterialItem
		var sumID sql.NullInt64
		var sumJSON, sumProv, sumVer, sumCreated sql.NullString

		if err := rows.Scan(
			&m.ID, &m.TopicID, &m.Title, &m.SourceType, &m.ContentText, &m.ContentHash, &m.CreatedAt,
			&sumID, &sumJSON, &sumProv, &sumVer, &sumCreated,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca data materi.")
			return
		}
		if sumID.Valid {
			m.Summary = &service.SummaryRecord{
				ID:            sumID.Int64,
				MaterialID:    m.ID,
				Content:       json.RawMessage(sumJSON.String),
				Provider:      sumProv.String,
				PromptVersion: sumVer.String,
				CreatedAt:     sumCreated.String,
				Cached:        true,
			}
		}
		materials = append(materials, m)
	}

	var latestQuiz any
	var qzID, qzMatID int64
	var qzCfg, qzCreated string
	qzErr := h.DB.QueryRow(`
		SELECT id, material_id, config_json, created_at
		FROM quizzes
		WHERE topic_id = ?
		ORDER BY id DESC
		LIMIT 1
	`, topicID).Scan(&qzID, &qzMatID, &qzCfg, &qzCreated)
	if qzErr == nil {
		qRows, qErr := h.DB.Query(`
			SELECT qs.id, qs.quiz_id, qs.type, qs.data_json, qs.topic_tag, qs.difficulty, qs.position,
			       a.id, a.user_answer, a.is_correct, a.score, a.feedback_md
			FROM questions qs
			LEFT JOIN attempts a ON a.id = (
				SELECT a2.id FROM attempts a2 WHERE a2.question_id = qs.id ORDER BY a2.id DESC LIMIT 1
			)
			WHERE qs.quiz_id = ?
			ORDER BY qs.position ASC, qs.id ASC
		`, qzID)
		if qErr == nil {
			type QuestionWithAttempt struct {
				QuestionDTO
				Attempt any `json:"attempt,omitempty"`
			}
			qList := []QuestionWithAttempt{}
			for qRows.Next() {
				var q QuestionWithAttempt
				var rawData string
				var attID sql.NullInt64
				var attAns, attFB sql.NullString
				var attCorrect sql.NullInt64
				var attScore sql.NullFloat64
				if qRows.Scan(
					&q.ID, &q.QuizID, &q.Type, &rawData, &q.TopicTag, &q.Difficulty, &q.Position,
					&attID, &attAns, &attCorrect, &attScore, &attFB,
				) == nil {
					q.Data = json.RawMessage(rawData)
					if attID.Valid {
						var isCorr *bool
						if attCorrect.Valid {
							b := attCorrect.Int64 == 1
							isCorr = &b
						}
						q.Attempt = map[string]any{
							"id":          attID.Int64,
							"question_id": q.ID,
							"user_answer": attAns.String,
							"is_correct":  isCorr,
							"score":       attScore.Float64,
							"feedback_md": attFB.String,
						}
					}
					qList = append(qList, q)
				}
			}
			_ = qRows.Close()
			latestQuiz = map[string]any{
				"quiz": map[string]any{
					"id":          qzID,
					"topic_id":    topicID,
					"material_id": qzMatID,
					"config":      json.RawMessage(qzCfg),
					"created_at":  qzCreated,
				},
				"questions": qList,
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"topic": t,
		"unit": map[string]any{
			"id":   unitID,
			"name": unitName,
		},
		"course": map[string]any{
			"id":    courseID,
			"name":  courseName,
			"color": courseColor,
		},
		"materials":   materials,
		"latest_quiz": latestQuiz,
	})
}

func (h *MaterialHandler) CreateMaterial(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	var topicStatus string
	err := h.DB.QueryRow(`
		SELECT t.status
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE t.id = ? AND c.user_id = ?
	`, topicID, user.ID).Scan(&topicStatus)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa kepemilikan topik.")
		return
	}

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		h.handleMultipartExtractOrSave(w, r, user.ID, topicID, topicStatus)
		return
	}

	var req struct {
		Title       string `json:"title"`
		SourceType  string `json:"source_type"`
		ContentText string `json:"content_text"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data materi tidak valid.")
		return
	}

	h.saveMaterial(w, topicID, topicStatus, req.Title, req.SourceType, req.ContentText)
}

func (h *MaterialHandler) handleMultipartExtractOrSave(
	w http.ResponseWriter,
	r *http.Request,
	userID, topicID int64,
	topicStatus string,
) {
	// Allow up to 32 MB total multipart payload (e.g. multiple photos up to 10 MB each).
	r.Body = http.MaxBytesReader(w, r.Body, 35<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "upload_too_large", "Ukuran unggahan terlalu besar. Maksimal 10 MB per berkas.")
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		files = r.MultipartForm.File["file"]
	}
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "missing_file", "Pilih minimal satu berkas PDF atau foto.")
		return
	}

	allowed, _, _, err := service.CheckDailyLimit(h.DB, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa batas harian AI.")
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis. Coba lagi besok.")
		return
	}

	settings, err := service.GetUserSettings(h.DB, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
		return
	}
	provider := h.GetProvider(settings.Provider)

	var extractedParts []string
	sourceType := "image"

	for _, fh := range files {
		if fh.Size > maxUploadFileSize {
			writeError(w, http.StatusBadRequest, "file_too_large", "Ukuran berkas melebihi 10 MB. Pecah materi per bab terlebih dahulu.")
			return
		}
		data, mimeType, err := readAndValidateUpload(fh)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_file", err.Error())
			return
		}
		if mimeType == "application/pdf" {
			sourceType = "pdf"
		}

		text, usage, err := provider.ExtractFromFile(r.Context(), data, mimeType)
		if err != nil {
			if errors.Is(err, ai.ErrUnsupported) {
				writeError(w, http.StatusBadRequest, "unsupported_provider", "Provider DeepSeek tidak mendukung ekstraksi PDF atau foto. Ubah provider ke Gemini di Pengaturan.")
				return
			}
			writeError(w, http.StatusBadGateway, "ai_error", "Gagal mengekstrak berkas: "+err.Error())
			return
		}
		_ = service.RecordAIUsage(h.DB, userID, provider.Name(), "extract", usage.TokensIn, usage.TokensOut)
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			extractedParts = append(extractedParts, trimmed)
		}
	}

	combined := strings.Join(extractedParts, "\n\n")
	if utf8.RuneCountInString(combined) > maxMaterialChars {
		writeError(w, http.StatusBadRequest, "material_too_long", "Hasil ekstraksi melebihi 60.000 karakter. Pecah materi per bab.")
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = files[0].Filename
	}

	if r.FormValue("preview") == "true" || r.FormValue("action") == "extract" {
		writeJSON(w, http.StatusOK, map[string]any{
			"title":          title,
			"source_type":    sourceType,
			"extracted_text": combined,
		})
		return
	}

	h.saveMaterial(w, topicID, topicStatus, title, sourceType, combined)
}

func readAndValidateUpload(fh *multipart.FileHeader) ([]byte, string, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, "", errors.New("gagal membuka berkas unggahan")
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxUploadFileSize+1))
	if err != nil {
		return nil, "", errors.New("gagal membaca berkas unggahan")
	}
	if len(data) > maxUploadFileSize {
		return nil, "", errors.New("ukuran berkas melebihi batas 10 MB")
	}
	if len(data) == 0 {
		return nil, "", errors.New("berkas unggahan kosong")
	}

	detected := http.DetectContentType(data)
	switch detected {
	case "application/pdf", "image/jpeg", "image/png", "image/webp":
		return data, detected, nil
	default:
		return nil, "", errors.New("tipe berkas tidak didukung (hanya PDF, JPG, PNG, atau WebP)")
	}
}

func (h *MaterialHandler) saveMaterial(w http.ResponseWriter, topicID int64, topicStatus, title, sourceType, contentText string) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 160 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Judul materi wajib diisi (maksimal 160 karakter).")
		return
	}
	switch sourceType {
	case "text", "pdf", "image":
	case "":
		sourceType = "text"
	default:
		writeError(w, http.StatusBadRequest, "invalid_source_type", "Tipe sumber materi tidak valid.")
		return
	}

	trimmed := strings.TrimSpace(contentText)
	if trimmed == "" {
		writeError(w, http.StatusBadRequest, "empty_content", "Isi materi tidak boleh kosong.")
		return
	}
	if utf8.RuneCountInString(trimmed) > maxMaterialChars {
		writeError(w, http.StatusBadRequest, "material_too_long", "Isi materi melebihi batas 60.000 karakter. Pecah materi per bab.")
		return
	}

	hash := service.HashContent(trimmed)
	res, err := h.DB.Exec(`
		INSERT INTO materials (topic_id, title, source_type, content_text, content_hash)
		VALUES (?, ?, ?, ?, ?)
	`, topicID, title, sourceType, trimmed, hash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan materi.")
		return
	}
	matID, _ := res.LastInsertId()

	if topicStatus == "todo" {
		_, _ = h.DB.Exec(`UPDATE topics SET status = 'doing', last_opened_at = CURRENT_TIMESTAMP WHERE id = ?`, topicID)
	}

	var m MaterialItem
	_ = h.DB.QueryRow(`
		SELECT id, topic_id, title, source_type, content_text, content_hash, created_at
		FROM materials WHERE id = ?
	`, matID).Scan(&m.ID, &m.TopicID, &m.Title, &m.SourceType, &m.ContentText, &m.ContentHash, &m.CreatedAt)

	writeJSON(w, http.StatusCreated, map[string]any{"material": m})
}

func (h *MaterialHandler) DeleteMaterial(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	res, err := h.DB.Exec(`
		DELETE FROM materials
		WHERE id = ? AND topic_id IN (
			SELECT t.id FROM topics t
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, matID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus materi.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *MaterialHandler) GenerateSummary(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	var req struct {
		Force bool `json:"force"`
	}
	if r.Body != nil && r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
			return
		}
	}
	if r.URL.Query().Get("force") == "true" {
		req.Force = true
	}

	var title, contentText, contentHash string
	err := h.DB.QueryRow(`
		SELECT m.title, m.content_text, m.content_hash
		FROM materials m
		JOIN topics t ON t.id = m.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE m.id = ? AND c.user_id = ?
	`, matID, user.ID).Scan(&title, &contentText, &contentHash)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat materi.")
		return
	}

	settings, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
		return
	}
	provider := h.GetProvider(settings.Provider)

	rec, err := service.GetOrGenerateSummary(
		r.Context(), h.DB, provider, user.ID, matID, title, contentText, contentHash, req.Force,
	)
	if err != nil {
		if errors.Is(err, service.ErrDailyLimitReached) {
			writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis. Tombol AI dinonaktifkan sampai besok.")
			return
		}
		writeError(w, http.StatusBadGateway, "ai_error", "Gagal membuat ringkasan: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"summary": rec})
}

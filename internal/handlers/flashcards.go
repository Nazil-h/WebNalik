package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/service"
)

const flashcardTimeLayout = "2006-01-02 15:04:05"

type FlashcardHandler struct {
	DB          *sql.DB
	GetProvider ProviderFactory
}

type Flashcard struct {
	ID             int64   `json:"id"`
	TopicID        int64   `json:"topic_id"`
	TopicName      string  `json:"topic_name,omitempty"`
	UnitID         int64   `json:"unit_id,omitempty"`
	CourseID       int64   `json:"course_id,omitempty"`
	CourseName     string  `json:"course_name,omitempty"`
	Source         string  `json:"source"`
	FrontMD        string  `json:"front_md"`
	BackMD         string  `json:"back_md"`
	DedupeKey      string  `json:"dedupe_key"`
	Box            int     `json:"box"`
	DueAt          string  `json:"due_at"`
	LastReviewedAt *string `json:"last_reviewed_at"`
	CreatedAt      string  `json:"created_at"`
}

type rowScanner interface {
	Scan(dest ...any) error
}

func formatFlashcardDBTime(t time.Time) string {
	return t.UTC().Format(flashcardTimeLayout)
}

func flashcardAPITime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if t, err := time.ParseInLocation(flashcardTimeLayout, raw, time.UTC); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return raw
}

const flashcardSelectColumns = `
	f.id, f.topic_id, t.name, u.id, c.id, c.name,
	f.source, f.front_md, f.back_md, f.dedupe_key, f.box,
	f.due_at, f.last_reviewed_at, f.created_at`

func scanFlashcard(sc rowScanner) (Flashcard, error) {
	var fc Flashcard
	var dueAt, createdAt string
	var lastReviewed sql.NullString
	if err := sc.Scan(
		&fc.ID, &fc.TopicID, &fc.TopicName, &fc.UnitID, &fc.CourseID, &fc.CourseName,
		&fc.Source, &fc.FrontMD, &fc.BackMD, &fc.DedupeKey, &fc.Box,
		&dueAt, &lastReviewed, &createdAt,
	); err != nil {
		return Flashcard{}, err
	}
	fc.DueAt = flashcardAPITime(dueAt)
	fc.CreatedAt = flashcardAPITime(createdAt)
	if lastReviewed.Valid {
		v := flashcardAPITime(lastReviewed.String)
		fc.LastReviewedAt = &v
	}
	return fc, nil
}

func (h *FlashcardHandler) checkTopicOwnership(userID, topicID int64) (string, error) {
	var topicName string
	err := h.DB.QueryRow(`
		SELECT t.name
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE t.id = ? AND c.user_id = ?
	`, topicID, userID).Scan(&topicName)
	return topicName, err
}

func (h *FlashcardHandler) getOwnedFlashcard(userID, cardID int64) (Flashcard, error) {
	row := h.DB.QueryRow(`
		SELECT `+flashcardSelectColumns+`
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.id = ? AND c.user_id = ?
	`, cardID, userID)
	return scanFlashcard(row)
}

func validateFlashcardFields(front, back string) (string, string, string) {
	front = strings.TrimSpace(front)
	back = strings.TrimSpace(back)
	if front == "" || back == "" {
		return "", "", "Sisi depan dan belakang kartu wajib diisi."
	}
	if utf8.RuneCountInString(front) > 5000 || utf8.RuneCountInString(back) > 10000 {
		return "", "", "Isi kartu terlalu panjang."
	}
	return front, back, ""
}

type generatedCard struct {
	Source  string
	FrontMD string
	BackMD  string
}

type generationRequest struct {
	Mode   string   `json:"mode"`
	Source string   `json:"source"`
	Types  []string `json:"types"`
}

func parseGenerationRequest(r *http.Request) (generationRequest, bool, bool, error) {
	var req generationRequest
	if r.Body != nil {
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return req, false, false, err
		}
	}

	includeFormula := false
	includeTerms := false
	addSource := func(value string) error {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "summary_formula", "formula", "rumus":
			includeFormula = true
			return nil
		case "ai_term", "terms", "term", "istilah":
			includeTerms = true
			return nil
		case "all":
			includeFormula = true
			includeTerms = true
			return nil
		default:
			return errors.New("mode tidak dikenal")
		}
	}

	for _, t := range req.Types {
		if err := addSource(t); err != nil {
			return req, false, false, err
		}
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = strings.TrimSpace(req.Source)
	}
	if mode != "" {
		if err := addSource(mode); err != nil {
			return req, false, false, err
		}
	}
	if len(req.Types) == 0 && mode == "" && !includeFormula && !includeTerms {
		includeFormula = true
		includeTerms = true
	}
	return req, includeFormula, includeTerms, nil
}

func stripLatexDelimiters(latex string) string {
	s := strings.TrimSpace(latex)
	if len(s) >= 4 && strings.HasPrefix(s, "$$") && strings.HasSuffix(s, "$$") {
		s = strings.TrimSpace(s[2 : len(s)-2])
	} else if len(s) >= 2 && strings.HasPrefix(s, "$") && strings.HasSuffix(s, "$") {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func buildFormulaCards(summaryJSON string) ([]generatedCard, error) {
	var content ai.SummaryContent
	if err := json.Unmarshal([]byte(summaryJSON), &content); err != nil {
		return nil, err
	}
	cards := make([]generatedCard, 0, len(content.Formulas))
	for _, f := range content.Formulas {
		name := strings.TrimSpace(f.Name)
		latex := stripLatexDelimiters(f.Latex)
		if name == "" || latex == "" {
			continue
		}
		front := "Rumus: " + name
		var back strings.Builder
		back.WriteString("$$\n")
		back.WriteString(latex)
		back.WriteString("\n$$")
		if symbols := strings.TrimSpace(f.Symbols); symbols != "" {
			back.WriteString("\n\n**Arti simbol:**\n\n")
			back.WriteString(symbols)
		}
		cards = append(cards, generatedCard{
			Source:  "summary_formula",
			FrontMD: front,
			BackMD:  back.String(),
		})
	}
	return cards, nil
}

// GenerateFlashcards creates formula cards locally from the latest summary and/or
// term cards with one AI call from the latest material in the topic.
func (h *FlashcardHandler) GenerateFlashcards(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}
	topicName, err := h.checkTopicOwnership(user.ID, topicID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa topik.")
		return
	}

	_, includeFormula, includeTerms, err := parseGenerationRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format permintaan pembuatan flashcard tidak valid.")
		return
	}

	var candidates []generatedCard

	// Formula cards never touch the AI provider or daily AI limit.
	if includeFormula {
		var summaryJSON string
		err := h.DB.QueryRow(`
			SELECT s.content_json
			FROM summaries s
			JOIN materials m ON m.id = s.material_id
			JOIN topics t ON t.id = m.topic_id
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE m.topic_id = ? AND c.user_id = ?
			ORDER BY s.created_at DESC, s.id DESC
			LIMIT 1
		`, topicID, user.ID).Scan(&summaryJSON)
		if err != nil && err != sql.ErrNoRows {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat ringkasan topik.")
			return
		}
		if err == nil {
			formulaCards, parseErr := buildFormulaCards(summaryJSON)
			if parseErr != nil {
				writeError(w, http.StatusInternalServerError, "server_error", "Format ringkasan topik tidak dapat dibaca.")
				return
			}
			candidates = append(candidates, formulaCards...)
		}
	}

	if includeTerms {
		matRows, err := h.DB.Query(`
			SELECT m.title, m.content_text
			FROM materials m
			JOIN topics t ON t.id = m.topic_id
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE m.topic_id = ? AND c.user_id = ?
			ORDER BY m.id ASC
		`, topicID, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat materi topik.")
			return
		}
		var materialText strings.Builder
		for matRows.Next() {
			var title, contentText string
			if err := matRows.Scan(&title, &contentText); err != nil {
				_ = matRows.Close()
				writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca materi topik.")
				return
			}
			if materialText.Len() > 0 {
				materialText.WriteString("\n\n")
			}
			materialText.WriteString("## ")
			materialText.WriteString(strings.TrimSpace(title))
			materialText.WriteString("\n\n")
			materialText.WriteString(contentText)
		}
		_ = matRows.Close()
		if strings.TrimSpace(materialText.String()) == "" {
			writeError(w, http.StatusBadRequest, "no_material", "Belum ada materi pada topik ini untuk dibuatkan kartu istilah.")
			return
		}

		allowed, _, _, err := service.CheckDailyLimit(h.DB, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa batas harian AI.")
			return
		}
		if !allowed {
			writeError(w, http.StatusTooManyRequests, "daily_limit_reached", "Batas panggilan AI harian Anda sudah habis. Coba lagi besok.")
			return
		}

		settings, err := service.GetUserSettings(h.DB, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
			return
		}
		provider := h.GetProvider(settings.Provider)
		sysPrompt, userPrompt := ai.BuildFlashcardPrompts(topicName, materialText.String())
		rawJSON, usage, err := provider.GenerateJSON(r.Context(), sysPrompt, userPrompt, ai.ValidateFlashcardsJSON)
		if err != nil {
			writeError(w, http.StatusBadGateway, "ai_error", "Gagal membuat kartu istilah: "+err.Error())
			return
		}
		_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "flashcard", usage.TokensIn, usage.TokensOut)

		var generated ai.GeneratedFlashcards
		if err := json.Unmarshal(rawJSON, &generated); err != nil {
			writeError(w, http.StatusBadGateway, "ai_error", "Format kartu dari AI tidak dapat dibaca.")
			return
		}
		for _, card := range generated.Cards {
			front := strings.TrimSpace(card.FrontMD)
			back := strings.TrimSpace(card.BackMD)
			if front == "" || back == "" {
				continue
			}
			candidates = append(candidates, generatedCard{
				Source:  "ai_term",
				FrontMD: front,
				BackMD:  back,
			})
		}
	}

	nowStr := formatFlashcardDBTime(time.Now().UTC())
	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan flashcard.")
		return
	}

	existing := map[string]bool{}
	rows, err := tx.Query(`
		SELECT f.dedupe_key
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.topic_id = ? AND c.user_id = ?
	`, topicID, user.ID)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa kartu yang sudah ada.")
		return
	}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err == nil {
			existing[key] = true
		}
	}
	_ = rows.Close()

	createdTotal, skippedTotal := 0, 0
	createdBySource := map[string]int{}
	skippedBySource := map[string]int{}
	createdCards := make([]Flashcard, 0)

	for _, cand := range candidates {
		key := service.FlashcardDedupeKey(cand.FrontMD)
		if existing[key] {
			skippedTotal++
			skippedBySource[cand.Source]++
			continue
		}
		res, err := tx.Exec(`
			INSERT OR IGNORE INTO flashcards
				(topic_id, source, front_md, back_md, dedupe_key, box, due_at, created_at)
			VALUES (?, ?, ?, ?, ?, 0, ?, ?)
		`, topicID, cand.Source, cand.FrontMD, cand.BackMD, key, nowStr, nowStr)
		if err != nil {
			_ = tx.Rollback()
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan kartu.")
			return
		}
		affected, _ := res.RowsAffected()
		existing[key] = true
		if affected == 0 {
			skippedTotal++
			skippedBySource[cand.Source]++
			continue
		}
		id, _ := res.LastInsertId()
		createdTotal++
		createdBySource[cand.Source]++
		createdCards = append(createdCards, Flashcard{
			ID:        id,
			TopicID:   topicID,
			Source:    cand.Source,
			FrontMD:   cand.FrontMD,
			BackMD:    cand.BackMD,
			DedupeKey: key,
			Box:       0,
			DueAt:     flashcardAPITime(nowStr),
			CreatedAt: flashcardAPITime(nowStr),
		})
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan penyimpanan kartu.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"created":         createdTotal,
		"skipped":         skippedTotal,
		"formula_created": createdBySource["summary_formula"],
		"formula_skipped": skippedBySource["summary_formula"],
		"term_created":    createdBySource["ai_term"],
		"term_skipped":    skippedBySource["ai_term"],
		"cards":           createdCards,
	})
}

func (h *FlashcardHandler) ListTopicFlashcards(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}
	if _, err := h.checkTopicOwnership(user.ID, topicID); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa topik.")
		return
	}

	rows, err := h.DB.Query(`
		SELECT `+flashcardSelectColumns+`
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.topic_id = ? AND c.user_id = ?
		ORDER BY f.id ASC
	`, topicID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat flashcard.")
		return
	}
	defer rows.Close()

	cards := []Flashcard{}
	for rows.Next() {
		fc, err := scanFlashcard(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca flashcard.")
			return
		}
		cards = append(cards, fc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"flashcards": cards})
}

func (h *FlashcardHandler) CreateFlashcard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}
	if _, err := h.checkTopicOwnership(user.ID, topicID); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa topik.")
		return
	}

	var req struct {
		FrontMD string `json:"front_md"`
		BackMD  string `json:"back_md"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data kartu tidak valid.")
		return
	}
	front, back, msg := validateFlashcardFields(req.FrontMD, req.BackMD)
	if msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_card", msg)
		return
	}
	key := service.FlashcardDedupeKey(front)

	var exists int64
	err := h.DB.QueryRow(`
		SELECT f.id
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.topic_id = ? AND f.dedupe_key = ? AND c.user_id = ?
	`, topicID, key, user.ID).Scan(&exists)
	if err == nil {
		writeError(w, http.StatusConflict, "duplicate_flashcard", "Kartu dengan sisi depan yang sama sudah ada di topik ini.")
		return
	}
	if err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa duplikat kartu.")
		return
	}

	nowStr := formatFlashcardDBTime(time.Now().UTC())
	res, err := h.DB.Exec(`
		INSERT INTO flashcards (topic_id, source, front_md, back_md, dedupe_key, box, due_at, created_at)
		VALUES (?, 'manual', ?, ?, ?, 0, ?, ?)
	`, topicID, front, back, key, nowStr, nowStr)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "duplicate_flashcard", "Kartu dengan sisi depan yang sama sudah ada di topik ini.")
			return
		}
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan kartu.")
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{
		"flashcard": Flashcard{
			ID:        id,
			TopicID:   topicID,
			Source:    "manual",
			FrontMD:   front,
			BackMD:    back,
			DedupeKey: key,
			Box:       0,
			DueAt:     flashcardAPITime(nowStr),
			CreatedAt: flashcardAPITime(nowStr),
		},
	})
}

func (h *FlashcardHandler) UpdateFlashcard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	cardID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID kartu tidak valid.")
		return
	}
	fc, err := h.getOwnedFlashcard(user.ID, cardID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Kartu tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat kartu.")
		return
	}

	var req struct {
		FrontMD *string `json:"front_md"`
		BackMD  *string `json:"back_md"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data kartu tidak valid.")
		return
	}
	if req.FrontMD == nil && req.BackMD == nil {
		writeError(w, http.StatusBadRequest, "empty_update", "Isi minimal salah satu sisi kartu.")
		return
	}
	if req.FrontMD != nil {
		fc.FrontMD = *req.FrontMD
	}
	if req.BackMD != nil {
		fc.BackMD = *req.BackMD
	}
	front, back, msg := validateFlashcardFields(fc.FrontMD, fc.BackMD)
	if msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_card", msg)
		return
	}
	fc.FrontMD = front
	fc.BackMD = back
	fc.DedupeKey = service.FlashcardDedupeKey(front)

	var dupID int64
	err = h.DB.QueryRow(`
		SELECT f.id
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.topic_id = ? AND f.dedupe_key = ? AND f.id <> ? AND c.user_id = ?
	`, fc.TopicID, fc.DedupeKey, fc.ID, user.ID).Scan(&dupID)
	if err == nil {
		writeError(w, http.StatusConflict, "duplicate_flashcard", "Kartu dengan sisi depan yang sama sudah ada di topik ini.")
		return
	}
	if err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa duplikat kartu.")
		return
	}

	_, err = h.DB.Exec(`
		UPDATE flashcards SET front_md = ?, back_md = ?, dedupe_key = ?
		WHERE id = ? AND topic_id IN (
			SELECT t.id FROM topics t
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, fc.FrontMD, fc.BackMD, fc.DedupeKey, fc.ID, user.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "duplicate_flashcard", "Kartu dengan sisi depan yang sama sudah ada di topik ini.")
			return
		}
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui kartu.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flashcard": fc})
}

func (h *FlashcardHandler) DeleteFlashcard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	cardID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID kartu tidak valid.")
		return
	}
	res, err := h.DB.Exec(`
		DELETE FROM flashcards
		WHERE id = ? AND topic_id IN (
			SELECT t.id FROM topics t
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, cardID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus kartu.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Kartu tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *FlashcardHandler) ListDueFlashcards(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	q := r.URL.Query()
	nowStr := formatFlashcardDBTime(time.Now().UTC())

	limit := 20
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "Limit harus berupa angka positif.")
			return
		}
		if parsed > 100 {
			parsed = 100
		}
		limit = parsed
	}

	query := `
		SELECT ` + flashcardSelectColumns + `
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND datetime(f.due_at) <= datetime(?)`
	args := []any{user.ID, nowStr}

	if raw := strings.TrimSpace(q.Get("course_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_course_id", "ID mata kuliah tidak valid.")
			return
		}
		query += ` AND c.id = ?`
		args = append(args, id)
	}
	if raw := strings.TrimSpace(q.Get("topic_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_topic_id", "ID topik tidak valid.")
			return
		}
		query += ` AND t.id = ?`
		args = append(args, id)
	}
	if source := strings.TrimSpace(q.Get("source")); source != "" {
		switch source {
		case "summary_formula", "ai_term", "manual":
			query += ` AND f.source = ?`
			args = append(args, source)
		default:
			writeError(w, http.StatusBadRequest, "invalid_source", "Sumber kartu tidak valid.")
			return
		}
	}
	query += ` ORDER BY datetime(f.due_at) ASC, f.id ASC LIMIT ?`
	args = append(args, limit)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat kartu jatuh tempo.")
		return
	}
	defer rows.Close()

	cards := []Flashcard{}
	for rows.Next() {
		fc, err := scanFlashcard(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca kartu jatuh tempo.")
			return
		}
		cards = append(cards, fc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"flashcards": cards})
}

func (h *FlashcardHandler) ReviewFlashcard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	cardID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID kartu tidak valid.")
		return
	}
	fc, err := h.getOwnedFlashcard(user.ID, cardID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Kartu tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat kartu.")
		return
	}

	var req struct {
		Rating string `json:"rating"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format penilaian tidak valid.")
		return
	}
	rating := strings.ToLower(strings.TrimSpace(req.Rating))
	now := time.Now().UTC()
	nextBox, dueAt, err := service.ScheduleFlashcardReview(fc.Box, rating, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rating", "Penilaian harus again, hard, good, atau easy.")
		return
	}
	nowStr := formatFlashcardDBTime(now)
	dueStr := formatFlashcardDBTime(dueAt)

	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan penilaian.")
		return
	}
	updateRes, err := tx.Exec(`
		UPDATE flashcards
		SET box = ?, due_at = ?, last_reviewed_at = ?
		WHERE id = ? AND topic_id IN (
			SELECT t.id FROM topics t
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, nextBox, dueStr, nowStr, cardID, user.ID)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui jadwal kartu.")
		return
	}
	if affected, _ := updateRes.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		writeError(w, http.StatusNotFound, "not_found", "Kartu tidak ditemukan.")
		return
	}
	res, err := tx.Exec(`
		INSERT INTO flashcard_reviews (flashcard_id, rating, reviewed_at)
		SELECT f.id, ?, ?
		FROM flashcards f
		JOIN topics t ON t.id = f.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE f.id = ? AND c.user_id = ?
	`, rating, nowStr, cardID, user.ID)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal mencatat penilaian kartu.")
		return
	}
	reviewID, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan penilaian kartu.")
		return
	}

	fc.Box = nextBox
	fc.DueAt = flashcardAPITime(dueStr)
	lastReviewed := flashcardAPITime(nowStr)
	fc.LastReviewedAt = &lastReviewed
	writeJSON(w, http.StatusOK, map[string]any{
		"flashcard": fc,
		"review": map[string]any{
			"id":           reviewID,
			"flashcard_id": cardID,
			"rating":       rating,
			"reviewed_at":  lastReviewed,
		},
	})
}

type flashcardCourseSummary struct {
	ID                int64  `json:"id"`
	CourseID          int64  `json:"course_id"`
	Name              string `json:"name"`
	CourseName        string `json:"course_name"`
	Color             string `json:"color"`
	DueCount          int    `json:"due_count"`
	TotalCount        int    `json:"total_count"`
	FormulaDueCount   int    `json:"formula_due_count"`
	FormulaTotalCount int    `json:"formula_total_count"`
}

type flashcardTopicSummary struct {
	ID                int64  `json:"id"`
	TopicID           int64  `json:"topic_id"`
	Name              string `json:"name"`
	TopicName         string `json:"topic_name"`
	UnitID            int64  `json:"unit_id"`
	UnitName          string `json:"unit_name"`
	CourseID          int64  `json:"course_id"`
	CourseName        string `json:"course_name"`
	DueCount          int    `json:"due_count"`
	TotalCount        int    `json:"total_count"`
	FormulaDueCount   int    `json:"formula_due_count"`
	FormulaTotalCount int    `json:"formula_total_count"`
}

func (h *FlashcardHandler) GetFlashcardsSummary(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	nowStr := formatFlashcardDBTime(time.Now().UTC())

	courses := []flashcardCourseSummary{}
	rows, err := h.DB.Query(`
		SELECT c.id, c.name, c.color,
		       COUNT(f.id) AS total_count,
		       COALESCE(SUM(CASE WHEN datetime(f.due_at) <= datetime(?) THEN 1 ELSE 0 END), 0) AS due_count,
		       COALESCE(SUM(CASE WHEN f.source = 'summary_formula' THEN 1 ELSE 0 END), 0) AS formula_total_count,
		       COALESCE(SUM(CASE WHEN f.source = 'summary_formula' AND datetime(f.due_at) <= datetime(?) THEN 1 ELSE 0 END), 0) AS formula_due_count
		FROM courses c
		LEFT JOIN units u ON u.course_id = c.id
		LEFT JOIN topics t ON t.unit_id = u.id
		LEFT JOIN flashcards f ON f.topic_id = t.id
		WHERE c.user_id = ?
		GROUP BY c.id
		ORDER BY c.position ASC, c.id ASC
	`, nowStr, nowStr, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat ringkasan flashcard.")
		return
	}
	dueTotal, totalCards := 0, 0
	for rows.Next() {
		var item flashcardCourseSummary
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Color, &item.TotalCount, &item.DueCount,
			&item.FormulaTotalCount, &item.FormulaDueCount,
		); err != nil {
			_ = rows.Close()
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca ringkasan mata kuliah.")
			return
		}
		item.CourseID = item.ID
		item.CourseName = item.Name
		courses = append(courses, item)
		dueTotal += item.DueCount
		totalCards += item.TotalCount
	}
	_ = rows.Close()

	topics := []flashcardTopicSummary{}
	tRows, err := h.DB.Query(`
		SELECT t.id, t.name, u.id, u.name, c.id, c.name,
		       COUNT(f.id) AS total_count,
		       COALESCE(SUM(CASE WHEN datetime(f.due_at) <= datetime(?) THEN 1 ELSE 0 END), 0) AS due_count,
		       COALESCE(SUM(CASE WHEN f.source = 'summary_formula' THEN 1 ELSE 0 END), 0) AS formula_total_count,
		       COALESCE(SUM(CASE WHEN f.source = 'summary_formula' AND datetime(f.due_at) <= datetime(?) THEN 1 ELSE 0 END), 0) AS formula_due_count
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		LEFT JOIN flashcards f ON f.topic_id = t.id
		WHERE c.user_id = ?
		GROUP BY t.id
		ORDER BY c.position ASC, c.id ASC, u.position ASC, u.id ASC, t.position ASC, t.id ASC
	`, nowStr, nowStr, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat ringkasan topik.")
		return
	}
	for tRows.Next() {
		var item flashcardTopicSummary
		if err := tRows.Scan(
			&item.ID, &item.Name, &item.UnitID, &item.UnitName, &item.CourseID, &item.CourseName,
			&item.TotalCount, &item.DueCount, &item.FormulaTotalCount, &item.FormulaDueCount,
		); err != nil {
			_ = tRows.Close()
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca ringkasan topik.")
			return
		}
		item.TopicID = item.ID
		item.TopicName = item.Name
		topics = append(topics, item)
	}
	_ = tRows.Close()

	writeJSON(w, http.StatusOK, map[string]any{
		"due_total":   dueTotal,
		"total_cards": totalCards,
		"courses":     courses,
		"topics":      topics,
	})
}

package handlers

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"nalik/internal/auth"
)

type LearningHandler struct {
	DB *sql.DB
}

type Course struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	BossTheme   string `json:"boss_theme"`
	Position    int    `json:"position"`
	CreatedAt   string `json:"created_at"`
	TotalTopics int    `json:"total_topics"`
	DoneTopics  int    `json:"done_topics"`
}

type Topic struct {
	ID            int64   `json:"id"`
	UnitID        int64   `json:"unit_id"`
	Name          string  `json:"name"`
	Position      int     `json:"position"`
	Status        string  `json:"status"`
	LastOpenedAt  *string `json:"last_opened_at"`
	MaterialCount int     `json:"material_count"`
	LastScore     *int    `json:"last_score"`
}

type Unit struct {
	ID       int64   `json:"id"`
	CourseID int64   `json:"course_id"`
	Name     string  `json:"name"`
	Position int     `json:"position"`
	Topics   []Topic `json:"topics"`
}

func parsePathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (h *LearningHandler) ListCourses(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	rows, err := h.DB.Query(`
		SELECT c.id, c.name, c.color, c.boss_theme, c.position, c.created_at,
			COUNT(t.id) AS total_topics,
			COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0) AS done_topics
		FROM courses c
		LEFT JOIN units u ON u.course_id = c.id
		LEFT JOIN topics t ON t.unit_id = u.id
		WHERE c.user_id = ?
		GROUP BY c.id
		ORDER BY c.position ASC, c.id ASC
	`, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat daftar mata kuliah.")
		return
	}
	defer rows.Close()

	courses := []Course{}
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.BossTheme, &c.Position, &c.CreatedAt, &c.TotalTopics, &c.DoneTopics); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca data mata kuliah.")
			return
		}
		courses = append(courses, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": courses})
}

func (h *LearningHandler) CreateCourse(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_name", "Nama mata kuliah wajib diisi (maksimal 120 karakter).")
		return
	}
	color := strings.TrimSpace(req.Color)
	if color == "" {
		color = "#2E90D1"
	}

	var nextPos int
	_ = h.DB.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM courses WHERE user_id = ?`, user.ID).Scan(&nextPos)

	res, err := h.DB.Exec(
		`INSERT INTO courses (user_id, name, color, position) VALUES (?, ?, ?, ?)`,
		user.ID, name, color, nextPos,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat mata kuliah.")
		return
	}
	id, _ := res.LastInsertId()

	var c Course
	err = h.DB.QueryRow(
		`SELECT id, name, color, boss_theme, position, created_at FROM courses WHERE id = ? AND user_id = ?`,
		id, user.ID,
	).Scan(&c.ID, &c.Name, &c.Color, &c.BossTheme, &c.Position, &c.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat mata kuliah baru.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"course": c})
}

func (h *LearningHandler) GetCourse(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	courseID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID mata kuliah tidak valid.")
		return
	}

	var c Course
	err := h.DB.QueryRow(
		`SELECT id, name, color, boss_theme, position, created_at FROM courses WHERE id = ? AND user_id = ?`,
		courseID, user.ID,
	).Scan(&c.ID, &c.Name, &c.Color, &c.BossTheme, &c.Position, &c.CreatedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Mata kuliah tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat mata kuliah.")
		return
	}

	unitRows, err := h.DB.Query(`
		SELECT u.id, u.course_id, u.name, u.position
		FROM units u
		JOIN courses c ON c.id = u.course_id
		WHERE u.course_id = ? AND c.user_id = ?
		ORDER BY u.position ASC, u.id ASC
	`, courseID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat unit.")
		return
	}
	defer unitRows.Close()

	units := []Unit{}
	unitIndex := make(map[int64]int)
	for unitRows.Next() {
		var u Unit
		if err := unitRows.Scan(&u.ID, &u.CourseID, &u.Name, &u.Position); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca unit.")
			return
		}
		u.Topics = []Topic{}
		unitIndex[u.ID] = len(units)
		units = append(units, u)
	}

	topicRows, err := h.DB.Query(`
		SELECT t.id, t.unit_id, t.name, t.position, t.status, t.last_opened_at,
		       COALESCE(mc.material_count, 0) AS material_count,
		       lq.last_score
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		LEFT JOIN (
			SELECT topic_id, COUNT(*) AS material_count
			FROM materials
			GROUP BY topic_id
		) mc ON mc.topic_id = t.id
		LEFT JOIN (
			SELECT qz.topic_id,
			       CAST(ROUND(AVG(a.score)) AS INTEGER) AS last_score
			FROM quizzes qz
			JOIN questions qs ON qs.quiz_id = qz.id
			JOIN attempts a ON a.id = (
				SELECT a2.id FROM attempts a2
				WHERE a2.question_id = qs.id
				ORDER BY a2.id DESC
				LIMIT 1
			)
			WHERE qz.id = (
				SELECT MAX(qz2.id) FROM quizzes qz2 WHERE qz2.topic_id = qz.topic_id
			)
			GROUP BY qz.topic_id
		) lq ON lq.topic_id = t.id
		WHERE u.course_id = ? AND c.user_id = ?
		ORDER BY t.position ASC, t.id ASC
	`, courseID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat topik.")
		return
	}
	defer topicRows.Close()

	for topicRows.Next() {
		var t Topic
		var lastOpened sql.NullString
		var lastScore sql.NullInt64
		if err := topicRows.Scan(
			&t.ID, &t.UnitID, &t.Name, &t.Position, &t.Status, &lastOpened,
			&t.MaterialCount, &lastScore,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca topik.")
			return
		}
		if lastOpened.Valid {
			t.LastOpenedAt = &lastOpened.String
		}
		if lastScore.Valid {
			score := int(lastScore.Int64)
			t.LastScore = &score
		}
		if idx, exists := unitIndex[t.UnitID]; exists {
			units[idx].Topics = append(units[idx].Topics, t)
			c.TotalTopics++
			if t.Status == "done" {
				c.DoneTopics++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"course": c,
		"units":  units,
	})
}

func (h *LearningHandler) UpdateCourse(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	courseID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID mata kuliah tidak valid.")
		return
	}

	var req struct {
		Name      *string `json:"name"`
		Color     *string `json:"color"`
		BossTheme *string `json:"boss_theme"`
		Position  *int    `json:"position"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	var c Course
	err := h.DB.QueryRow(
		`SELECT id, name, color, boss_theme, position, created_at FROM courses WHERE id = ? AND user_id = ?`,
		courseID, user.ID,
	).Scan(&c.ID, &c.Name, &c.Color, &c.BossTheme, &c.Position, &c.CreatedAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Mata kuliah tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa mata kuliah.")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 120 {
			writeError(w, http.StatusBadRequest, "invalid_name", "Nama mata kuliah wajib diisi (maksimal 120 karakter).")
			return
		}
		c.Name = name
	}
	if req.Color != nil {
		color := strings.TrimSpace(*req.Color)
		if color != "" {
			c.Color = color
		}
	}
	if req.BossTheme != nil {
		theme := strings.TrimSpace(*req.BossTheme)
		if theme != "volt" && theme != "matrix" && theme != "glitch" {
			writeError(w, http.StatusBadRequest, "invalid_boss_theme", "Tema Boss harus volt, matrix, atau glitch.")
			return
		}
		c.BossTheme = theme
	}
	if req.Position != nil {
		c.Position = *req.Position
	}

	_, err = h.DB.Exec(
		`UPDATE courses SET name = ?, color = ?, boss_theme = ?, position = ? WHERE id = ? AND user_id = ?`,
		c.Name, c.Color, c.BossTheme, c.Position, courseID, user.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui mata kuliah.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"course": c})
}

func (h *LearningHandler) DeleteCourse(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	courseID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID mata kuliah tidak valid.")
		return
	}

	res, err := h.DB.Exec(`DELETE FROM courses WHERE id = ? AND user_id = ?`, courseID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus mata kuliah.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Mata kuliah tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *LearningHandler) CreateUnit(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	courseID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID mata kuliah tidak valid.")
		return
	}

	var ownerCheck int64
	err := h.DB.QueryRow(`SELECT id FROM courses WHERE id = ? AND user_id = ?`, courseID, user.ID).Scan(&ownerCheck)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Mata kuliah tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa mata kuliah.")
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_name", "Nama unit wajib diisi (maksimal 120 karakter).")
		return
	}

	var nextPos int
	_ = h.DB.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM units WHERE course_id = ?`, courseID).Scan(&nextPos)

	res, err := h.DB.Exec(`INSERT INTO units (course_id, name, position) VALUES (?, ?, ?)`, courseID, name, nextPos)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat unit.")
		return
	}
	unitID, _ := res.LastInsertId()

	writeJSON(w, http.StatusCreated, map[string]any{
		"unit": Unit{
			ID:       unitID,
			CourseID: courseID,
			Name:     name,
			Position: nextPos,
			Topics:   []Topic{},
		},
	})
}

func (h *LearningHandler) UpdateUnit(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	unitID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID unit tidak valid.")
		return
	}

	var req struct {
		Name      *string `json:"name"`
		Position  *int    `json:"position"`
		Direction *string `json:"direction"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	var u Unit
	err := h.DB.QueryRow(`
		SELECT u.id, u.course_id, u.name, u.position
		FROM units u
		JOIN courses c ON c.id = u.course_id
		WHERE u.id = ? AND c.user_id = ?
	`, unitID, user.ID).Scan(&u.ID, &u.CourseID, &u.Name, &u.Position)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Unit tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa unit.")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 120 {
			writeError(w, http.StatusBadRequest, "invalid_name", "Nama unit wajib diisi (maksimal 120 karakter).")
			return
		}
		u.Name = name
	}
	if req.Position != nil {
		u.Position = *req.Position
	}

	if _, err := h.DB.Exec(`UPDATE units SET name = ?, position = ? WHERE id = ?`, u.Name, u.Position, u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui unit.")
		return
	}

	if req.Direction != nil && (*req.Direction == "up" || *req.Direction == "down") {
		if err := h.moveSibling("units", "course_id", u.CourseID, u.ID, *req.Direction); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal mengubah urutan unit.")
			return
		}
	}

	_ = h.DB.QueryRow(`SELECT position FROM units WHERE id = ?`, u.ID).Scan(&u.Position)
	writeJSON(w, http.StatusOK, map[string]any{"unit": u})
}

func (h *LearningHandler) DeleteUnit(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	unitID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID unit tidak valid.")
		return
	}

	res, err := h.DB.Exec(`
		DELETE FROM units
		WHERE id = ? AND course_id IN (SELECT id FROM courses WHERE user_id = ?)
	`, unitID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus unit.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Unit tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *LearningHandler) CreateTopic(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	unitID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID unit tidak valid.")
		return
	}

	var ownerCheck int64
	err := h.DB.QueryRow(`
		SELECT u.id
		FROM units u
		JOIN courses c ON c.id = u.course_id
		WHERE u.id = ? AND c.user_id = ?
	`, unitID, user.ID).Scan(&ownerCheck)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Unit tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa unit.")
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 140 {
		writeError(w, http.StatusBadRequest, "invalid_name", "Nama topik wajib diisi (maksimal 140 karakter).")
		return
	}

	var nextPos int
	_ = h.DB.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM topics WHERE unit_id = ?`, unitID).Scan(&nextPos)

	res, err := h.DB.Exec(
		`INSERT INTO topics (unit_id, name, position, status) VALUES (?, ?, ?, 'todo')`,
		unitID, name, nextPos,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat topik.")
		return
	}
	topicID, _ := res.LastInsertId()

	writeJSON(w, http.StatusCreated, map[string]any{
		"topic": Topic{
			ID:       topicID,
			UnitID:   unitID,
			Name:     name,
			Position: nextPos,
			Status:   "todo",
		},
	})
}

func (h *LearningHandler) UpdateTopic(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	var req struct {
		Name      *string `json:"name"`
		Position  *int    `json:"position"`
		Direction *string `json:"direction"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	var t Topic
	var lastOpened sql.NullString
	err := h.DB.QueryRow(`
		SELECT t.id, t.unit_id, t.name, t.position, t.status, t.last_opened_at
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE t.id = ? AND c.user_id = ?
	`, topicID, user.ID).Scan(&t.ID, &t.UnitID, &t.Name, &t.Position, &t.Status, &lastOpened)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa topik.")
		return
	}
	if lastOpened.Valid {
		t.LastOpenedAt = &lastOpened.String
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 140 {
			writeError(w, http.StatusBadRequest, "invalid_name", "Nama topik wajib diisi (maksimal 140 karakter).")
			return
		}
		t.Name = name
	}
	if req.Position != nil {
		t.Position = *req.Position
	}

	if _, err := h.DB.Exec(`UPDATE topics SET name = ?, position = ? WHERE id = ?`, t.Name, t.Position, t.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui topik.")
		return
	}

	if req.Direction != nil && (*req.Direction == "up" || *req.Direction == "down") {
		if err := h.moveSibling("topics", "unit_id", t.UnitID, t.ID, *req.Direction); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal mengubah urutan topik.")
			return
		}
	}

	_ = h.DB.QueryRow(`SELECT position FROM topics WHERE id = ?`, t.ID).Scan(&t.Position)
	writeJSON(w, http.StatusOK, map[string]any{"topic": t})
}

func (h *LearningHandler) DeleteTopic(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	res, err := h.DB.Exec(`
		DELETE FROM topics
		WHERE id = ? AND unit_id IN (
			SELECT u.id FROM units u
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, topicID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus topik.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *LearningHandler) UpdateTopicStatus(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	topicID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID topik tidak valid.")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	switch req.Status {
	case "todo", "doing", "done":
	default:
		writeError(w, http.StatusBadRequest, "invalid_status", "Status harus todo, doing, atau done.")
		return
	}

	res, err := h.DB.Exec(`
		UPDATE topics
		SET status = ?, last_opened_at = CURRENT_TIMESTAMP
		WHERE id = ? AND unit_id IN (
			SELECT u.id FROM units u
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, req.Status, topicID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui status topik.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Topik tidak ditemukan.")
		return
	}

	var t Topic
	var lastOpened sql.NullString
	_ = h.DB.QueryRow(`SELECT id, unit_id, name, position, status, last_opened_at FROM topics WHERE id = ?`, topicID).
		Scan(&t.ID, &t.UnitID, &t.Name, &t.Position, &t.Status, &lastOpened)
	if lastOpened.Valid {
		t.LastOpenedAt = &lastOpened.String
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": t})
}

// moveSibling swaps a unit or topic with its adjacent sibling and normalizes positions.
func (h *LearningHandler) moveSibling(table, parentCol string, parentID, itemID int64, direction string) error {
	rows, err := h.DB.Query(
		`SELECT id FROM `+table+` WHERE `+parentCol+` = ? ORDER BY position ASC, id ASC`,
		parentID,
	)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()

	idx := -1
	for i, id := range ids {
		if id == itemID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil
	}
	if direction == "up" && idx > 0 {
		ids[idx], ids[idx-1] = ids[idx-1], ids[idx]
	} else if direction == "down" && idx < len(ids)-1 {
		ids[idx], ids[idx+1] = ids[idx+1], ids[idx]
	} else {
		return nil
	}

	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	for pos, id := range ids {
		if _, err := tx.Exec(`UPDATE `+table+` SET position = ? WHERE id = ?`, pos, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

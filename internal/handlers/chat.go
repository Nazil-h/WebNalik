package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/service"
)

type ChatHandler struct {
	DB          *sql.DB
	GetProvider ProviderFactory
}

type ChatMessage struct {
	ID         int64  `json:"id"`
	MaterialID int64  `json:"material_id"`
	Role       string `json:"role"`
	Content    string `json:"content"`
	CreatedAt  string `json:"created_at"`
}

func (h *ChatHandler) verifyMaterialOwner(userID, matID int64) (title, contentText string, ok bool, err error) {
	err = h.DB.QueryRow(`
		SELECT m.title, m.content_text
		FROM materials m
		JOIN topics t ON t.id = m.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE m.id = ? AND c.user_id = ?
	`, matID, userID).Scan(&title, &contentText)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return title, contentText, true, nil
}

func (h *ChatHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	_, _, found, err := h.verifyMaterialOwner(user.ID, matID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa materi.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
		return
	}

	rows, err := h.DB.Query(`
		SELECT id, material_id, role, content, created_at
		FROM chat_messages
		WHERE material_id = ?
		ORDER BY id ASC
	`, matID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat riwayat chat.")
		return
	}
	defer rows.Close()

	msgs := []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.MaterialID, &m.Role, &m.Content, &m.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca pesan chat.")
			return
		}
		msgs = append(msgs, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (h *ChatHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	var req struct {
		Message string `json:"message"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format pesan tidak valid.")
		return
	}
	msgText := strings.TrimSpace(req.Message)
	if msgText == "" {
		writeError(w, http.StatusBadRequest, "empty_message", "Pertanyaan tidak boleh kosong.")
		return
	}

	title, contentText, found, err := h.verifyMaterialOwner(user.ID, matID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa materi.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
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

	// Fetch last 10 messages for context
	rows, err := h.DB.Query(`
		SELECT role, content
		FROM chat_messages
		WHERE material_id = ?
		ORDER BY id DESC
		LIMIT 10
	`, matID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat konteks chat.")
		return
	}
	var revHistory []struct{ Role, Content string }
	for rows.Next() {
		var item struct{ Role, Content string }
		if err := rows.Scan(&item.Role, &item.Content); err == nil {
			revHistory = append(revHistory, item)
		}
	}
	_ = rows.Close()

	// Reverse to chronological order
	history := make([]struct{ Role, Content string }, len(revHistory))
	for i := range revHistory {
		history[i] = revHistory[len(revHistory)-1-i]
	}

	settings, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan AI.")
		return
	}
	provider := h.GetProvider(settings.Provider)

	sysP, usrP := ai.BuildChatPrompts(title, contentText, history, msgText)
	reply, usage, err := provider.GenerateText(r.Context(), sysP, usrP)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ai_error", "Gagal mendapatkan jawaban AI: "+err.Error())
		return
	}
	_ = service.RecordAIUsage(h.DB, user.ID, provider.Name(), "chat", usage.TokensIn, usage.TokensOut)

	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan percakapan.")
		return
	}

	uRes, err := tx.Exec(`INSERT INTO chat_messages (material_id, role, content) VALUES (?, 'user', ?)`, matID, msgText)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan pesan pengguna.")
		return
	}
	uID, _ := uRes.LastInsertId()

	aRes, err := tx.Exec(`INSERT INTO chat_messages (material_id, role, content) VALUES (?, 'assistant', ?)`, matID, reply)
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan balasan AI.")
		return
	}
	aID, _ := aRes.LastInsertId()

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan penyimpanan chat.")
		return
	}

	var uMsg, aMsg ChatMessage
	_ = h.DB.QueryRow(`SELECT id, material_id, role, content, created_at FROM chat_messages WHERE id = ?`, uID).
		Scan(&uMsg.ID, &uMsg.MaterialID, &uMsg.Role, &uMsg.Content, &uMsg.CreatedAt)
	_ = h.DB.QueryRow(`SELECT id, material_id, role, content, created_at FROM chat_messages WHERE id = ?`, aID).
		Scan(&aMsg.ID, &aMsg.MaterialID, &aMsg.Role, &aMsg.Content, &aMsg.CreatedAt)

	writeJSON(w, http.StatusCreated, map[string]any{
		"user_message":      uMsg,
		"assistant_message": aMsg,
	})
}

func (h *ChatHandler) ClearMessages(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	matID, ok := parsePathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID materi tidak valid.")
		return
	}

	_, _, found, err := h.verifyMaterialOwner(user.ID, matID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memeriksa materi.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Materi tidak ditemukan.")
		return
	}

	if _, err := h.DB.Exec(`DELETE FROM chat_messages WHERE material_id = ?`, matID); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus riwayat chat.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

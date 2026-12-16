package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"nalik/internal/ai"
	"nalik/internal/auth"
	"nalik/internal/config"
	"nalik/internal/service"
)

type SettingsHandler struct {
	DB *sql.DB
}

func (h *SettingsHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	settings, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat pengaturan.")
		return
	}
	usage, err := service.GetTodayUsage(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat data penggunaan AI.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"settings":    settings,
		"usage_today": usage,
	})
}

func (h *SettingsHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	var req struct {
		Provider     *string `json:"provider"`
		DailyAILimit *int    `json:"daily_ai_limit"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	cur, err := service.GetUserSettings(h.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca pengaturan saat ini.")
		return
	}

	if req.Provider != nil {
		switch *req.Provider {
		case "gemini", "deepseek":
			cur.Provider = *req.Provider
		default:
			writeError(w, http.StatusBadRequest, "invalid_provider", "Provider AI harus gemini atau deepseek.")
			return
		}
	}

	if req.DailyAILimit != nil {
		if *req.DailyAILimit < 1 || *req.DailyAILimit > 10000 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "Batas panggilan harian harus antara 1 sampai 10.000.")
			return
		}
		cur.DailyAILimit = *req.DailyAILimit
	}

	if err := service.UpdateUserSettings(h.DB, user.ID, cur.Provider, cur.DailyAILimit); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan pengaturan.")
		return
	}

	usage, _ := service.GetTodayUsage(h.DB, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":    cur,
		"usage_today": usage,
	})
}

// UpdateAccount updates the authenticated user's username and/or password.
func (h *SettingsHandler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	var req struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	newUsername := strings.TrimSpace(req.Username)
	if newUsername != "" && (len(newUsername) < 3 || len(newUsername) > 50) {
		writeError(w, http.StatusBadRequest, "invalid_username", "Nama pengguna harus 3 sampai 50 karakter.")
		return
	}

	var storedHash string
	if err := h.DB.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, user.ID).Scan(&storedHash); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat akun.")
		return
	}

	if req.NewPassword != "" {
		if len(req.NewPassword) < 8 {
			writeError(w, http.StatusBadRequest, "weak_password", "Kata sandi baru minimal 8 karakter.")
			return
		}
		if auth.CheckPassword(storedHash, req.CurrentPassword) != nil {
			writeError(w, http.StatusUnauthorized, "invalid_password", "Kata sandi saat ini tidak sesuai.")
			return
		}
		newHash, err := auth.HashPassword(req.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "server_error", "Gagal memproses kata sandi baru.")
			return
		}
		storedHash = newHash
	}

	finalUsername := user.Username
	if newUsername != "" {
		finalUsername = newUsername
	}

	_, err := h.DB.Exec(`UPDATE users SET username = ?, password_hash = ? WHERE id = ?`, finalUsername, storedHash, user.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "username_taken", "Nama pengguna sudah dipakai.")
			return
		}
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memperbarui akun.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":       user.ID,
			"username": finalUsername,
		},
	})
}

// ClearAllChat deletes all chat messages across all materials owned by the user.
func (h *SettingsHandler) ClearAllChat(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	_, err := h.DB.Exec(`
		DELETE FROM chat_messages
		WHERE material_id IN (
			SELECT m.id FROM materials m
			JOIN topics t ON t.id = m.topic_id
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ?
		)
	`, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menghapus riwayat chat.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ProviderFactory resolves the active AIProvider for a user.
type ProviderFactory func(providerName string) ai.AIProvider

func DefaultProviderFactory(cfg *config.Config) ProviderFactory {
	return func(providerName string) ai.AIProvider {
		if providerName == "deepseek" {
			return ai.NewDeepSeek(cfg.DeepSeekKey, cfg.DeepSeekModel)
		}
		return ai.NewGemini(cfg.GeminiAPIKey, cfg.GeminiModel)
	}
}

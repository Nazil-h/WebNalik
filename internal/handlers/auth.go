package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"nalik/internal/auth"
)

type AuthHandler struct {
	DB      *sql.DB
	Limiter *auth.LoginLimiter
}

type authRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	username := strings.TrimSpace(req.Username)
	if len(username) < 3 || len(username) > 50 {
		writeError(w, http.StatusBadRequest, "invalid_username", "Nama pengguna harus 3 sampai 50 karakter.")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "Kata sandi minimal 8 karakter.")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memproses kata sandi.")
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat akun.")
		return
	}

	res, err := tx.Exec(`INSERT INTO users (username, password_hash) VALUES (?, ?)`, username, hash)
	if err != nil {
		_ = tx.Rollback()
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "username_taken", "Nama pengguna sudah dipakai.")
			return
		}
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyimpan pengguna.")
		return
	}

	userID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membaca ID pengguna.")
		return
	}

	if _, err := tx.Exec(`INSERT INTO settings (user_id, provider, daily_ai_limit) VALUES (?, 'gemini', 100)`, userID); err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat pengaturan awal.")
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal menyelesaikan pendaftaran.")
		return
	}

	token, expiresAt, err := auth.CreateSession(h.DB, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Akun dibuat tetapi gagal membuat sesi.")
		return
	}

	auth.SetSessionCookie(w, token, expiresAt)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user": map[string]any{
			"id":       userID,
			"username": username,
		},
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	ip := auth.ClientIP(r)
	if h.Limiter != nil && !h.Limiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan masuk. Coba lagi dalam 1 menit.")
		return
	}

	var req authRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Format data tidak valid.")
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "missing_credentials", "Nama pengguna dan kata sandi wajib diisi.")
		return
	}

	var userID int64
	var hash, createdAt string
	err := h.DB.QueryRow(`SELECT id, password_hash, created_at FROM users WHERE username = ?`, username).
		Scan(&userID, &hash, &createdAt)
	if err != nil || auth.CheckPassword(hash, req.Password) != nil {
		if h.Limiter != nil {
			h.Limiter.RecordFailure(ip)
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Nama pengguna atau kata sandi salah.")
		return
	}

	if h.Limiter != nil {
		h.Limiter.Reset(ip)
	}

	token, expiresAt, err := auth.CreateSession(h.DB, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal membuat sesi.")
		return
	}

	auth.SetSessionCookie(w, token, expiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"user": auth.User{
			ID:        userID,
			Username:  username,
			CreatedAt: createdAt,
		},
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" {
		_ = auth.DeleteSession(h.DB, c.Value)
	}
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sesi tidak valid atau telah berakhir.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func UnauthorizedJSON(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusUnauthorized, "unauthorized", "Silakan masuk terlebih dahulu.")
}

package service

import (
	"database/sql"
	"errors"
)

var ErrDailyLimitReached = errors.New("batas panggilan AI harian telah tercapai")

type UserSettings struct {
	Provider     string `json:"provider"`
	DailyAILimit int    `json:"daily_ai_limit"`
}

type TodayUsage struct {
	Calls     int `json:"calls"`
	TokensIn  int `json:"tokens_in"`
	TokensOut int `json:"tokens_out"`
}

func GetUserSettings(conn *sql.DB, userID int64) (UserSettings, error) {
	s := UserSettings{
		Provider:     "gemini",
		DailyAILimit: 100,
	}
	err := conn.QueryRow(
		`SELECT provider, daily_ai_limit FROM settings WHERE user_id = ?`,
		userID,
	).Scan(&s.Provider, &s.DailyAILimit)
	if err == sql.ErrNoRows {
		return s, nil
	}
	return s, err
}

func UpdateUserSettings(conn *sql.DB, userID int64, provider string, dailyLimit int) error {
	_, err := conn.Exec(`
		INSERT INTO settings (user_id, provider, daily_ai_limit)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			provider = excluded.provider,
			daily_ai_limit = excluded.daily_ai_limit
	`, userID, provider, dailyLimit)
	return err
}

func GetTodayUsage(conn *sql.DB, userID int64) (TodayUsage, error) {
	var u TodayUsage
	err := conn.QueryRow(`
		SELECT COUNT(1), COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0)
		FROM ai_usage
		WHERE user_id = ? AND date(created_at) = date('now')
	`, userID).Scan(&u.Calls, &u.TokensIn, &u.TokensOut)
	return u, err
}

func CheckDailyLimit(conn *sql.DB, userID int64) (bool, TodayUsage, UserSettings, error) {
	s, err := GetUserSettings(conn, userID)
	if err != nil {
		return false, TodayUsage{}, s, err
	}
	u, err := GetTodayUsage(conn, userID)
	if err != nil {
		return false, u, s, err
	}
	if s.DailyAILimit <= 0 {
		return false, u, s, nil
	}
	return u.Calls < s.DailyAILimit, u, s, nil
}

func RecordAIUsage(conn *sql.DB, userID int64, provider, kind string, tokensIn, tokensOut int) error {
	_, err := conn.Exec(
		`INSERT INTO ai_usage (user_id, provider, kind, tokens_in, tokens_out) VALUES (?, ?, ?, ?, ?)`,
		userID, provider, kind, tokensIn, tokensOut,
	)
	return err
}

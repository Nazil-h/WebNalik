package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"strings"

	"nalik/internal/ai"
)

type SummaryRecord struct {
	ID            int64           `json:"id"`
	MaterialID    int64           `json:"material_id"`
	Content       json.RawMessage `json:"content"`
	Provider      string          `json:"provider"`
	PromptVersion string          `json:"prompt_version"`
	CreatedAt     string          `json:"created_at"`
	Cached        bool            `json:"cached"`
}

// HashContent returns the lowercase SHA-256 hex digest of trimmed material text.
func HashContent(text string) string {
	normalized := strings.TrimSpace(text)
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// GetOrGenerateSummary returns a cached summary by (material_id, prompt_version) or
// matching content_hash for the same user, unless force=true.
func GetOrGenerateSummary(
	ctx context.Context,
	conn *sql.DB,
	provider ai.AIProvider,
	userID int64,
	materialID int64,
	title string,
	contentText string,
	contentHash string,
	force bool,
) (*SummaryRecord, error) {
	version := ai.SummaryPromptVersion

	if !force {
		var rec SummaryRecord
		var rawJSON string
		err := conn.QueryRow(`
			SELECT id, material_id, content_json, provider, prompt_version, created_at
			FROM summaries
			WHERE material_id = ? AND prompt_version = ?
		`, materialID, version).Scan(
			&rec.ID, &rec.MaterialID, &rawJSON, &rec.Provider, &rec.PromptVersion, &rec.CreatedAt,
		)
		if err == nil {
			rec.Content = json.RawMessage(rawJSON)
			rec.Cached = true
			return &rec, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}

		// Reuse summary from another material of the same user with identical content_hash.
		var hashJSON, hashProv string
		err = conn.QueryRow(`
			SELECT s.content_json, s.provider
			FROM summaries s
			JOIN materials m ON m.id = s.material_id
			JOIN topics t ON t.id = m.topic_id
			JOIN units u ON u.id = t.unit_id
			JOIN courses c ON c.id = u.course_id
			WHERE c.user_id = ? AND m.content_hash = ? AND s.prompt_version = ?
			ORDER BY s.id DESC
			LIMIT 1
		`, userID, contentHash, version).Scan(&hashJSON, &hashProv)
		if err == nil {
			if _, insErr := conn.Exec(`
				INSERT INTO summaries (material_id, content_json, provider, prompt_version)
				VALUES (?, ?, ?, ?)
				ON CONFLICT(material_id, prompt_version) DO UPDATE SET
					content_json = excluded.content_json,
					provider = excluded.provider,
					created_at = CURRENT_TIMESTAMP
			`, materialID, hashJSON, hashProv, version); insErr != nil {
				return nil, insErr
			}
			var copied SummaryRecord
			var rawCopied string
			if err := conn.QueryRow(`
				SELECT id, material_id, content_json, provider, prompt_version, created_at
				FROM summaries WHERE material_id = ? AND prompt_version = ?
			`, materialID, version).Scan(
				&copied.ID, &copied.MaterialID, &rawCopied, &copied.Provider, &copied.PromptVersion, &copied.CreatedAt,
			); err != nil {
				return nil, err
			}
			copied.Content = json.RawMessage(rawCopied)
			copied.Cached = true
			return &copied, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
	}

	allowed, _, _, err := CheckDailyLimit(conn, userID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrDailyLimitReached
	}

	sysPrompt, userPrompt := ai.BuildSummaryPrompts(title, contentText)
	rawJSON, usage, err := provider.GenerateJSON(ctx, sysPrompt, userPrompt, ai.ValidateSummaryJSON)
	if err != nil {
		return nil, err
	}

	_ = RecordAIUsage(conn, userID, provider.Name(), "summary", usage.TokensIn, usage.TokensOut)

	_, err = conn.Exec(`
		INSERT INTO summaries (material_id, content_json, provider, prompt_version)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(material_id, prompt_version) DO UPDATE SET
			content_json = excluded.content_json,
			provider = excluded.provider,
			created_at = CURRENT_TIMESTAMP
	`, materialID, string(rawJSON), provider.Name(), version)
	if err != nil {
		return nil, err
	}

	var rec SummaryRecord
	var storedJSON string
	err = conn.QueryRow(`
		SELECT id, material_id, content_json, provider, prompt_version, created_at
		FROM summaries
		WHERE material_id = ? AND prompt_version = ?
	`, materialID, version).Scan(
		&rec.ID, &rec.MaterialID, &storedJSON, &rec.Provider, &rec.PromptVersion, &rec.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	rec.Content = json.RawMessage(storedJSON)
	rec.Cached = false
	return &rec, nil
}

package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateBossFightPreservesDataAndFK(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	conn, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}

	for _, name := range []string{"001_init.sql", "002_flashcards.sql"} {
		b, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := conn.Exec(string(b)); err != nil {
			t.Fatalf("exec %s: %v", name, err)
		}
		if _, err := conn.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
			t.Fatalf("record %s: %v", name, err)
		}
	}

	// Seed pre-migration data including quizzes, questions, and attempts.
	if _, err := conn.Exec(`
		INSERT INTO users (id, username, password_hash) VALUES (1, 'budi', 'hash');
		INSERT INTO courses (id, user_id, name, color) VALUES (10, 1, 'Fisika', '#D99B26');
		INSERT INTO units (id, course_id, name) VALUES (20, 10, 'Mekanika');
		INSERT INTO topics (id, unit_id, name) VALUES (30, 20, 'Hukum Newton');
		INSERT INTO materials (id, topic_id, title, source_type, content_text, content_hash)
		VALUES (40, 30, 'Bab 1', 'text', 'F = m * a', 'abc');
		INSERT INTO quizzes (id, topic_id, material_id, config_json)
		VALUES (42, 30, 40, '{"count":1}');
		INSERT INTO questions (id, quiz_id, type, data_json, topic_tag, difficulty, position)
		VALUES (100, 42, 'mcq', '{"question_md":"Q1","options":["A","B","C","D"],"correct_index":0}', 'Newton', 'mudah', 0);
		INSERT INTO attempts (id, question_id, user_answer, is_correct, score, feedback_md)
		VALUES (200, 100, '0', 1, 100, 'Benar');
	`); err != nil {
		t.Fatalf("seed data: %v", err)
	}

	// Run Migrate to apply 003_boss_fight.sql.
	if err := Migrate(conn); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	// Verify foreign_keys is ON.
	var fk int
	if err := conn.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d (err=%v)", fk, err)
	}

	// Verify PRAGMA foreign_key_check has 0 violations.
	rows, err := conn.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("foreign_key_check: %v", err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatalf("expected 0 foreign_key_check violations")
	}

	// Verify existing quiz row preserved its ID and got default source='manual'.
	var qID int64
	var qTopicID, qMatID, qCourseID sql.NullInt64
	var qSource string
	if err := conn.QueryRow(`SELECT id, topic_id, material_id, course_id, source FROM quizzes WHERE id = 42`).
		Scan(&qID, &qTopicID, &qMatID, &qCourseID, &qSource); err != nil {
		t.Fatalf("query quiz 42: %v", err)
	}
	if qID != 42 || !qTopicID.Valid || qTopicID.Int64 != 30 || !qMatID.Valid || qMatID.Int64 != 40 || qCourseID.Valid || qSource != "manual" {
		t.Fatalf("unexpected quiz 42 values: id=%d topic=%v mat=%v course=%v source=%s", qID, qTopicID, qMatID, qCourseID, qSource)
	}

	// Verify course default boss_theme='volt'.
	var theme string
	if err := conn.QueryRow(`SELECT boss_theme FROM courses WHERE id = 10`).Scan(&theme); err != nil {
		t.Fatalf("query boss_theme: %v", err)
	}
	if theme != "volt" {
		t.Fatalf("expected boss_theme='volt', got %q", theme)
	}

	// Verify nullable topic_id and material_id for boss_fight quiz.
	if _, err := conn.Exec(`
		INSERT INTO quizzes (topic_id, material_id, course_id, source, config_json)
		VALUES (NULL, NULL, 10, 'boss_fight', '{"preset":"recall"}')
	`); err != nil {
		t.Fatalf("insert boss_fight quiz: %v", err)
	}
}

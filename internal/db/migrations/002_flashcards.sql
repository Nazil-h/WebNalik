-- Tahap 6: flashcards and spaced-repetition review history

CREATE TABLE IF NOT EXISTS flashcards (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id INTEGER NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('summary_formula', 'ai_term', 'manual')),
    front_md TEXT NOT NULL,
    back_md TEXT NOT NULL,
    dedupe_key TEXT NOT NULL,
    box INTEGER NOT NULL DEFAULT 0 CHECK (box >= 0 AND box <= 5),
    due_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_reviewed_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (topic_id, dedupe_key),
    FOREIGN KEY (topic_id) REFERENCES topics(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_flashcards_topic_due ON flashcards(topic_id, due_at);
CREATE INDEX IF NOT EXISTS idx_flashcards_due_at ON flashcards(due_at);

CREATE TABLE IF NOT EXISTS flashcard_reviews (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    flashcard_id INTEGER NOT NULL,
    rating TEXT NOT NULL CHECK (rating IN ('again', 'hard', 'good', 'easy')),
    reviewed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (flashcard_id) REFERENCES flashcards(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_flashcard_reviews_card ON flashcard_reviews(flashcard_id, reviewed_at);

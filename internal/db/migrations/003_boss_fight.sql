-- pragma: foreign_keys=off
-- Tahap 7: Boss Fight (exam_sessions, quizzes nullable+source, questions.reported_at, attempts.exam_session_id, courses.boss_theme, xp_events)

ALTER TABLE courses ADD COLUMN boss_theme TEXT NOT NULL DEFAULT 'volt' CHECK (boss_theme IN ('volt', 'matrix', 'glitch'));

CREATE TABLE IF NOT EXISTS exam_sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    course_id INTEGER NOT NULL,
    preset TEXT NOT NULL CHECK (preset IN ('recall', 'h3')),
    config_json TEXT NOT NULL,
    question_ids_json TEXT NOT NULL,
    score REAL NOT NULL DEFAULT 0,
    player_hp INTEGER NOT NULL DEFAULT 100,
    boss_hp_max INTEGER NOT NULL,
    boss_hp INTEGER NOT NULL,
    postmortem_md TEXT NOT NULL DEFAULT '',
    started_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (course_id) REFERENCES courses(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_exam_sessions_user_course ON exam_sessions(user_id, course_id);

CREATE TABLE quizzes_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id INTEGER,
    material_id INTEGER,
    course_id INTEGER,
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'boss_fight')),
    config_json TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (topic_id) REFERENCES topics(id) ON DELETE CASCADE,
    FOREIGN KEY (material_id) REFERENCES materials(id) ON DELETE CASCADE,
    FOREIGN KEY (course_id) REFERENCES courses(id) ON DELETE CASCADE
);

INSERT INTO quizzes_new (id, topic_id, material_id, course_id, source, config_json, created_at)
SELECT id, topic_id, material_id, NULL, 'manual', config_json, created_at
FROM quizzes;

DROP TABLE quizzes;
ALTER TABLE quizzes_new RENAME TO quizzes;

CREATE INDEX IF NOT EXISTS idx_quizzes_topic_id ON quizzes(topic_id);
CREATE INDEX IF NOT EXISTS idx_quizzes_course_id ON quizzes(course_id);

ALTER TABLE questions ADD COLUMN reported_at DATETIME;

ALTER TABLE attempts ADD COLUMN exam_session_id INTEGER REFERENCES exam_sessions(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_attempts_exam_session ON attempts(exam_session_id);

CREATE TABLE IF NOT EXISTS xp_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    course_id INTEGER NOT NULL,
    source TEXT NOT NULL,
    ref_id INTEGER NOT NULL,
    amount INTEGER NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (source, ref_id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (course_id) REFERENCES courses(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_xp_events_user_course ON xp_events(user_id, course_id);

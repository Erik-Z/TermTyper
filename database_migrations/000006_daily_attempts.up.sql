CREATE TABLE daily_attempts (
    user_id INTEGER NOT NULL,
    day INTEGER NOT NULL,
    wpm REAL NOT NULL,
    accuracy REAL NOT NULL,
    xp INTEGER NOT NULL,
    duration_seconds REAL NOT NULL,
    raw_chars INTEGER NOT NULL,
    mistakes_count INTEGER NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, day),
    FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX idx_daily_attempts_day ON daily_attempts(day);

CREATE TABLE user_stats (
    user_id INTEGER PRIMARY KEY,
    xp INTEGER NOT NULL DEFAULT 0,
    tests INTEGER NOT NULL DEFAULT 0,
    duration_seconds REAL NOT NULL DEFAULT 0,
    words_typed INTEGER NOT NULL DEFAULT 0,
    raw_chars INTEGER NOT NULL DEFAULT 0,
    mistakes INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- Backfill from the history still on disk. Tests pruned before this
-- migration cannot be recovered, but nothing from here on is ever lost.
INSERT INTO user_stats (user_id, xp, tests, duration_seconds, words_typed, raw_chars, mistakes)
SELECT
    user_id,
    SUM(CAST(ROUND(wpm * MIN(accuracy, 100) / 100) AS INTEGER)),
    COUNT(*),
    SUM(duration_seconds),
    SUM(words_typed),
    SUM(raw_chars),
    SUM(mistakes_count)
FROM test_history
GROUP BY user_id;

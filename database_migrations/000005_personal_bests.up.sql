CREATE TABLE personal_bests (
    user_id INTEGER NOT NULL,
    test_type TEXT NOT NULL,
    wpm REAL NOT NULL,
    accuracy REAL NOT NULL,
    achieved_at DATETIME NOT NULL,
    PRIMARY KEY (user_id, test_type),
    FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- Seed from the history still on disk so existing bests survive pruning.
INSERT INTO personal_bests (user_id, test_type, wpm, accuracy, achieved_at)
SELECT user_id, test_type, wpm, accuracy, created_at
FROM (
    SELECT user_id, test_type, wpm, accuracy, created_at,
           ROW_NUMBER() OVER (
               PARTITION BY user_id, test_type
               ORDER BY wpm DESC, accuracy DESC, created_at ASC
           ) AS rn
    FROM test_history
)
WHERE rn = 1;

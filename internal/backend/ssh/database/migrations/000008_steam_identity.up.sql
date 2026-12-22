-- Steam accounts have no email/password login: tie the local row to the SteamID.
ALTER TABLE users ADD COLUMN steam_id INTEGER;

CREATE UNIQUE INDEX idx_users_steam_id ON users(steam_id) WHERE steam_id IS NOT NULL;

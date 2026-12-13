package sqlite

const afkSchema = `
CREATE TABLE IF NOT EXISTS member_afk (
    member_id TEXT PRIMARY KEY,
    afk_at TEXT NOT NULL
);
`

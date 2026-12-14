CREATE TABLE note_shares (
    note_id     UUID PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
    token_hash  BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    created_at  TIMESTAMPTZ NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,

    CHECK (expires_at > created_at)
);

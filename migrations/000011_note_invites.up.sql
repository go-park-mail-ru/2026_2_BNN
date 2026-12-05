CREATE TABLE note_invites (
    id         UUID PRIMARY KEY,
    note_id    UUID NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    role       VARCHAR(20) NOT NULL DEFAULT 'viewer',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,

    CONSTRAINT note_invites_role_check
        CHECK (role = 'viewer'),

    CONSTRAINT note_invites_expiration_check
        CHECK (expires_at > created_at)
);

CREATE INDEX note_invites_note_id_idx
    ON note_invites(note_id);

CREATE UNIQUE INDEX note_invites_one_current_idx
    ON note_invites(note_id)
    WHERE revoked_at IS NULL;

CREATE TABLE note_invite_denials (
    invite_id  UUID NOT NULL REFERENCES note_invites(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),

    PRIMARY KEY (invite_id, user_id)
);

CREATE INDEX note_invite_denials_user_id_idx
    ON note_invite_denials(user_id);
    
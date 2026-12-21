SELECT EXISTS (
    SELECT 1
    FROM note_invite_denials
    WHERE invite_id = $1 AND user_id = $2
);

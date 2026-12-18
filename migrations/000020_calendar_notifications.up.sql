ALTER TABLE note_notifications
    DROP CONSTRAINT note_notifications_type_check;

ALTER TABLE note_notifications
    ADD CONSTRAINT note_notifications_type_check
    CHECK (
        type IN (
            'note_edited',
            'note_deleted',
            'note_reminder'
        )
    );

CREATE INDEX note_notifications_calendar_idx
    ON note_notifications (
        user_id,
        note_id,
        sequence DESC
    )
    WHERE type = 'note_reminder';
    
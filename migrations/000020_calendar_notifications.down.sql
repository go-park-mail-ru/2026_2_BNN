DROP INDEX note_notifications_calendar_idx;

DELETE FROM note_notifications
WHERE type = 'note_reminder';

ALTER TABLE note_notifications
    DROP CONSTRAINT note_notifications_type_check;

ALTER TABLE note_notifications
    ADD CONSTRAINT note_notifications_type_check
    CHECK (
        type IN (
            'note_edited',
            'note_deleted'
        )
    );
    
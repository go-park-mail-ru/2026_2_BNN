DROP TABLE note_operation_requests;
DROP TRIGGER bnn_attachment_block_revision ON attachments;
DROP FUNCTION bnn_attachment_block_revision();
DROP TRIGGER bnn_block_revision ON blocks;
DROP FUNCTION bnn_block_revision();
CREATE OR REPLACE FUNCTION bnn_note_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version := OLD.version + 1;
    NEW.updated_at := greatest(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    RETURN NEW;
END;
$$;
ALTER TABLE notes DROP COLUMN order_version;
ALTER TABLE blocks DROP COLUMN version;
DROP SEQUENCE block_revision_seq;


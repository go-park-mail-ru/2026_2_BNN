CREATE SEQUENCE block_revision_seq;
ALTER TABLE blocks ADD COLUMN version BIGINT NOT NULL DEFAULT nextval('block_revision_seq') CHECK (version > 0);
ALTER TABLE notes ADD COLUMN order_version BIGINT NOT NULL DEFAULT 1 CHECK (order_version > 0);

CREATE OR REPLACE FUNCTION bnn_note_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version := OLD.version + 1;
    NEW.updated_at := greatest(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    IF NEW.block_ids IS DISTINCT FROM OLD.block_ids THEN
        NEW.order_version := OLD.order_version + 1;
    ELSE
        NEW.order_version := OLD.order_version;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION bnn_block_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.content IS DISTINCT FROM OLD.content OR NEW.version IS DISTINCT FROM OLD.version THEN
        NEW.version := nextval('block_revision_seq');
    ELSE
        NEW.version := OLD.version;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER bnn_block_revision BEFORE UPDATE ON blocks FOR EACH ROW EXECUTE FUNCTION bnn_block_revision();

CREATE FUNCTION bnn_attachment_block_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        UPDATE blocks SET version=nextval('block_revision_seq') WHERE id=OLD.block_id;
    END IF;
    IF TG_OP <> 'DELETE' AND (TG_OP='INSERT' OR NEW.block_id IS DISTINCT FROM OLD.block_id) THEN
        UPDATE blocks SET version=nextval('block_revision_seq') WHERE id=NEW.block_id;
    END IF;
    RETURN NULL;
END;
$$;
CREATE TRIGGER bnn_attachment_block_revision AFTER INSERT OR UPDATE OR DELETE ON attachments
FOR EACH ROW EXECUTE FUNCTION bnn_attachment_block_revision();

CREATE TABLE note_operation_requests (
    note_id UUID NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id UUID NOT NULL,
    request_hash BYTEA NOT NULL CHECK (octet_length(request_hash)=32),
    response JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(note_id,user_id,request_id)
);
CREATE INDEX note_operation_requests_user_idx ON note_operation_requests(user_id);


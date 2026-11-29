ALTER TABLE notes ADD COLUMN version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0);

CREATE FUNCTION bnn_note_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version := OLD.version + 1;
    NEW.updated_at := greatest(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    RETURN NEW;
END;
$$;

CREATE FUNCTION bnn_note_notify() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM pg_notify('bnn_note_changes', OLD.id::text);
    ELSE
        PERFORM pg_notify('bnn_note_changes', NEW.id::text);
    END IF;
    RETURN NULL;
END;
$$;

CREATE FUNCTION bnn_touch_related_notes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    previous_row jsonb;
    next_row jsonb;
    affected uuid[];
    target uuid;
BEGIN
    IF TG_OP <> 'INSERT' THEN previous_row := to_jsonb(OLD); END IF;
    IF TG_OP <> 'DELETE' THEN next_row := to_jsonb(NEW); END IF;
    IF TG_OP = 'UPDATE' AND
       (previous_row - 'updated_at') IS NOT DISTINCT FROM (next_row - 'updated_at') THEN
        RETURN NULL;
    END IF;

    IF TG_TABLE_NAME IN ('blocks', 'note_tags', 'note_collaborators') THEN
        affected := ARRAY[(previous_row->>'note_id')::uuid, (next_row->>'note_id')::uuid];
    ELSIF TG_TABLE_NAME = 'attachments' THEN
        SELECT array_agg(DISTINCT note_id) INTO affected FROM blocks
        WHERE id IN ((previous_row->>'block_id')::uuid, (next_row->>'block_id')::uuid);
    ELSIF TG_TABLE_NAME = 'tags' THEN
        SELECT array_agg(DISTINCT note_id) INTO affected FROM note_tags
        WHERE tag_id IN ((previous_row->>'id')::uuid, (next_row->>'id')::uuid);
    ELSIF TG_TABLE_NAME = 'notes' THEN
        IF TG_OP = 'UPDATE' AND
           previous_row->>'parent_note_id' IS NOT DISTINCT FROM next_row->>'parent_note_id' THEN
            RETURN NULL;
        END IF;
        affected := ARRAY[(previous_row->>'parent_note_id')::uuid, (next_row->>'parent_note_id')::uuid];
    END IF;

    FOR target IN SELECT id FROM notes WHERE id = ANY(affected) ORDER BY id FOR UPDATE LOOP
        UPDATE notes SET updated_at = clock_timestamp() WHERE id = target;
    END LOOP;
    RETURN NULL;
END;
$$;

CREATE TRIGGER bnn_note_revision BEFORE UPDATE ON notes
FOR EACH ROW EXECUTE FUNCTION bnn_note_revision();
CREATE TRIGGER bnn_note_notify AFTER INSERT OR UPDATE OR DELETE ON notes
FOR EACH ROW EXECUTE FUNCTION bnn_note_notify();
CREATE TRIGGER bnn_note_parent AFTER INSERT OR UPDATE OR DELETE ON notes
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_block_change AFTER INSERT OR UPDATE OR DELETE ON blocks
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_note_tag_change AFTER INSERT OR UPDATE OR DELETE ON note_tags
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_collaborator_change AFTER INSERT OR UPDATE OR DELETE ON note_collaborators
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_attachment_change AFTER INSERT OR UPDATE OR DELETE ON attachments
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_tag_change AFTER UPDATE ON tags
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_tag_delete BEFORE DELETE ON tags
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();

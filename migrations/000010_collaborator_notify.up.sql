DROP TRIGGER bnn_collaborator_change ON note_collaborators;

CREATE FUNCTION bnn_collaborator_notify() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM pg_notify('bnn_note_changes', OLD.note_id::text);
    ELSE
        PERFORM pg_notify('bnn_note_changes', NEW.note_id::text);
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER bnn_collaborator_change AFTER INSERT OR UPDATE OR DELETE ON note_collaborators
FOR EACH ROW EXECUTE FUNCTION bnn_collaborator_notify();
DROP TRIGGER bnn_collaborator_change ON note_collaborators;
DROP FUNCTION bnn_collaborator_notify();

CREATE TRIGGER bnn_collaborator_change AFTER INSERT OR UPDATE OR DELETE ON note_collaborators
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();
CREATE TRIGGER bnn_tag_delete BEFORE DELETE ON tags
FOR EACH ROW EXECUTE FUNCTION bnn_touch_related_notes();

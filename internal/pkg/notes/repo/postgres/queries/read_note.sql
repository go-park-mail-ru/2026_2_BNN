SELECT id, parent_note_id, created_by, title, header, cover_preset, cover_color, icon, created_at, updated_at, version
FROM notes
WHERE id = $1;
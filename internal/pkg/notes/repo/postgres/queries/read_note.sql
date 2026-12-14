SELECT id, parent_note_id, created_by, title, header, cover_preset, cover_color, icon, icon_preset, icon_color, icon_image, created_at, updated_at, version
FROM notes
WHERE id = $1;
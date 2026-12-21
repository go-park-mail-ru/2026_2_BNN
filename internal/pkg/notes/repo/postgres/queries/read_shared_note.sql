SELECT
    n.id,
    n.version,
    jsonb_build_object(
        'title', n.title,
        'icon', n.icon,
        'cover', CASE
            WHEN n.header <> '' THEN jsonb_build_object(
                'kind', 'image',
                'url', n.header
            )
            WHEN n.cover_preset <> '' THEN jsonb_build_object(
                'kind', 'preset',
                'preset_id', n.cover_preset,
                'color', n.cover_color
            )
            ELSE NULL
        END,
        'note_icon', CASE
            WHEN n.icon_image <> '' THEN jsonb_build_object(
                'kind', 'image',
                'url', n.icon_image
            )
            WHEN n.icon_preset <> '' THEN jsonb_build_object(
                'kind', 'preset',
                'id', n.icon_preset,
                'background', n.icon_color
            )
            ELSE NULL
        END,
        'blocks', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'type', CASE
                WHEN b.content->>'type' IN (
                    'heading', 'subtitle', 'bulleted', 'numbered',
                    'quote', 'checklist', 'image', 'file', 'subnote', 'table', 'code'
                ) THEN b.content->>'type'
                ELSE 'text'
            END,
            'text', CASE
                WHEN b.content->>'type' = 'subnote' THEN ''
                WHEN b.content->>'type' = 'table'
                     AND jsonb_typeof(b.content->'rows') = 'array'
                THEN COALESCE((
                    SELECT string_agg(
                        (SELECT string_agg(c.cell, ' | ' ORDER BY c.col)
                         FROM jsonb_array_elements_text(r.cells)
                              WITH ORDINALITY AS c(cell, col)),
                        E'\n' ORDER BY r.pos
                    )
                    FROM jsonb_array_elements(b.content->'rows')
                         WITH ORDINALITY AS r(cells, pos)
                    WHERE jsonb_typeof(r.cells) = 'array'
                ), '')
                WHEN jsonb_typeof(b.content->'text') = 'string'
                    THEN b.content->>'text'
                ELSE ''
            END,
            'checked', COALESCE(b.content->'checked' = 'true'::jsonb, false),
            'rows', CASE
                WHEN b.content->>'type' = 'table'
                     AND jsonb_typeof(b.content->'rows') = 'array'
                THEN b.content->'rows'
            END,
            'language', CASE
                WHEN b.content->>'type' = 'code'
                     AND jsonb_typeof(b.content->'language') = 'string'
                THEN b.content->>'language'
            END,
            'attachment_id', visible.id
        ) ORDER BY ordered.position)
        FROM unnest(n.block_ids) WITH ORDINALITY AS ordered(id, position)
        JOIN blocks b ON b.id = ordered.id AND b.note_id = n.id
        LEFT JOIN LATERAL (
            SELECT candidate.id, candidate.path
            FROM (
                SELECT a.id, a.path, count(*) OVER () AS matches
                FROM attachments a
                WHERE a.block_id = b.id
                  AND b.content->>'type' IN ('image', 'file')
                  AND (COALESCE(b.content->>'attachmentId', '') = ''
                       OR a.id::text = b.content->>'attachmentId')
            ) candidate
            WHERE candidate.matches = 1
        ) visible ON true
    ), '[]'::jsonb)
)
FROM note_shares s
JOIN notes n ON n.id = s.note_id
WHERE s.token_hash = $1 AND s.revoked_at IS NULL
  AND s.expires_at > statement_timestamp();

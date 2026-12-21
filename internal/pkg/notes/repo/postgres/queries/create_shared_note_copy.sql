INSERT INTO notes (
    id,
    created_by,
    title,
    header,
    cover_preset,
    cover_color,
    icon,
    icon_preset,
    icon_color,
    icon_image,
    block_ids
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9,
    $10,
    $11
);

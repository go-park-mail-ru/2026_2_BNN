UPDATE notes
SET block_ids = $2, updated_at = clock_timestamp()
WHERE id = $1
RETURNING version, order_version;

SELECT request_hash, response
FROM note_operation_requests
WHERE note_id = $1 AND user_id = $2 AND request_id = $3;

ALTER TABLE api_tokens ADD COLUMN expires_at TIMESTAMPTZ;

UPDATE api_tokens SET expires_at = now() + interval '90 days';

ALTER TABLE api_tokens ALTER COLUMN expires_at SET NOT NULL;
ALTER TABLE jobs ADD COLUMN request_key text
    CHECK (request_key ~ '^[A-Za-z0-9._-]{1,128}$');

CREATE UNIQUE INDEX jobs_owner_request_key ON jobs (owner_id, request_key)
    WHERE request_key IS NOT NULL;
CREATE INDEX jobs_active_credential ON jobs (owner_id, credential_id)
    WHERE status IN ('queued', 'running', 'cancelling');

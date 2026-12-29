LOCK TABLE jobs IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM jobs WHERE request_key IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot drop request keys while job receipts exist';
    END IF;
END $$;

DROP INDEX jobs_active_credential;
DROP INDEX jobs_owner_request_key;
ALTER TABLE jobs DROP COLUMN request_key;

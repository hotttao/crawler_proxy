-- Disposable rollback only, preserving all existing submission receipts.
DO $$
BEGIN
    LOCK TABLE jobs IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM jobs WHERE request_key IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot drop request keys while job receipts exist';
    END IF;
    DROP INDEX jobs_active_credential;
    DROP INDEX jobs_owner_request_key;
    ALTER TABLE jobs DROP COLUMN request_key;
END $$;

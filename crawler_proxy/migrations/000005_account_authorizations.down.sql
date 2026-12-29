-- Disposable migration tests only. Never turn consent-bound material into
-- legacy credentials or discard a pending user confirmation during rollback.
DO $$
BEGIN
    LOCK TABLE account_authorizations, credentials IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT FROM credentials WHERE intent_id IS NOT NULL)
       OR EXISTS (SELECT FROM account_authorizations WHERE pending_intent_id IS NOT NULL) THEN
        RAISE EXCEPTION 'account authorization data must be retained';
    END IF;
    ALTER TABLE credentials DROP CONSTRAINT complete_authorization,
        DROP COLUMN intent_id, DROP COLUMN account_ref, DROP COLUMN purposes, DROP COLUMN expires_at;
    DROP TABLE account_authorizations;
END $$;

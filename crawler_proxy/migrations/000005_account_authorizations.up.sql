-- The source row serializes confirmation, replacement and admission. Keep the
-- requested scope and expiry with the pending intent so a verifier cannot
-- broaden either between display and confirmation. No site secrets live here.
CREATE TABLE account_authorizations (
    owner_id text NOT NULL,
    device_id uuid NOT NULL,
    platform text NOT NULL,
    pending_intent_id uuid UNIQUE,
    confirm_before timestamptz,
    pending_purposes text[],
    pending_expires_at timestamptz,
    PRIMARY KEY (owner_id, device_id, platform),
    CHECK (num_nonnulls(pending_intent_id, confirm_before, pending_purposes, pending_expires_at) IN (0,4)),
    CHECK (cardinality(pending_purposes) > 0 AND confirm_before <= pending_expires_at)
);

-- No backfill: legacy ciphertext retains its original associated data and is
-- never treated as evidence of consent. A consumed intent names one receipt.
ALTER TABLE credentials
    ADD COLUMN intent_id uuid,
    ADD COLUMN account_ref text,
    ADD COLUMN purposes text[],
    ADD COLUMN expires_at timestamptz,
    ADD CONSTRAINT complete_authorization CHECK (
        num_nonnulls(intent_id, account_ref, purposes, expires_at) IN (0,4)
        AND (intent_id IS NULL OR (
            btrim(account_ref) <> '' AND cardinality(purposes) > 0
            AND array_position(purposes, NULL) IS NULL
            AND purposes <@ ARRAY['detail','search','comments']::text[]
            AND purposes && ARRAY['detail','search']::text[]
        ))
    );
CREATE UNIQUE INDEX credentials_intent ON credentials(intent_id) WHERE intent_id IS NOT NULL;
CREATE INDEX credentials_expiry ON credentials(expires_at) WHERE status='active' AND intent_id IS NOT NULL;

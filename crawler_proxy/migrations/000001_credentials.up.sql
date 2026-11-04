CREATE TABLE pairing_codes (
 code_hash text PRIMARY KEY,
 owner_id text NOT NULL,
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz
);
CREATE TABLE devices (
 id uuid PRIMARY KEY,
 owner_id text NOT NULL,
 token_hash text NOT NULL UNIQUE,
 status text NOT NULL CHECK (status IN ('active','revoked'))
);
CREATE TABLE credentials (
 id uuid PRIMARY KEY,
 owner_id text NOT NULL,
 device_id uuid NOT NULL REFERENCES devices(id),
 platform text NOT NULL,
 encrypted_cookie bytea NOT NULL,
 status text NOT NULL CHECK (status IN ('active','invalid','revoked')),
 updated_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX one_active_device_platform ON credentials(device_id,platform) WHERE status = 'active';
CREATE INDEX credentials_owner ON credentials(owner_id,platform);

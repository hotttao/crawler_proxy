-- Local uploads no longer depend on device authorization.
-- Preserve all credential payloads AND legacy device/pairing rows.
ALTER TABLE credentials DROP CONSTRAINT credentials_device_id_fkey;

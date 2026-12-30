-- Existing authorizations have no trustworthy confirmation time.
ALTER TABLE credentials ADD COLUMN confirmed_at timestamptz;

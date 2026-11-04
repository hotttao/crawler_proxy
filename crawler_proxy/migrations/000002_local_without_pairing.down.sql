-- Direct local uploads may introduce browser labels absent from the old table.
-- Create revoked placeholders without changing existing device records.
INSERT INTO devices (id,owner_id,token_hash,status)
 SELECT DISTINCT ON (c.device_id) c.device_id,c.owner_id,'restored-' || c.device_id::text,'revoked'
 FROM credentials c WHERE NOT EXISTS (SELECT 1 FROM devices d WHERE d.id = c.device_id)
 ORDER BY c.device_id;
ALTER TABLE credentials ADD CONSTRAINT credentials_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id);

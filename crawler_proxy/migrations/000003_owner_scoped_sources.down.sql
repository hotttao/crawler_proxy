DROP INDEX one_active_owner_browser_platform;
CREATE UNIQUE INDEX one_active_device_platform ON credentials(device_id,platform) WHERE status = 'active';

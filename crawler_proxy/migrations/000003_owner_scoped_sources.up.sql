DROP INDEX one_active_device_platform;
CREATE UNIQUE INDEX one_active_owner_browser_platform ON credentials(owner_id,device_id,platform) WHERE status = 'active';

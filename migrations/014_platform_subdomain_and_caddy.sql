-- 014_platform_subdomain_and_caddy.sql
-- Add configurable platform subdomain per tenant.

DELIMITER //
DROP PROCEDURE IF EXISTS migrate_platform_subdomain//
CREATE PROCEDURE migrate_platform_subdomain()
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = DATABASE()
          AND table_name = 'tenants'
          AND column_name = 'platform_subdomain'
    ) THEN
        ALTER TABLE tenants
            ADD COLUMN platform_subdomain VARCHAR(64) NULL AFTER slug;
    END IF;

    UPDATE tenants
    SET platform_subdomain = slug
    WHERE (platform_subdomain IS NULL OR platform_subdomain = '')
      AND slug IS NOT NULL
      AND slug <> '';

    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.statistics
        WHERE table_schema = DATABASE()
          AND table_name = 'tenants'
          AND index_name = 'idx_tenants_platform_subdomain'
    ) THEN
        CREATE UNIQUE INDEX idx_tenants_platform_subdomain
            ON tenants(platform_subdomain);
    END IF;
END//
DELIMITER ;

CALL migrate_platform_subdomain();
DROP PROCEDURE IF EXISTS migrate_platform_subdomain;

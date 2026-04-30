-- 025_hugo_engine_sync.sql
-- Background
-- ----------
-- ActivateTheme() never wrote theme_engine before this fix, so all tenants
-- default to 'go' even when they run Hugo themes on disk.
--
-- There are two categories to handle:
--
--   A. Marketplace themes whose engine_type is already 'hugo'
--      → sync directly from theme_marketplace (handles future themes too)
--
--   B. Tenants using a Hugo theme that lives on disk (not in marketplace, or
--      marketplace row still has engine_type='go' because it was seeded before
--      Hugo support was added).
--      → identified by known Hugo theme names; DBA should extend the list as
--        needed, or use the admin API (PUT /admin/tenants/:id/theme) to set
--        theme_engine='hugo' per tenant.
--
-- Category A — sync from marketplace engine_type
UPDATE tenant_theme_config ttc
JOIN   theme_marketplace   tm  ON tm.id = ttc.theme_id
SET    ttc.theme_engine = tm.engine_type
WHERE  tm.engine_type   IN ('hugo')       -- whitelist, not 'go'
  AND  ttc.theme_engine != tm.engine_type;

-- Category B — known Hugo theme names deployed on disk.
-- Add theme names here as needed; the list is intentionally conservative.
-- Theme names are the directory name under the server's themes root
-- (e.g. /data/themes/<name>/).
UPDATE tenant_theme_config
SET    theme_engine = 'hugo'
WHERE  theme_engine  = 'go'
  AND  theme_name   IN (
      'LookingGlass'
      -- add more Hugo theme names here, e.g.:
      -- 'hugo-paper', 'PaperMod', 'blowfish'
  );

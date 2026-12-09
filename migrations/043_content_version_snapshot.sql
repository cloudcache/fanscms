-- 043_content_version_snapshot.sql
--
-- Store a full editor-visible snapshot with each version so rollback can restore
-- metadata, visibility, pricing and taxonomy — previously only title/body/hash
-- were restorable.

ALTER TABLE `content_versions`
    ADD COLUMN `snapshot_json` JSON NULL AFTER `content_hash`;

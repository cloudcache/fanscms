-- 042_content_version_consistency.sql
--
-- Make (content_id, version) unique so content history can never contain two rows
-- for the same version (report: content version consistency). Historical data may
-- already hold duplicates from the three independent allocators that existed
-- before; keep the lowest id per (content_id, version) first.
--
-- Also reconcile contents.version with the highest recorded history version so the
-- single allocator (contents.version + 1) never collides with an existing row.

DELETE cv1 FROM `content_versions` cv1
JOIN `content_versions` cv2
  ON cv1.content_id = cv2.content_id
 AND cv1.version = cv2.version
 AND cv1.id > cv2.id;

UPDATE `contents` c
JOIN (
    SELECT content_id, MAX(version) AS mv
    FROM `content_versions`
    GROUP BY content_id
) v ON v.content_id = c.id
SET c.version = v.mv
WHERE v.mv > c.version;

ALTER TABLE `content_versions`
    ADD UNIQUE KEY `uk_content_versions_content_version` (`content_id`, `version`);

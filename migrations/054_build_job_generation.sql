-- 054_build_job_generation.sql
--
-- Monotonic generation for a build job. The API server bumps it each time a
-- queued job is merged with a newer enqueue, and the MQ message carries the
-- generation it was published with. Workers use it to discard a stale payload
-- that arrives or finishes after a newer build for the same job, preventing an
-- older snapshot from overwriting the live output.

ALTER TABLE `build_jobs`
    ADD COLUMN `generation` BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER `full_rebuild`;

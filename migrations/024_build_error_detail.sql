-- 024_build_error_detail.sql
-- Adds structured error_detail JSON to build_notifications so the creator
-- dashboard can render actionable, file-linked error messages instead of
-- plain-text "contact the author" blobs.

ALTER TABLE build_notifications
  ADD COLUMN error_detail JSON NULL
    COMMENT '结构化错误信息 (仅 type=failure 时有值)：category / title / file / line / snippet / hint / log_url'
  AFTER detail;

-- ============================================================
-- Migration 003: Creator System
-- Engine: InnoDB | Charset: utf8mb4 | MySQL 8.0+
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- Add creator fields to users
ALTER TABLE users ADD COLUMN is_creator BOOLEAN NOT NULL DEFAULT FALSE AFTER status;
ALTER TABLE users ADD COLUMN creator_verified_at TIMESTAMP NULL AFTER is_creator;

-- Add 'creator' role to roles seed (if not exists)
INSERT IGNORE INTO roles (name, description) VALUES ('creator', '创作者：可创建和管理自己的内容');

-- Creator applications
CREATE TABLE creator_applications (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  status ENUM('pending','approved','rejected') DEFAULT 'pending',
  application_text TEXT,
  portfolio_urls JSON,
  reviewer_id BIGINT NULL,
  review_note TEXT,
  reviewed_at TIMESTAMP NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
  INDEX idx_status (status),
  INDEX idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Creator invitations
CREATE TABLE creator_invitations (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  code VARCHAR(32) NOT NULL UNIQUE,
  created_by BIGINT NOT NULL,
  used_by BIGINT NULL,
  max_uses INT DEFAULT 1,
  use_count INT DEFAULT 0,
  expires_at TIMESTAMP NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (created_by) REFERENCES users(id),
  INDEX idx_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Follow system
CREATE TABLE follows (
  follower_id BIGINT NOT NULL,
  following_id BIGINT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (follower_id, following_id),
  FOREIGN KEY (follower_id) REFERENCES users(id) ON DELETE CASCADE,
  FOREIGN KEY (following_id) REFERENCES users(id) ON DELETE CASCADE,
  INDEX idx_following (following_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- User stats for auto-promotion
CREATE TABLE user_stats (
  user_id BIGINT PRIMARY KEY,
  follower_count INT DEFAULT 0,
  following_count INT DEFAULT 0,
  post_count INT DEFAULT 0,
  total_likes_received INT DEFAULT 0,
  total_views INT DEFAULT 0,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Creator promotion config entries
INSERT INTO site_configs (config_key, config_value, value_type, description) VALUES
('creator_promotion_enabled', 'false', 'bool', '是否开启创作者自动晋升'),
('creator_promotion_mode', 'all', 'string', '晋升条件模式: any=满足任一, all=满足所有'),
('creator_promotion_min_followers', '10', 'int', '最低粉丝数'),
('creator_promotion_min_likes', '50', 'int', '最低获赞数'),
('creator_promotion_min_posts', '5', 'int', '最低发帖数'),
('creator_promotion_min_account_age_days', '30', 'int', '最低账号天数'),
('creator_promotion_auto_approve', 'false', 'bool', '满足条件后是否自动晋升(否则需审批)');

SET FOREIGN_KEY_CHECKS = 1;

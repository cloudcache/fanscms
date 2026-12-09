-- 027: Add show_in_menu flag to categories
-- Allows creators to hide categories from the auto-generated navigation menu
-- without deleting the category itself.
ALTER TABLE categories ADD COLUMN show_in_menu TINYINT(1) NOT NULL DEFAULT 1;

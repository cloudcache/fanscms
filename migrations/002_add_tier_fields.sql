ALTER TABLE subscription_products ADD COLUMN tier VARCHAR(64) NOT NULL DEFAULT '' AFTER access_grant;
ALTER TABLE subscriptions ADD COLUMN tier VARCHAR(64) NOT NULL DEFAULT '' AFTER external_sub_id;

-- MySQL dump 10.13  Distrib 9.6.0, for macos14.8 (arm64)
--
-- Host: localhost    Database: cms
-- ------------------------------------------------------
-- Server version	9.6.0

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;
SET @MYSQLDUMP_TEMP_LOG_BIN = @@SESSION.SQL_LOG_BIN;
SET @@SESSION.SQL_LOG_BIN= 0;

--
-- GTID state at the beginning of the backup 
--

SET @@GLOBAL.GTID_PURGED=/*!80000 '+'*/ '0a91e77e-273e-11f1-8454-4f17855724b0:1-738';

--
-- Table structure for table `audit_logs`
--

DROP TABLE IF EXISTS `audit_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `audit_logs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `operator_id` bigint DEFAULT NULL,
  `action` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resource_type` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resource_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `old_value` json DEFAULT NULL,
  `new_value` json DEFAULT NULL,
  `ip_address` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_audit_logs_operator_id` (`operator_id`),
  KEY `idx_audit_logs_action` (`action`),
  KEY `idx_audit_logs_resource` (`resource_type`,`resource_id`),
  KEY `idx_audit_logs_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `audit_logs`
--

LOCK TABLES `audit_logs` WRITE;
/*!40000 ALTER TABLE `audit_logs` DISABLE KEYS */;
/*!40000 ALTER TABLE `audit_logs` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `build_jobs`
--

DROP TABLE IF EXISTS `build_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `build_jobs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `status` enum('queued','running','success','failed','cancelled','mq_failed') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'queued',
  `priority` tinyint unsigned NOT NULL DEFAULT '5' COMMENT '1=最高(rollback), 3=发布, 5=模板/主题, 8=全量重建',
  `reason` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'publish|template_edit|theme_change|full_rebuild|rollback|git_push|manual_sync|scheduled_sync',
  `git_mode` enum('local','remote') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'local',
  `commit_hash` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '要构建的 commit (local 模式)',
  `git_repo_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'clone 地址 (remote 模式)',
  `git_branch` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '分支名 (remote 模式)',
  `content_ids` json DEFAULT NULL COMMENT 'null=全量重建, [id,...]=增量',
  `full_rebuild` tinyint(1) NOT NULL DEFAULT '0',
  `generation` bigint unsigned NOT NULL DEFAULT '1' COMMENT '同 job 合并时递增，用于丢弃过期构建消息',
  `worker_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'hostname:pid',
  `started_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `duration_ms` int unsigned DEFAULT NULL,
  `pages_built` int unsigned DEFAULT '0',
  `output_commit` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '构建使用的实际 commit',
  `error_log` text COLLATE utf8mb4_unicode_ci COMMENT '错误详情',
  `error_file` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '出错的文件路径',
  `error_line` int unsigned DEFAULT NULL COMMENT '出错的行号',
  `retry_count` tinyint unsigned NOT NULL DEFAULT '0',
  `max_retry` tinyint unsigned NOT NULL DEFAULT '3',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_bj_tenant_status` (`tenant_id`,`status`,`created_at` DESC),
  KEY `idx_bj_tenant_success` (`tenant_id`,`status`,`finished_at` DESC),
  KEY `idx_bj_status_created` (`status`,`created_at`),
  CONSTRAINT `fk_bj_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `build_jobs`
--

LOCK TABLES `build_jobs` WRITE;
/*!40000 ALTER TABLE `build_jobs` DISABLE KEYS */;
INSERT INTO `build_jobs` VALUES (1,1,'queued',3,'import_execute','local',NULL,NULL,NULL,NULL,1,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,0,3,'2026-04-05 17:18:32.406','2026-04-08 15:06:13.405'),(2,2,'queued',5,'theme_change','local',NULL,NULL,NULL,NULL,1,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,0,3,'2026-04-08 14:50:50.139','2026-04-08 15:59:17.576');
/*!40000 ALTER TABLE `build_jobs` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `build_notifications`
--

DROP TABLE IF EXISTS `build_notifications`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `build_notifications` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `build_id` bigint unsigned NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `detail` text COLLATE utf8mb4_unicode_ci COMMENT '含文件名、行号、错误描述',
  `is_read` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_bn_tenant_unread` (`tenant_id`,`is_read`,`created_at` DESC),
  KEY `fk_bn_build` (`build_id`),
  CONSTRAINT `fk_bn_build` FOREIGN KEY (`build_id`) REFERENCES `build_jobs` (`id`),
  CONSTRAINT `fk_bn_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `build_notifications`
--

LOCK TABLES `build_notifications` WRITE;
/*!40000 ALTER TABLE `build_notifications` DISABLE KEYS */;
/*!40000 ALTER TABLE `build_notifications` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `caddy_apply_log`
--

DROP TABLE IF EXISTS `caddy_apply_log`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `caddy_apply_log` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `caddy_site_state_id` bigint unsigned DEFAULT NULL,
  `action` enum('create','update','delete','reconcile','startup') COLLATE utf8mb4_unicode_ci NOT NULL,
  `result` enum('success','failed','rollback') COLLATE utf8mb4_unicode_ci NOT NULL,
  `caddy_validate_ok` tinyint(1) NOT NULL DEFAULT '0',
  `caddy_reload_ok` tinyint(1) NOT NULL DEFAULT '0',
  `detail_json` json DEFAULT NULL,
  `error_message` text COLLATE utf8mb4_unicode_ci,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_caddy_apply_log_site` (`caddy_site_state_id`),
  KEY `idx_caddy_apply_log_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `caddy_apply_log`
--

LOCK TABLES `caddy_apply_log` WRITE;
/*!40000 ALTER TABLE `caddy_apply_log` DISABLE KEYS */;
/*!40000 ALTER TABLE `caddy_apply_log` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `caddy_site_state`
--

DROP TABLE IF EXISTS `caddy_site_state`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `caddy_site_state` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `source_type` enum('platform_subdomain','custom_domain') COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` bigint unsigned DEFAULT NULL,
  `tenant_domain_id` bigint unsigned DEFAULT NULL,
  `rendered_domain` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `normalized_domain` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `root_path` varchar(1024) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `desired_present` tinyint(1) NOT NULL DEFAULT '1',
  `desired_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `applied_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `generation` bigint unsigned NOT NULL DEFAULT '0',
  `last_applied_generation` bigint unsigned NOT NULL DEFAULT '0',
  `last_apply_result` enum('unknown','success','failed','rollback') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'unknown',
  `last_error` text COLLATE utf8mb4_unicode_ci,
  `last_applied_at` datetime(3) DEFAULT NULL,
  `platform_tenant_id` bigint unsigned GENERATED ALWAYS AS ((case when (`source_type` = _utf8mb4'platform_subdomain') then `tenant_id` else NULL end)) VIRTUAL,
  `custom_domain_ref` bigint unsigned GENERATED ALWAYS AS ((case when (`source_type` = _utf8mb4'custom_domain') then `tenant_domain_id` else NULL end)) VIRTUAL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_caddy_site_state_domain` (`normalized_domain`),
  UNIQUE KEY `uk_caddy_site_state_platform` (`platform_tenant_id`),
  UNIQUE KEY `uk_caddy_site_state_custom` (`custom_domain_ref`),
  KEY `idx_caddy_site_state_tenant` (`tenant_id`),
  KEY `idx_caddy_site_state_td` (`tenant_domain_id`),
  KEY `idx_caddy_site_state_desired` (`desired_present`),
  KEY `idx_caddy_site_state_apply_result` (`last_apply_result`),
  CONSTRAINT `chk_caddy_site_state_source_ref` CHECK ((((`source_type` = _utf8mb4'platform_subdomain') and (`tenant_id` is not null) and (`tenant_domain_id` is null)) or ((`source_type` = _utf8mb4'custom_domain') and (`tenant_id` is not null) and (`tenant_domain_id` is not null))))
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `caddy_site_state`
--

LOCK TABLES `caddy_site_state` WRITE;
/*!40000 ALTER TABLE `caddy_site_state` DISABLE KEYS */;
INSERT INTO `caddy_site_state` (`id`, `source_type`, `tenant_id`, `tenant_domain_id`, `rendered_domain`, `normalized_domain`, `root_path`, `desired_present`, `desired_hash`, `applied_hash`, `generation`, `last_applied_generation`, `last_apply_result`, `last_error`, `last_applied_at`, `created_at`, `updated_at`) VALUES (1,'platform_subdomain',2,NULL,NULL,NULL,NULL,1,NULL,NULL,1,0,'unknown',NULL,NULL,'2026-04-14 09:07:44.062','2026-04-14 09:07:44.062'),(2,'platform_subdomain',1,NULL,NULL,NULL,NULL,1,NULL,NULL,1,0,'unknown',NULL,NULL,'2026-04-14 09:07:44.062','2026-04-14 09:07:44.062');
/*!40000 ALTER TABLE `caddy_site_state` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `capability_catalog`
--

DROP TABLE IF EXISTS `capability_catalog`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `capability_catalog` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `code` varchar(128) NOT NULL,
  `name` varchar(128) NOT NULL,
  `layer` enum('menu','data','action') NOT NULL,
  `resource` varchar(64) NOT NULL,
  `operation` varchar(64) NOT NULL,
  `scope` enum('self','tenant','global','all') DEFAULT NULL,
  `quota_key` varchar(64) DEFAULT NULL,
  `description` text,
  `status` enum('active','inactive') NOT NULL DEFAULT 'active',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_capability_code` (`code`),
  KEY `idx_capability_layer_resource` (`layer`,`resource`),
  KEY `idx_capability_status` (`status`)
) ENGINE=InnoDB AUTO_INCREMENT=99 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `capability_catalog`
--

LOCK TABLES `capability_catalog` WRITE;
/*!40000 ALTER TABLE `capability_catalog` DISABLE KEYS */;
INSERT INTO `capability_catalog` VALUES (1,'menu.creator.contents.list','创作者内容列表菜单','menu','creator_menu','view','tenant',NULL,'显示内容管理入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(2,'menu.creator.taxonomy','分类标签菜单','menu','creator_menu','view','tenant',NULL,'显示分类与标签入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(3,'menu.creator.settings.design','外观设计菜单','menu','creator_menu','view','tenant',NULL,'显示外观设计入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(4,'menu.creator.settings.navigation','导航菜单设置菜单','menu','creator_menu','view','tenant',NULL,'显示导航设置入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(5,'menu.creator.settings.domain','域名管理菜单','menu','creator_menu','view','tenant','custom_domains','显示域名管理入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(6,'menu.creator.settings.billing','套餐管理菜单','menu','creator_menu','view','tenant',NULL,'显示套餐管理入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(7,'menu.creator.settings.payment','支付设置菜单','menu','creator_menu','view','tenant','custom_payment','显示支付设置入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(8,'menu.creator.themes.marketplace','主题市场菜单','menu','creator_menu','view','tenant','paid_themes','显示主题市场入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(9,'menu.creator.visitor_plans','访客订阅菜单','menu','creator_menu','view','tenant','visitor_plans','显示访客订阅入口','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(10,'action.domain.create','创建域名','action','domain','create','tenant','custom_domains','创建自定义域名','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(11,'action.domain.delete','删除域名','action','domain','delete','tenant','custom_domains','删除自定义域名','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(12,'action.domain.verify','验证域名','action','domain','verify','tenant','custom_domains','验证域名解析','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(13,'action.design.update','更新外观设计','action','design','update','tenant',NULL,'更新主题参数与自定义样式','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(14,'action.navigation.update','更新导航','action','navigation','update','tenant',NULL,'更新站点导航','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(15,'action.payment.custom_config','配置自定义支付','action','payment','update','tenant','custom_payment','配置 Stripe/PayPal/X402','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(16,'action.theme.install_paid','安装付费主题','action','theme','install_paid','tenant','paid_themes','安装付费主题','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(17,'action.visitor_plan.create','创建访客订阅计划','action','visitor_plan','create','tenant','visitor_plans','创建访客计划','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(18,'action.visitor_plan.update','更新访客订阅计划','action','visitor_plan','update','tenant','visitor_plans','更新访客计划','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(19,'action.visitor_plan.delete','删除访客订阅计划','action','visitor_plan','delete','tenant','visitor_plans','删除访客计划','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(20,'action.build.priority','优先构建','action','build','priority','tenant','priority_build','触发优先构建','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(21,'data.content.read.tenant','读取租户内容数据','data','content','read','tenant',NULL,'访问租户内容数据','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(22,'data.domain.read.tenant','读取租户域名数据','data','domain','read','tenant',NULL,'访问租户域名数据','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(23,'data.payment_settings.read.tenant','读取租户支付设置','data','payment_settings','read','tenant',NULL,'访问租户支付设置','active','2026-04-08 04:35:55','2026-04-08 04:35:55'),(47,'menu.creator.templates','模板编辑菜单','menu','creator_menu','view','tenant',NULL,'显示模板编辑入口','active','2026-04-08 04:40:55','2026-04-08 04:40:55'),(48,'action.template.read','读取模板','action','template','read','tenant',NULL,'读取主题模板文件','active','2026-04-08 04:40:55','2026-04-08 04:40:55'),(49,'action.template.write','写入模板','action','template','write','tenant',NULL,'写入主题模板文件','active','2026-04-08 04:40:55','2026-04-08 04:40:55'),(76,'menu.creator.imports','导入工具菜单','menu','creator_menu','view','tenant',NULL,'显示导入工具入口','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(77,'action.import.create','创建导入任务','action','import','create','tenant',NULL,'创建导入任务','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(78,'action.import.preflight','导入预检','action','import','preflight','tenant',NULL,'执行导入预检','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(79,'action.import.execute','执行导入','action','import','execute','tenant',NULL,'执行导入任务','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(80,'action.import.cancel','取消导入','action','import','cancel','tenant',NULL,'取消导入任务','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(81,'action.import.rollback','回滚导入','action','import','rollback','tenant',NULL,'回滚导入任务','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(82,'data.import.read.tenant','读取导入任务','data','import','read','tenant',NULL,'读取导入任务数据','active','2026-04-08 05:30:40','2026-04-08 05:30:40'),(97,'menu.creator.settings.localization','多语言设置菜单','menu','creator_menu','view','tenant','multi_language','显示多语言设置入口','active','2026-04-09 01:00:53','2026-04-09 01:00:53'),(98,'action.site.localization.update','更新站点多语言配置','action','site','update_localization','tenant','multi_language','更新 default_language/auto_detect/home_slugs','active','2026-04-09 01:00:53','2026-04-09 01:00:53');
/*!40000 ALTER TABLE `capability_catalog` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `categories`
--

DROP TABLE IF EXISTS `categories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `categories` (
  `id` int NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT '0',
  `name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `slug` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_id` int DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `sort_order` int NOT NULL DEFAULT '0',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_cat_slug` (`tenant_id`,`slug`),
  KEY `idx_categories_parent_id` (`parent_id`),
  KEY `idx_categories_tenant` (`tenant_id`),
  CONSTRAINT `fk_categories_parent` FOREIGN KEY (`parent_id`) REFERENCES `categories` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `categories`
--

LOCK TABLES `categories` WRITE;
/*!40000 ALTER TABLE `categories` DISABLE KEYS */;
INSERT INTO `categories` VALUES (1,1,'Ai','ai',NULL,NULL,0,'2026-03-24 14:31:43'),(2,1,'DB','db',NULL,NULL,0,'2026-03-24 14:31:58'),(3,0,'技术','tech',NULL,'技术文章',0,'2026-04-06 18:13:31'),(4,1,'美女','teen',NULL,NULL,0,'2026-04-08 10:07:06');
/*!40000 ALTER TABLE `categories` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `comments`
--

DROP TABLE IF EXISTS `comments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `comments` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT '0',
  `content_id` bigint NOT NULL,
  `user_id` bigint DEFAULT NULL,
  `guest_name` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `guest_email` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `body` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` enum('pending','approved','rejected','spam','deleted') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `parent_id` bigint DEFAULT NULL,
  `ip_address` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_comments_content_id` (`content_id`),
  KEY `idx_comments_parent_id` (`parent_id`),
  KEY `fk_comments_user` (`user_id`),
  KEY `idx_comments_tenant` (`tenant_id`),
  CONSTRAINT `fk_comments_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_comments_parent` FOREIGN KEY (`parent_id`) REFERENCES `comments` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_comments_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `comments`
--

LOCK TABLES `comments` WRITE;
/*!40000 ALTER TABLE `comments` DISABLE KEYS */;
INSERT INTO `comments` VALUES (1,0,6,1,NULL,NULL,'9999999','approved',NULL,'::1','2026-03-30 10:06:29','2026-04-04 09:39:31');
/*!40000 ALTER TABLE `comments` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `content_categories`
--

DROP TABLE IF EXISTS `content_categories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `content_categories` (
  `content_id` bigint NOT NULL,
  `category_id` int NOT NULL,
  PRIMARY KEY (`content_id`,`category_id`),
  KEY `fk_content_categories_category` (`category_id`),
  CONSTRAINT `fk_content_categories_category` FOREIGN KEY (`category_id`) REFERENCES `categories` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_content_categories_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `content_categories`
--

LOCK TABLES `content_categories` WRITE;
/*!40000 ALTER TABLE `content_categories` DISABLE KEYS */;
INSERT INTO `content_categories` VALUES (1,1),(2,1),(6,2),(10,4);
/*!40000 ALTER TABLE `content_categories` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `content_purchases`
--

DROP TABLE IF EXISTS `content_purchases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `content_purchases` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `content_id` bigint unsigned NOT NULL,
  `user_id` bigint unsigned NOT NULL,
  `order_id` bigint unsigned DEFAULT NULL,
  `amount` decimal(10,2) NOT NULL,
  `currency` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT 'CNY',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'completed',
  `purchased_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_content_user` (`tenant_id`,`content_id`,`user_id`),
  KEY `idx_cp_user` (`user_id`,`tenant_id`),
  CONSTRAINT `fk_cp_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `content_purchases`
--

LOCK TABLES `content_purchases` WRITE;
/*!40000 ALTER TABLE `content_purchases` DISABLE KEYS */;
/*!40000 ALTER TABLE `content_purchases` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `content_tags`
--

DROP TABLE IF EXISTS `content_tags`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `content_tags` (
  `content_id` bigint NOT NULL,
  `tag_id` int NOT NULL,
  PRIMARY KEY (`content_id`,`tag_id`),
  KEY `fk_content_tags_tag` (`tag_id`),
  CONSTRAINT `fk_content_tags_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_content_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `content_tags`
--

LOCK TABLES `content_tags` WRITE;
/*!40000 ALTER TABLE `content_tags` DISABLE KEYS */;
INSERT INTO `content_tags` VALUES (1,1),(2,1);
/*!40000 ALTER TABLE `content_tags` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `content_versions`
--

DROP TABLE IF EXISTS `content_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `content_versions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `content_id` bigint NOT NULL,
  `version` int NOT NULL,
  `title` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `block_file_path` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `content_hash` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `commit_hash` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `editor_id` bigint DEFAULT NULL,
  `change_note` varchar(256) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_content_versions_content` (`content_id`,`version`),
  KEY `fk_content_versions_editor` (`editor_id`),
  CONSTRAINT `fk_content_versions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_content_versions_editor` FOREIGN KEY (`editor_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=19 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `content_versions`
--

LOCK TABLES `content_versions` WRITE;
/*!40000 ALTER TABLE `content_versions` DISABLE KEYS */;
INSERT INTO `content_versions` VALUES (1,2,1,'1112222','markdown/624782b8-19c6-40f0-9aae-49e5f9ea48db/v1.md','c24271d89abd6713e4d18a4bd9f355089e5d436cafe23761e070c0ca7f59f174',NULL,1,'','2026-03-24 22:38:20'),(2,3,1,'Test Article','markdown/1647272d-c004-4607-8d7d-55f43d7d4bf9/v1.md','5180917731672c02765287e82261757ffee70826c1e7d7e429c2fd4e7ceb0043',NULL,1,'','2026-03-24 22:38:56'),(3,4,1,'Fixed Article','markdown/88d30b67-8dd8-457f-9111-cff2e7d04000/v1.md','af3759b1fa0612e0d1b5f4959fd18663bf217bb867cee68860001de83a774ef1',NULL,1,'','2026-03-25 12:23:18'),(4,3,2,'Test Article','markdown/1647272d-c004-4607-8d7d-55f43d7d4bf9/v2.md','e78e70b9ebb8f9b49944c9e022c3727afeb731415cf48659d8245213f34f7ffb',NULL,1,'','2026-03-29 19:25:30'),(5,6,1,'99999992','markdown/c66592e9-0d53-4370-ac20-c7dab757472e/v1.md','28251891c843dfaa83544a82d58622c7e3e828f263359ad8d90c4811d061efaa',NULL,1,'','2026-03-30 10:04:18'),(6,7,1,'啪啪啪','markdown/f3cd2d17-36f5-4e34-aaaf-6be6c844e627/v1.md','bcaf5e190bc4274c3235c16fa8d201af29932101921419a045d2a6bd1783810f',NULL,1,'','2026-04-04 09:19:47'),(7,8,1,'ddddddd','markdown/a2228723-9203-41e0-831b-81dee9dc5324/v1.md','021f1836021b7762c8c9fe3bb475b7d3e65b7deae4cdb0528682c0bb0115152b',NULL,1,'','2026-04-05 00:42:01'),(8,9,1,'2121212222','markdown/0e8058b6-a737-41f3-bc85-459f91f0553c/v1.md','74a7e9ac9af088ac510377ebfbc3fbda9e39398fe55f88b27fd8a933f0338476',NULL,1,'','2026-04-05 17:18:31'),(9,11,1,'LookingGlass 平台介绍','markdown/cb42fd50-2a18-45e8-85d9-fd212dcdc7b5/v1.md','f28e2c7e9a27b8b00ed116624d8d1a9d88525d6b24da0803932b5efb1d13f9d9',NULL,8,'','2026-04-08 14:51:44'),(10,12,1,'创作者计划与权益','markdown/7f932f0c-c0c6-4410-97c4-140506eef765/v1.md','0b00b3dd97c660b5d8e3d7540ba513c7fe28360c9114c31b3ebbb111a9272fcc',NULL,8,'','2026-04-08 14:51:44'),(11,13,1,'编辑器能力说明','markdown/3c3aabad-77d6-4fa3-a365-1dd03b7b7f4f/v1.md','307607dd3c830364d678d394d811694f6f7f6f37c0e9935d26b548e1c8393ec4',NULL,8,'','2026-04-08 14:51:44'),(12,14,1,'平台特色功能','markdown/00e2e7a1-b0b1-4e9c-a8b2-7703188a7999/v1.md','aabb9934547c5f30b4ef03a10bd352a0dee60fa334813826db78dfbcce926771',NULL,8,'','2026-04-08 14:51:44'),(13,15,1,'迁移指南','markdown/8721d9d8-26e3-433d-acad-e359469b3b77/v1.md','5fb5d6cdb07867de23910250eccb4ece17b7c37113cd19132bfd1c83988f89a1',NULL,8,'','2026-04-08 14:51:44'),(14,16,1,'LookingGlass Platform Overview','markdown/31e0e28a-18c7-4aae-a8a8-6392c984db57/v1.md','7301036bb68e82ed2fb817e458dd41fc4b3ade4021c033c9da9cafb49545ad70',NULL,8,'','2026-04-08 14:51:44'),(15,17,1,'Creator Plans & Benefits','markdown/9245f3e5-b84c-4a7f-b4ec-c4a84998382d/v1.md','94a2dfe58b85f9eac920da459bf29321197096edeb26dbae155d54593822d5a9',NULL,8,'','2026-04-08 14:51:44'),(16,18,1,'Editor Capabilities','markdown/a19cf921-7e31-42d3-acd2-89b65f0fba80/v1.md','414bc923f295027f12b88633aacf033665fc532224f57cf6470b58f14d25df66',NULL,8,'','2026-04-08 14:51:44'),(17,19,1,'Platform Features','markdown/c6819572-864e-4122-9339-127558205542/v1.md','3d3b6b718d81e3ae71549f2fcb96987e2957f4810a001d149e55cbfbb65e25e8',NULL,8,'','2026-04-08 14:51:44'),(18,20,1,'Migration Guide','markdown/3ef89110-3c2c-4131-bee8-b4ec333143fb/v1.md','1daa1b7eecd4720b6d79c94976995b010023d1c2d45b510cdd5b64457db4f1a0',NULL,8,'','2026-04-08 14:51:44');
/*!40000 ALTER TABLE `content_versions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `contents`
--

DROP TABLE IF EXISTS `contents`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `contents` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` bigint unsigned NOT NULL DEFAULT '0',
  `title` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `slug` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `excerpt` text COLLATE utf8mb4_unicode_ci,
  `cover_image_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `author_id` bigint NOT NULL,
  `type` enum('post','page','article','creator_content','custom') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'post',
  `status` enum('draft','review','scheduled','published','archived','hidden','deleted') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `render_mode` enum('static','dynamic','hybrid','markdown') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'markdown',
  `visibility` enum('public','login_required','subscribed','subscribers_only','subscription_required','tier_required','purchased','hidden') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'public',
  `admin_note` text COLLATE utf8mb4_unicode_ci COMMENT '管理员隐藏/关闭理由 (创作者可见)',
  `access_policy` json DEFAULT NULL,
  `pricing_rule` json DEFAULT NULL,
  `single_price` decimal(10,2) DEFAULT NULL,
  `single_currency` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT 'CNY',
  `block_file_path` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `content_hash` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `language` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'zh',
  `version` int unsigned NOT NULL DEFAULT '1',
  `seo_meta` json DEFAULT NULL,
  `published_at` datetime DEFAULT NULL,
  `scheduled_at` datetime DEFAULT NULL,
  `expired_at` datetime DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_contents_uuid` (`uuid`),
  UNIQUE KEY `uk_tenant_slug` (`tenant_id`,`slug`),
  KEY `idx_contents_author_id` (`author_id`),
  KEY `idx_contents_type` (`type`),
  KEY `idx_contents_status` (`status`),
  KEY `idx_contents_visibility` (`visibility`),
  KEY `idx_contents_published_at` (`published_at`),
  KEY `idx_contents_created_at` (`created_at`),
  KEY `idx_contents_tenant` (`tenant_id`),
  CONSTRAINT `fk_contents_author` FOREIGN KEY (`author_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=21 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `contents`
--

LOCK TABLES `contents` WRITE;
/*!40000 ALTER TABLE `contents` DISABLE KEYS */;
INSERT INTO `contents` VALUES (1,'0f8ad4e5-876d-41a5-b977-3c03f06de796',1,'111111111','111111111','1111111',NULL,1,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY',NULL,NULL,'zh-CN',1,NULL,'2026-03-24 22:40:37',NULL,NULL,'2026-03-24 14:45:07','2026-03-26 12:36:47',NULL),(2,'624782b8-19c6-40f0-9aae-49e5f9ea48db',1,'1112222','1112222','1112222',NULL,2,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/624782b8-19c6-40f0-9aae-49e5f9ea48db/v2.md','8a8936128c1a1fcf62fa4979732af1cb875e660749f9c8e30330b19dc68b149f','zh-CN',1,NULL,'2026-03-24 14:47:22',NULL,NULL,'2026-03-24 14:46:19','2026-03-26 12:36:47',NULL),(3,'1647272d-c004-4607-8d7d-55f43d7d4bf9',1,'Test Article','test-article',NULL,NULL,1,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/1647272d-c004-4607-8d7d-55f43d7d4bf9/v3.md','e78e70b9ebb8f9b49944c9e022c3727afeb731415cf48659d8245213f34f7ffb','zh-CN',1,NULL,'2026-03-29 19:25:32',NULL,NULL,'2026-03-24 22:38:38','2026-03-29 19:25:54',NULL),(4,'88d30b67-8dd8-457f-9111-cff2e7d04000',1,'Fixed Article','fixed-article',NULL,NULL,1,'article','published','markdown','public',NULL,NULL,NULL,NULL,'CNY','markdown/88d30b67-8dd8-457f-9111-cff2e7d04000/v1.md','af3759b1fa0612e0d1b5f4959fd18663bf217bb867cee68860001de83a774ef1','zh',1,NULL,'2026-03-25 13:06:39',NULL,NULL,'2026-03-25 12:23:18','2026-03-26 12:36:47',NULL),(5,'a91e02ac-99d4-4590-b697-95a70b581d21',1,'Test Subscription','test-subscription',NULL,NULL,1,'article','draft','static','subscription_required',NULL,NULL,NULL,NULL,'CNY',NULL,NULL,'zh',1,NULL,NULL,NULL,NULL,'2026-03-29 23:03:03','2026-03-29 23:03:03',NULL),(6,'c66592e9-0d53-4370-ac20-c7dab757472e',1,'99999992','99999992','9999999',NULL,1,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/c66592e9-0d53-4370-ac20-c7dab757472e/v1.md','28251891c843dfaa83544a82d58622c7e3e828f263359ad8d90c4811d061efaa','zh-CN',1,NULL,'2026-03-30 10:05:36',NULL,NULL,'2026-03-30 10:04:01','2026-03-30 10:05:36',NULL),(7,'f3cd2d17-36f5-4e34-aaaf-6be6c844e627',1,'啪啪啪','untitled',NULL,NULL,1,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/f3cd2d17-36f5-4e34-aaaf-6be6c844e627/v1.md','bcaf5e190bc4274c3235c16fa8d201af29932101921419a045d2a6bd1783810f','zh-CN',1,NULL,'2026-04-04 09:29:54',NULL,NULL,'2026-04-04 09:19:42','2026-04-04 09:29:54',NULL),(8,'a2228723-9203-41e0-831b-81dee9dc5324',1,'ddddddd','ddddddd',NULL,NULL,1,'article','draft','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/a2228723-9203-41e0-831b-81dee9dc5324/v2.md','021f1836021b7762c8c9fe3bb475b7d3e65b7deae4cdb0528682c0bb0115152b','zh-CN',1,NULL,NULL,NULL,NULL,'2026-04-05 00:41:54','2026-04-05 00:42:54',NULL),(9,'0e8058b6-a737-41f3-bc85-459f91f0553c',1,'2121212222','2121212222','2121212222',NULL,1,'article','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/0e8058b6-a737-41f3-bc85-459f91f0553c/v1.md','74a7e9ac9af088ac510377ebfbc3fbda9e39398fe55f88b27fd8a933f0338476','zh-CN',1,NULL,'2026-04-05 17:18:32',NULL,NULL,'2026-04-05 17:18:14','2026-04-05 17:18:32',NULL),(10,'04119c7f-5016-4cec-b4d5-08dc995d5025',1,'sexy japanese yoga teen','sexy-japanese-yoga-teen',NULL,NULL,1,'post','published','static','public',NULL,NULL,NULL,NULL,'CNY',NULL,NULL,'zh-CN',1,NULL,'2026-04-08 10:09:37',NULL,NULL,'2026-04-08 10:09:33','2026-04-08 10:09:37',NULL),(11,'cb42fd50-2a18-45e8-85d9-fd212dcdc7b5',2,'LookingGlass åˆ›ä½œè€…å¹³å°','home-zh','æž„å»ºå±žäºŽä½ çš„åˆ›ä½œè€…ç»æµŽã€‚è‡ªæ‰˜ç®¡çš„åˆ›ä½œè€…å†…å®¹ç®¡ç†ä¸Žå˜çŽ°å¹³å°ï¼Œä»Žå†…å®¹ç¼–è¾‘åˆ°è®¢é˜…å˜çŽ°çš„å®Œæ•´é“¾è·¯ã€‚',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/cb42fd50-2a18-45e8-85d9-fd212dcdc7b5/v1.md','f28e2c7e9a27b8b00ed116624d8d1a9d88525d6b24da0803932b5efb1d13f9d9','zh-CN',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:50:50','2026-04-14 09:14:14',NULL),(12,'7f932f0c-c0c6-4410-97c4-140506eef765',2,'åˆ›ä½œè€…è®¡åˆ’','plans-zh','Free / Pro / Business ä¸‰æ¡£åˆ›ä½œè€…è®¡åˆ’å¯¹æ¯”ï¼Œæ”¯æŒä»˜è´¹å†…å®¹ã€è®¢é˜…å˜çŽ°ã€è‡ªå®šä¹‰åŸŸåã€‚',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/7f932f0c-c0c6-4410-97c4-140506eef765/v1.md','0b00b3dd97c660b5d8e3d7540ba513c7fe28360c9114c31b3ebbb111a9272fcc','zh-CN',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(13,'3c3aabad-77d6-4fa3-a365-1dd03b7b7f4f',2,'ç¼–è¾‘å™¨èƒ½åŠ›','editor-zh','Markdown ç¼–è¾‘ + ç‰ˆæœ¬ç®¡ç† + ä»˜è´¹å†…å®¹æ ‡è®° + çŸ­ä»£ç ï¼Œå®Œæ•´çš„å‘å¸ƒæµæ°´çº¿ã€‚',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/3c3aabad-77d6-4fa3-a365-1dd03b7b7f4f/v1.md','307607dd3c830364d678d394d811694f6f7f6f37c0e9935d26b548e1c8393ec4','zh-CN',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(14,'00e2e7a1-b0b1-4e9c-a8b2-7703188a7999',2,'å¹³å°ç‰¹è‰²åŠŸèƒ½','features-zh','å¤šç§Ÿæˆ·å­ç«™éš”ç¦»ã€æž„å»ºæ—¶å†…å®¹ä¿æŠ¤ï¼ˆblur/full åŒç‰ˆæœ¬ï¼‰ã€å—çº§ä»˜è´¹æ ‡ç­¾ã€æ™ºèƒ½è·¯ç”±ã€å¤šè¯­è¨€æ”¯æŒã€‚',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/00e2e7a1-b0b1-4e9c-a8b2-7703188a7999/v1.md','aabb9934547c5f30b4ef03a10bd352a0dee60fa334813826db78dfbcce926771','zh-CN',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(15,'8721d9d8-26e3-433d-acad-e359469b3b77',2,'è¿ç§»æŒ‡å—','migration-zh','ä»Ž Hugo / Ghost / WordPress è¿ç§»åˆ° LookingGlass çš„å®Œæ•´å¯¼å…¥å·¥å…·é“¾ä¸Žæµç¨‹è¯´æ˜Žã€‚',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/8721d9d8-26e3-433d-acad-e359469b3b77/v1.md','5fb5d6cdb07867de23910250eccb4ece17b7c37113cd19132bfd1c83988f89a1','zh-CN',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(16,'31e0e28a-18c7-4aae-a8a8-6392c984db57',2,'LookingGlass Platform Overview','home-en','Build your own creator economy. Self-hosted content management and monetization platform.',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/31e0e28a-18c7-4aae-a8a8-6392c984db57/v1.md','7301036bb68e82ed2fb817e458dd41fc4b3ade4021c033c9da9cafb49545ad70','en-US',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(17,'9245f3e5-b84c-4a7f-b4ec-c4a84998382d',2,'Creator Plans & Benefits','plans-en','Free / Pro / Business plan comparison. Paid content, subscription monetization, custom domains.',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/9245f3e5-b84c-4a7f-b4ec-c4a84998382d/v1.md','94a2dfe58b85f9eac920da459bf29321197096edeb26dbae155d54593822d5a9','en-US',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(18,'a19cf921-7e31-42d3-acd2-89b65f0fba80',2,'Editor Capabilities','editor-en','Markdown editing + version control + paid content markup + shortcodes. Complete publishing pipeline.',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/a19cf921-7e31-42d3-acd2-89b65f0fba80/v1.md','414bc923f295027f12b88633aacf033665fc532224f57cf6470b58f14d25df66','en-US',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(19,'c6819572-864e-4122-9339-127558205542',2,'Platform Features','features-en','Multi-tenant subsite isolation, build-time content protection (blur/full), block-level paywalls, intelligent routing, multilingual.',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/c6819572-864e-4122-9339-127558205542/v1.md','3d3b6b718d81e3ae71549f2fcb96987e2957f4810a001d149e55cbfbb65e25e8','en-US',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL),(20,'3ef89110-3c2c-4131-bee8-b4ec333143fb',2,'Migration Guide','migration-en','Complete import toolchain for migrating from Hugo, Ghost, and WordPress.',NULL,8,'page','published','static','public',NULL,NULL,NULL,NULL,'CNY','markdown/3ef89110-3c2c-4131-bee8-b4ec333143fb/v1.md','1daa1b7eecd4720b6d79c94976995b010023d1c2d45b510cdd5b64457db4f1a0','en-US',1,NULL,'2026-04-08 14:51:44',NULL,NULL,'2026-04-08 14:51:44','2026-04-14 09:14:14',NULL);
/*!40000 ALTER TABLE `contents` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_applications`
--

DROP TABLE IF EXISTS `creator_applications`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_applications` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `status` enum('pending','approved','rejected') COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `application_text` text COLLATE utf8mb4_unicode_ci,
  `portfolio_urls` json DEFAULT NULL,
  `reviewer_id` bigint DEFAULT NULL,
  `review_note` text COLLATE utf8mb4_unicode_ci,
  `reviewed_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_status` (`status`),
  KEY `idx_user` (`user_id`),
  CONSTRAINT `creator_applications_ibfk_1` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_applications`
--

LOCK TABLES `creator_applications` WRITE;
/*!40000 ALTER TABLE `creator_applications` DISABLE KEYS */;
INSERT INTO `creator_applications` VALUES (1,8,'approved','平台官方账号申请成为创作者，用于托管官网与中英双语文档子站','[]',7,'平台官方子站运营需要','2026-04-08 06:49:09','2026-04-08 06:49:09');
/*!40000 ALTER TABLE `creator_applications` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_earning_records`
--

DROP TABLE IF EXISTS `creator_earning_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_earning_records` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `creator_id` bigint unsigned NOT NULL,
  `type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `gross_ling` bigint unsigned NOT NULL,
  `fee_ling` bigint unsigned NOT NULL,
  `fee_rate` decimal(5,4) NOT NULL,
  `net_ling` bigint unsigned NOT NULL,
  `payer_user_id` bigint unsigned DEFAULT NULL,
  `ref_type` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `ref_id` bigint unsigned DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_cer_tenant` (`tenant_id`,`created_at`),
  KEY `idx_cer_creator` (`creator_id`,`created_at`),
  KEY `idx_cer_payer` (`payer_user_id`),
  KEY `idx_cer_ref` (`ref_type`,`ref_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_earning_records`
--

LOCK TABLES `creator_earning_records` WRITE;
/*!40000 ALTER TABLE `creator_earning_records` DISABLE KEYS */;
/*!40000 ALTER TABLE `creator_earning_records` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_earnings`
--

DROP TABLE IF EXISTS `creator_earnings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_earnings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `creator_id` bigint unsigned NOT NULL,
  `available_ling` bigint unsigned NOT NULL DEFAULT '0',
  `frozen_ling` bigint unsigned NOT NULL DEFAULT '0',
  `total_earned_ling` bigint unsigned NOT NULL DEFAULT '0',
  `total_platform_fee` bigint unsigned NOT NULL DEFAULT '0',
  `total_withdrawn_ling` bigint unsigned NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `tenant_id` (`tenant_id`),
  KEY `idx_ce_creator` (`creator_id`),
  CONSTRAINT `fk_ce_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_earnings`
--

LOCK TABLES `creator_earnings` WRITE;
/*!40000 ALTER TABLE `creator_earnings` DISABLE KEYS */;
/*!40000 ALTER TABLE `creator_earnings` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_invitations`
--

DROP TABLE IF EXISTS `creator_invitations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_invitations` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` bigint NOT NULL,
  `used_by` bigint DEFAULT NULL,
  `max_uses` int DEFAULT '1',
  `use_count` int DEFAULT '0',
  `expires_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`),
  KEY `created_by` (`created_by`),
  KEY `idx_code` (`code`),
  CONSTRAINT `creator_invitations_ibfk_1` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_invitations`
--

LOCK TABLES `creator_invitations` WRITE;
/*!40000 ALTER TABLE `creator_invitations` DISABLE KEYS */;
/*!40000 ALTER TABLE `creator_invitations` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_plan_capabilities`
--

DROP TABLE IF EXISTS `creator_plan_capabilities`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_plan_capabilities` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `plan_id` int unsigned NOT NULL,
  `capability_code` varchar(128) NOT NULL,
  `effect` enum('allow','deny') NOT NULL DEFAULT 'allow',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_plan_capability` (`plan_id`,`capability_code`),
  KEY `idx_plan_capabilities_plan` (`plan_id`),
  KEY `fk_plan_capabilities_capability_code` (`capability_code`),
  CONSTRAINT `fk_plan_capabilities_capability_code` FOREIGN KEY (`capability_code`) REFERENCES `capability_catalog` (`code`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_plan_capabilities_plan` FOREIGN KEY (`plan_id`) REFERENCES `creator_plans` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=65 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_plan_capabilities`
--

LOCK TABLES `creator_plan_capabilities` WRITE;
/*!40000 ALTER TABLE `creator_plan_capabilities` DISABLE KEYS */;
INSERT INTO `creator_plan_capabilities` VALUES (19,1,'action.template.write','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(20,1,'action.template.read','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(21,1,'menu.creator.templates','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(22,1,'action.visitor_plan.delete','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(23,1,'action.visitor_plan.update','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(24,1,'action.visitor_plan.create','allow','2026-04-08 06:08:53','2026-04-08 06:08:53'),(25,2,'data.import.read.tenant','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(26,2,'action.import.rollback','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(27,2,'action.import.cancel','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(28,2,'action.import.execute','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(29,2,'action.import.preflight','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(30,2,'action.import.create','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(31,2,'menu.creator.imports','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(32,2,'action.template.write','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(33,2,'action.template.read','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(34,2,'menu.creator.templates','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(35,2,'data.payment_settings.read.tenant','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(36,2,'data.domain.read.tenant','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(37,2,'data.content.read.tenant','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(38,2,'action.build.priority','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(39,2,'action.visitor_plan.delete','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(40,2,'action.visitor_plan.update','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(41,2,'action.visitor_plan.create','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(42,2,'action.theme.install_paid','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(43,2,'action.payment.custom_config','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(44,2,'action.navigation.update','allow','2026-04-08 06:10:08','2026-04-08 06:10:08'),(45,3,'data.import.read.tenant','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(46,3,'action.import.rollback','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(47,3,'action.import.cancel','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(48,3,'action.import.execute','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(49,3,'action.import.preflight','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(50,3,'action.import.create','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(51,3,'menu.creator.imports','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(52,3,'action.template.write','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(53,3,'action.template.read','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(54,3,'menu.creator.templates','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(55,3,'data.payment_settings.read.tenant','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(56,3,'data.domain.read.tenant','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(57,3,'data.content.read.tenant','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(58,3,'action.build.priority','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(59,3,'action.visitor_plan.delete','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(60,3,'action.visitor_plan.update','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(61,3,'action.visitor_plan.create','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(62,3,'action.theme.install_paid','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(63,3,'action.payment.custom_config','allow','2026-04-08 06:10:38','2026-04-08 06:10:38'),(64,3,'action.navigation.update','allow','2026-04-08 06:10:38','2026-04-08 06:10:38');
/*!40000 ALTER TABLE `creator_plan_capabilities` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_plan_subscriptions`
--

DROP TABLE IF EXISTS `creator_plan_subscriptions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_plan_subscriptions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `plan_id` int unsigned NOT NULL,
  `order_id` bigint unsigned DEFAULT NULL,
  `status` enum('active','trialing','grace_period','expired','canceled','past_due','suspended') NOT NULL DEFAULT 'active',
  `started_at` timestamp NOT NULL,
  `expires_at` timestamp NULL DEFAULT NULL,
  `canceled_at` timestamp NULL DEFAULT NULL,
  `trial_ends_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_cps_tenant` (`tenant_id`),
  KEY `idx_cps_plan` (`plan_id`),
  CONSTRAINT `creator_plan_subscriptions_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `creator_plan_subscriptions_ibfk_2` FOREIGN KEY (`plan_id`) REFERENCES `creator_plans` (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_plan_subscriptions`
--

LOCK TABLES `creator_plan_subscriptions` WRITE;
/*!40000 ALTER TABLE `creator_plan_subscriptions` DISABLE KEYS */;
INSERT INTO `creator_plan_subscriptions` VALUES (1,1,2,NULL,'active','2026-04-05 08:23:40',NULL,NULL,NULL,'2026-04-05 08:23:40','2026-04-05 08:23:40'),(2,2,3,NULL,'active','2026-04-08 07:03:49',NULL,NULL,NULL,'2026-04-08 07:03:49','2026-04-08 07:03:49');
/*!40000 ALTER TABLE `creator_plan_subscriptions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `creator_plans`
--

DROP TABLE IF EXISTS `creator_plans`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `creator_plans` (
  `id` int unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(64) NOT NULL,
  `slug` varchar(64) NOT NULL,
  `description` text,
  `price` decimal(10,2) NOT NULL DEFAULT '0.00',
  `currency` varchar(8) NOT NULL DEFAULT 'CNY',
  `billing_cycle` enum('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'free',
  `trial_days` int unsigned NOT NULL DEFAULT '0',
  `features` json NOT NULL,
  `earning_fee_rate` decimal(5,4) DEFAULT NULL COMMENT 'å¹³å°æ‰‹ç»­è´¹çŽ‡è¦†ç›–ï¼šNULL ä½¿ç”¨å…¨å±€ platform.ling.creator_fee_rate',
  `sort_order` int unsigned NOT NULL DEFAULT '0',
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `highlight` tinyint(1) NOT NULL DEFAULT '0',
  `status` enum('active','inactive','archived') NOT NULL DEFAULT 'active',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `slug` (`slug`)
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `creator_plans`
--

LOCK TABLES `creator_plans` WRITE;
/*!40000 ALTER TABLE `creator_plans` DISABLE KEYS */;
INSERT INTO `creator_plans` VALUES (1,'Free','free','å…è´¹è®¡åˆ’ï¼Œé€‚åˆæ–°æ‰‹åˆ›ä½œè€…',0.00,'CNY','free',0,'{\"api_access\": false, \"custom_ads\": false, \"storage_mb\": 500, \"paid_themes\": false, \"custom_pages\": 0, \"collaborators\": 0, \"visitor_plans\": 0, \"custom_domains\": 0, \"custom_payment\": false, \"multi_language\": false, \"priority_build\": false, \"custom_branding\": false}',NULL,0,1,0,'active','2026-04-05 08:11:24','2026-04-09 01:00:53'),(2,'Pro','pro','适合个人创作者的进阶计划',99.00,'CNY','monthly',14,'{\"api_access\": true, \"custom_ads\": true, \"storage_mb\": 5120, \"paid_themes\": true, \"custom_pages\": 3, \"collaborators\": 3, \"visitor_plans\": 3, \"custom_domains\": 1, \"custom_payment\": true, \"multi_language\": true, \"priority_build\": true, \"custom_branding\": true}',NULL,1,0,1,'active','2026-04-05 08:23:15','2026-04-09 01:00:53'),(3,'Business','business','适合团队和商业创作者',299.00,'CNY','monthly',0,'{\"api_access\": true, \"custom_ads\": true, \"storage_mb\": 51200, \"paid_themes\": true, \"custom_pages\": -1, \"collaborators\": 3, \"visitor_plans\": 10, \"custom_domains\": 3, \"custom_payment\": true, \"multi_language\": true, \"priority_build\": true, \"custom_branding\": true}',NULL,2,0,0,'active','2026-04-05 08:23:40','2026-04-09 01:00:53');
/*!40000 ALTER TABLE `creator_plans` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `follows`
--

DROP TABLE IF EXISTS `follows`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `follows` (
  `follower_id` bigint NOT NULL,
  `following_id` bigint NOT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`follower_id`,`following_id`),
  KEY `idx_following` (`following_id`),
  CONSTRAINT `follows_ibfk_1` FOREIGN KEY (`follower_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,
  CONSTRAINT `follows_ibfk_2` FOREIGN KEY (`following_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `follows`
--

LOCK TABLES `follows` WRITE;
/*!40000 ALTER TABLE `follows` DISABLE KEYS */;
INSERT INTO `follows` VALUES (3,1,'2026-03-24 14:40:37');
/*!40000 ALTER TABLE `follows` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `import_artifacts`
--

DROP TABLE IF EXISTS `import_artifacts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_artifacts` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint unsigned DEFAULT NULL,
  `storage_path` varchar(512) NOT NULL,
  `original_name` varchar(255) NOT NULL,
  `mime_type` varchar(128) DEFAULT NULL,
  `size_bytes` bigint unsigned NOT NULL,
  `sha256` char(64) NOT NULL,
  `detected_type` enum('hugo','ghost','wordpress','unknown') NOT NULL DEFAULT 'unknown',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_import_artifacts_job` (`job_id`),
  KEY `idx_import_artifacts_sha256` (`sha256`),
  CONSTRAINT `fk_import_artifacts_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `import_artifacts`
--

LOCK TABLES `import_artifacts` WRITE;
/*!40000 ALTER TABLE `import_artifacts` DISABLE KEYS */;
INSERT INTO `import_artifacts` VALUES (1,1,'storage/imports/1/d514f40c-defe-4d6e-bf45-de8bbc906478.zip','chenliliang.com.zip','application/zip',6946328,'3955e1310c1739aced9b949104ef915a63fbd89c181021e25d3f7ddf1b573131','hugo','2026-04-08 07:06:04');
/*!40000 ALTER TABLE `import_artifacts` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `import_checkpoints`
--

DROP TABLE IF EXISTS `import_checkpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_checkpoints` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint unsigned NOT NULL,
  `stage` enum('preflight','taxonomy','media','content','navigation','finalize') NOT NULL,
  `checkpoint_cursor` varchar(255) DEFAULT NULL,
  `payload_json` json DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_import_ckpt_job_stage` (`job_id`,`stage`,`created_at`),
  CONSTRAINT `fk_import_checkpoints_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `import_checkpoints`
--

LOCK TABLES `import_checkpoints` WRITE;
/*!40000 ALTER TABLE `import_checkpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `import_checkpoints` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `import_jobs`
--

DROP TABLE IF EXISTS `import_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_jobs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `source_type` enum('hugo','ghost','wordpress') NOT NULL,
  `source_mode` enum('upload_file','remote_url','api_pull') NOT NULL DEFAULT 'upload_file',
  `status` enum('draft','preflight_running','preflight_failed','ready','running','completed','failed','canceled','rolled_back') NOT NULL DEFAULT 'draft',
  `artifact_id` bigint unsigned DEFAULT NULL,
  `options_json` json DEFAULT NULL,
  `summary_json` json DEFAULT NULL,
  `error_message` text,
  `created_by` bigint NOT NULL,
  `started_at` timestamp NULL DEFAULT NULL,
  `finished_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_import_jobs_tenant_status` (`tenant_id`,`status`),
  KEY `idx_import_jobs_creator` (`created_by`,`created_at`),
  KEY `idx_import_jobs_source` (`source_type`,`status`),
  CONSTRAINT `fk_import_jobs_creator` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `fk_import_jobs_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `import_jobs`
--

LOCK TABLES `import_jobs` WRITE;
/*!40000 ALTER TABLE `import_jobs` DISABLE KEYS */;
INSERT INTO `import_jobs` VALUES (1,1,'hugo','upload_file','completed',1,'{\"confirm_token\": \"303a71d7-a9e8-44f9-b885-d5be5822420f\", \"slug_strategy\": \"suffix\", \"navigation_mode\": \"replace\", \"default_language\": \"zh\", \"language_strategy\": \"keep_source\"}','{\"result\": {\"created\": 0, \"skipped\": 0, \"updated\": 0, \"navigation_items\": 0}, \"dry_run\": false, \"languages\": {}, \"detected_type\": \"hugo\", \"slug_strategy\": \"suffix\", \"is_multilingual\": false, \"navigation_mode\": \"replace\", \"default_language\": \"zh\", \"language_strategy\": \"keep_source\"}',NULL,1,'2026-04-08 07:06:13','2026-04-08 07:06:13','2026-04-08 07:06:04','2026-04-08 07:06:13',NULL);
/*!40000 ALTER TABLE `import_jobs` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `import_mappings`
--

DROP TABLE IF EXISTS `import_mappings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_mappings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint unsigned NOT NULL,
  `entity_type` enum('post','page','category','tag','menu','media','author','redirect') NOT NULL,
  `source_id` varchar(255) DEFAULT NULL,
  `source_slug` varchar(255) DEFAULT NULL,
  `source_path` varchar(512) DEFAULT NULL,
  `target_table` varchar(64) NOT NULL,
  `target_id` bigint unsigned DEFAULT NULL,
  `target_slug` varchar(255) DEFAULT NULL,
  `action` enum('created','updated','skipped','failed') NOT NULL,
  `message` text,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_import_mapping` (`job_id`,`entity_type`,`source_id`,`source_slug`),
  KEY `idx_import_mapping_target` (`target_table`,`target_id`),
  CONSTRAINT `fk_import_mappings_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `import_mappings`
--

LOCK TABLES `import_mappings` WRITE;
/*!40000 ALTER TABLE `import_mappings` DISABLE KEYS */;
/*!40000 ALTER TABLE `import_mappings` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `import_warnings`
--

DROP TABLE IF EXISTS `import_warnings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_warnings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint unsigned NOT NULL,
  `severity` enum('info','warning','error') NOT NULL,
  `code` varchar(64) NOT NULL,
  `message` text NOT NULL,
  `entity_type` varchar(64) DEFAULT NULL,
  `source_ref` varchar(512) DEFAULT NULL,
  `context_json` json DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_import_warnings_job` (`job_id`,`severity`),
  CONSTRAINT `fk_import_warnings_job` FOREIGN KEY (`job_id`) REFERENCES `import_jobs` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `import_warnings`
--

LOCK TABLES `import_warnings` WRITE;
/*!40000 ALTER TABLE `import_warnings` DISABLE KEYS */;
INSERT INTO `import_warnings` VALUES (1,1,'warning','preflight_warning','未在 Hugo 导入包中发现可导入内容（content/*.md）',NULL,NULL,NULL,'2026-04-08 07:06:08');
/*!40000 ALTER TABLE `import_warnings` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `media`
--

DROP TABLE IF EXISTS `media`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `media` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT '0',
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `uploader_id` bigint DEFAULT NULL,
  `filename` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `storage_path` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `public_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `mime_type` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_size` bigint NOT NULL DEFAULT '0',
  `width` int DEFAULT NULL,
  `height` int DEFAULT NULL,
  `alt_text` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `access_level` enum('public','login_required','subscribed','purchased') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'public',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_media_uuid` (`uuid`),
  KEY `idx_media_uploader_id` (`uploader_id`),
  KEY `idx_media_tenant` (`tenant_id`),
  CONSTRAINT `fk_media_uploader` FOREIGN KEY (`uploader_id`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=7 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `media`
--

LOCK TABLES `media` WRITE;
/*!40000 ALTER TABLE `media` DISABLE KEYS */;
INSERT INTO `media` VALUES (1,1,'8935a561-78c6-4faf-812e-99635d686238',1,'WechatIMG75.jpg','2026/03/8935a561-78c6-4faf-812e-99635d686238.jpg','/api/v1/media/8935a561-78c6-4faf-812e-99635d686238/file','image/jpeg',242092,NULL,NULL,NULL,'public','2026-03-24 14:32:52',NULL),(2,0,'3debf48c-e5e7-4265-b17a-2bcc03ef1226',1,'image.png','markdown/3/images/2026/03/3debf48c-e5e7-4265-b17a-2bcc03ef1226.png','/api/v1/media/3debf48c-e5e7-4265-b17a-2bcc03ef1226/file','image/jpeg',7797880,NULL,NULL,NULL,'public','2026-03-29 19:25:23',NULL),(3,0,'6a25f764-90cd-4a3c-ae2d-3f3dcbcaa92a',1,'image.png','markdown/6/images/2026/03/6a25f764-90cd-4a3c-ae2d-3f3dcbcaa92a.png','/api/v1/media/6a25f764-90cd-4a3c-ae2d-3f3dcbcaa92a/file','image/jpeg',62537,NULL,NULL,NULL,'public','2026-03-30 10:04:16',NULL),(4,0,'67f6abf8-9e98-484b-98f5-0f6b673cf007',1,'image.png','markdown/7/images/2026/04/67f6abf8-9e98-484b-98f5-0f6b673cf007.png','/api/v1/media/67f6abf8-9e98-484b-98f5-0f6b673cf007/file','image/png',861781,NULL,NULL,NULL,'public','2026-04-04 09:19:44',NULL),(5,0,'b60cd7d1-2723-4911-ba45-55c798f714da',1,'image.png','markdown/9/images/2026/04/b60cd7d1-2723-4911-ba45-55c798f714da.png','/api/v1/media/b60cd7d1-2723-4911-ba45-55c798f714da/file','image/png',263507,NULL,NULL,NULL,'public','2026-04-05 17:18:24',NULL),(6,0,'e02fb891-f336-492e-80e9-1be0aaa1dbaa',1,'image.png','markdown/10/images/2026/04/e02fb891-f336-492e-80e9-1be0aaa1dbaa.png','/api/v1/media/e02fb891-f336-492e-80e9-1be0aaa1dbaa/file','image/png',97919,NULL,NULL,NULL,'public','2026-04-08 10:09:35',NULL);
/*!40000 ALTER TABLE `media` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `orders`
--

DROP TABLE IF EXISTS `orders`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `orders` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` bigint NOT NULL,
  `tenant_id` bigint unsigned DEFAULT NULL,
  `product_id` int NOT NULL,
  `amount` decimal(10,2) NOT NULL,
  `currency` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'CNY',
  `status` enum('pending','paid','failed','refunded','cancelled') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `payment_channel` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `payment_trade_no` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `paid_at` datetime DEFAULT NULL,
  `refunded_at` datetime DEFAULT NULL,
  `idempotency_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `extra` json DEFAULT NULL,
  `source` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT 'platform',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_orders_order_no` (`order_no`),
  UNIQUE KEY `uk_orders_idempotency_key` (`idempotency_key`),
  KEY `idx_orders_user_id` (`user_id`),
  KEY `idx_orders_status` (`status`),
  KEY `fk_orders_product` (`product_id`),
  KEY `idx_orders_tenant` (`tenant_id`),
  CONSTRAINT `fk_orders_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_orders_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `orders`
--

LOCK TABLES `orders` WRITE;
/*!40000 ALTER TABLE `orders` DISABLE KEYS */;
/*!40000 ALTER TABLE `orders` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `reaction_counts`
--

DROP TABLE IF EXISTS `reaction_counts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `reaction_counts` (
  `content_id` bigint NOT NULL,
  `like_count` bigint NOT NULL DEFAULT '0',
  `dislike_count` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`content_id`),
  CONSTRAINT `fk_reaction_counts_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `reaction_counts`
--

LOCK TABLES `reaction_counts` WRITE;
/*!40000 ALTER TABLE `reaction_counts` DISABLE KEYS */;
INSERT INTO `reaction_counts` VALUES (6,1,0,'2026-03-30 10:06:36'),(10,1,0,'2026-04-08 10:10:02');
/*!40000 ALTER TABLE `reaction_counts` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `reactions`
--

DROP TABLE IF EXISTS `reactions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `reactions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `content_id` bigint NOT NULL,
  `user_id` bigint NOT NULL,
  `type` enum('like','dislike') COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_reactions_user_content` (`user_id`,`content_id`),
  KEY `idx_reactions_content_id` (`content_id`),
  CONSTRAINT `fk_reactions_content` FOREIGN KEY (`content_id`) REFERENCES `contents` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_reactions_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `reactions`
--

LOCK TABLES `reactions` WRITE;
/*!40000 ALTER TABLE `reactions` DISABLE KEYS */;
INSERT INTO `reactions` VALUES (1,6,1,'like','2026-03-30 10:06:14'),(2,10,1,'like','2026-04-08 10:09:59');
/*!40000 ALTER TABLE `reactions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `recharge_orders`
--

DROP TABLE IF EXISTS `recharge_orders`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `recharge_orders` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` bigint unsigned NOT NULL,
  `fiat_amount` decimal(10,2) NOT NULL,
  `fiat_currency` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'CNY',
  `ling_amount` bigint unsigned NOT NULL,
  `exchange_rate` decimal(10,4) NOT NULL DEFAULT '1.0000',
  `payment_channel` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `provider_ref` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `paid_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `order_no` (`order_no`),
  KEY `idx_ro_user` (`user_id`,`status`),
  KEY `idx_ro_status` (`status`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `recharge_orders`
--

LOCK TABLES `recharge_orders` WRITE;
/*!40000 ALTER TABLE `recharge_orders` DISABLE KEYS */;
/*!40000 ALTER TABLE `recharge_orders` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `role_capabilities`
--

DROP TABLE IF EXISTS `role_capabilities`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `role_capabilities` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `role_name` varchar(64) NOT NULL,
  `capability_code` varchar(128) NOT NULL,
  `effect` enum('allow','deny') NOT NULL DEFAULT 'allow',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_capability` (`role_name`,`capability_code`),
  KEY `idx_role_capabilities_role` (`role_name`),
  KEY `fk_role_capabilities_capability_code` (`capability_code`),
  CONSTRAINT `fk_role_capabilities_capability_code` FOREIGN KEY (`capability_code`) REFERENCES `capability_catalog` (`code`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=153 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `role_capabilities`
--

LOCK TABLES `role_capabilities` WRITE;
/*!40000 ALTER TABLE `role_capabilities` DISABLE KEYS */;
INSERT INTO `role_capabilities` VALUES (1,'creator','menu.creator.contents.list','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(2,'creator','menu.creator.taxonomy','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(3,'creator','menu.creator.settings.design','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(4,'creator','menu.creator.settings.navigation','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(5,'creator','menu.creator.settings.domain','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(6,'creator','menu.creator.settings.billing','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(7,'creator','menu.creator.settings.payment','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(8,'creator','menu.creator.themes.marketplace','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(9,'creator','menu.creator.visitor_plans','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(10,'creator','action.domain.create','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(11,'creator','action.domain.delete','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(12,'creator','action.domain.verify','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(13,'creator','action.design.update','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(14,'creator','action.navigation.update','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(15,'creator','action.payment.custom_config','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(16,'creator','action.theme.install_paid','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(17,'creator','action.visitor_plan.create','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(18,'creator','action.visitor_plan.update','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(19,'creator','action.visitor_plan.delete','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(20,'creator','action.build.priority','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(21,'creator','data.content.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(22,'creator','data.domain.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(23,'creator','data.payment_settings.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(24,'editor','menu.creator.contents.list','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(25,'editor','menu.creator.taxonomy','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(26,'editor','action.navigation.update','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(27,'editor','data.content.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(28,'admin','menu.creator.contents.list','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(29,'admin','menu.creator.settings.domain','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(30,'admin','action.domain.create','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(31,'admin','data.content.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(32,'super_admin','menu.creator.contents.list','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(33,'super_admin','menu.creator.settings.domain','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(34,'super_admin','action.domain.create','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(35,'super_admin','data.content.read.tenant','allow','2026-04-08 04:35:55','2026-04-08 04:35:55'),(71,'creator','menu.creator.templates','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(72,'creator','action.template.read','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(73,'creator','action.template.write','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(74,'editor','menu.creator.templates','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(75,'editor','action.template.read','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(76,'editor','action.template.write','allow','2026-04-08 04:40:55','2026-04-08 04:40:55'),(118,'creator','menu.creator.imports','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(119,'creator','action.import.create','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(120,'creator','action.import.preflight','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(121,'creator','action.import.execute','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(122,'creator','action.import.cancel','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(123,'creator','action.import.rollback','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(124,'creator','data.import.read.tenant','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(125,'editor','menu.creator.imports','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(126,'editor','data.import.read.tenant','allow','2026-04-08 05:30:40','2026-04-08 05:30:40'),(145,'creator','menu.creator.settings.localization','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(146,'creator','action.site.localization.update','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(147,'editor','menu.creator.settings.localization','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(148,'editor','action.site.localization.update','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(149,'admin','menu.creator.settings.localization','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(150,'admin','action.site.localization.update','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(151,'super_admin','menu.creator.settings.localization','allow','2026-04-09 01:00:53','2026-04-09 01:00:53'),(152,'super_admin','action.site.localization.update','allow','2026-04-09 01:00:53','2026-04-09 01:00:53');
/*!40000 ALTER TABLE `role_capabilities` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `roles`
--

DROP TABLE IF EXISTS `roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `roles` (
  `id` int NOT NULL AUTO_INCREMENT,
  `name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'super_admin|admin|editor|author|member',
  `display_name` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_roles_name` (`name`)
) ENGINE=InnoDB AUTO_INCREMENT=7 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `roles`
--

LOCK TABLES `roles` WRITE;
/*!40000 ALTER TABLE `roles` DISABLE KEYS */;
INSERT INTO `roles` VALUES (1,'super_admin','Super Admin','Full system access with no restrictions','2026-03-24 13:56:01'),(2,'admin','Admin','Site administration with most privileges','2026-03-24 13:56:01'),(3,'editor','Editor','Can manage and publish all content','2026-03-24 13:56:01'),(4,'author','Author','Can create and manage own content','2026-03-24 13:56:01'),(5,'member','Member','Registered member with basic access','2026-03-24 13:56:01'),(6,'creator',NULL,'创作者：可创建和管理自己的内容','2026-03-24 13:56:20');
/*!40000 ALTER TABLE `roles` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `site_configs`
--

DROP TABLE IF EXISTS `site_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `site_configs` (
  `id` int NOT NULL AUTO_INCREMENT,
  `config_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `config_value` text COLLATE utf8mb4_unicode_ci,
  `value_type` enum('string','int','bool','json') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'string',
  `description` varchar(256) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `updated_by` bigint DEFAULT NULL,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_site_configs_key` (`config_key`),
  KEY `fk_site_configs_updated_by` (`updated_by`),
  CONSTRAINT `fk_site_configs_updated_by` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=45 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `site_configs`
--

LOCK TABLES `site_configs` WRITE;
/*!40000 ALTER TABLE `site_configs` DISABLE KEYS */;
INSERT INTO `site_configs` VALUES (1,'creator_promotion_enabled','true','bool','是否开启创作者自动晋升',1,'2026-04-06 23:59:23'),(2,'creator_promotion_mode','all','string','晋升条件模式: any=满足任一, all=满足所有',NULL,'2026-03-24 13:56:20'),(3,'creator_promotion_min_followers','0','int','最低粉丝数',1,'2026-04-06 23:59:44'),(4,'creator_promotion_min_likes','0','int','最低获赞数',1,'2026-04-06 23:59:53'),(5,'creator_promotion_min_posts','0','int','最低发帖数',1,'2026-04-06 23:59:59'),(6,'creator_promotion_min_account_age_days','0','int','最低账号天数',1,'2026-04-06 23:59:40'),(7,'creator_promotion_auto_approve','true','bool','满足条件后是否自动晋升(否则需审批)',1,'2026-03-25 13:06:55'),(8,'platform.content_moderation','false','bool','主站内容发布是否需要审核',NULL,'2026-04-04 08:58:02'),(9,'platform.comment_moderation','false','bool','主站评论是否需要审核',1,'2026-04-05 11:39:23'),(10,'creator.content_moderation_default','false','bool','创作者站点内容默认是否需要审核',1,'2026-04-04 09:29:00'),(11,'creator.comment_moderation_default','false','bool','创作者站点评论默认是否需要审核',NULL,'2026-04-04 08:58:02'),(12,'platform.registration_enabled','true','bool','是否允许新用户注册',NULL,'2026-04-04 08:58:02'),(13,'payment.provider','','string','å¹³å°é»˜è®¤æ”¯ä»˜ç½‘å…³ (stripe/paypal/x402)',NULL,'2026-04-06 18:17:37'),(14,'payment.stripe.secret_key','','string','Stripe Secret Key',NULL,'2026-04-06 18:17:37'),(15,'payment.stripe.publishable_key','','string','Stripe Publishable Key',NULL,'2026-04-06 18:17:37'),(16,'payment.stripe.webhook_secret','','string','Stripe Webhook Secret',NULL,'2026-04-06 18:17:37'),(17,'payment.paypal.client_id','','string','PayPal Client ID',NULL,'2026-04-06 18:17:37'),(18,'payment.paypal.client_secret','','string','PayPal Client Secret',NULL,'2026-04-06 18:17:37'),(19,'payment.paypal.sandbox','true','bool','PayPal æ²™ç®±æ¨¡å¼',NULL,'2026-04-06 18:17:37'),(20,'payment.x402.recipient_address','','string','x402 æ”¶æ¬¾é’±åŒ…åœ°å€',NULL,'2026-04-06 18:17:37'),(21,'payment.x402.chain','base','string','x402 åŒºå—é“¾ç½‘ç»œ (base/ethereum/base-sepolia)',NULL,'2026-04-06 18:17:37'),(22,'payment.x402.facilitator_url','','string','x402 Facilitator API URL',NULL,'2026-04-06 18:17:37'),(23,'payment.paypal.webhook_id','','string','PayPal Webhook ID',NULL,'2026-04-17 10:29:30'),(34,'platform.ling.name','çµ','string','è™šæ‹Ÿè´§å¸æ˜¾ç¤ºåç§°',NULL,'2026-04-18 12:07:54'),(35,'platform.ling.symbol','âœ¦','string','è™šæ‹Ÿè´§å¸ç•Œé¢ç¬¦å·',NULL,'2026-04-18 12:07:54'),(36,'platform.ling.exchange_rate','1.0000','string','1 CNY = N çµ æ±‡çŽ‡',NULL,'2026-04-18 12:07:54'),(37,'platform.ling.min_recharge','10','int','å•æ¬¡æœ€ä½Žå……å€¼ï¼ˆçµï¼‰',NULL,'2026-04-18 12:07:54'),(38,'platform.ling.max_recharge','50000','int','å•æ¬¡æœ€é«˜å……å€¼ï¼ˆçµï¼‰',NULL,'2026-04-18 12:07:54'),(39,'platform.ling.creator_fee_rate','0.1000','string','å¹³å°æ‰‹ç»­è´¹çŽ‡ï¼ˆ0~1ï¼Œåˆ›ä½œè€…æ”¶å…¥æ‰£é™¤ï¼‰',NULL,'2026-04-18 12:07:54'),(40,'platform.ling.withdrawal_fee_rate','0.0100','string','æçŽ°ç¨ŽåŠ¡/æ‰‹ç»­è´¹çŽ‡ï¼ˆ0~1ï¼‰',NULL,'2026-04-18 12:07:54'),(41,'platform.ling.min_withdrawal','100','int','æœ€ä½Žå•æ¬¡æçŽ°é‡‘é¢ï¼ˆçµï¼‰',NULL,'2026-04-18 12:07:54'),(42,'platform.ling.withdrawal_require_approval','true','bool','æçŽ°æ˜¯å¦ä¸€å¾‹éœ€è¦ç®¡ç†å‘˜å®¡æ‰¹',NULL,'2026-04-18 12:07:54'),(43,'platform.ling.withdrawal_auto_threshold','0','int','è‡ªåŠ¨å®¡æ‰¹é˜ˆå€¼ï¼ˆçµï¼‰ï¼Œ<= æ­¤å€¼ä¸”éž require_approval æ—¶è‡ªåŠ¨æ‰“æ¬¾ï¼›0 è¡¨ç¤ºå…³é—­è‡ªåŠ¨å®¡æ‰¹',NULL,'2026-04-18 12:07:54'),(44,'platform.ling.visitor_pay_with_ling','true','bool','è®¿å®¢ä»˜è´¹æ˜¯å¦èµ°çµä½“ç³»ï¼ˆfalse å…¨å±€å›žé€€åˆ°æ—§é€»è¾‘ï¼‰',NULL,'2026-04-18 12:07:54');
/*!40000 ALTER TABLE `site_configs` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `subscription_products`
--

DROP TABLE IF EXISTS `subscription_products`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `subscription_products` (
  `id` int NOT NULL AUTO_INCREMENT,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `type` enum('one_time','recurring') COLLATE utf8mb4_unicode_ci NOT NULL,
  `price` decimal(10,2) NOT NULL,
  `currency` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'CNY',
  `duration_days` int DEFAULT NULL,
  `billing_cycle` enum('monthly','quarterly','yearly') COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `auto_renew` tinyint NOT NULL DEFAULT '0',
  `access_grant` json DEFAULT NULL,
  `tier` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` enum('active','inactive','archived') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `subscription_products`
--

LOCK TABLES `subscription_products` WRITE;
/*!40000 ALTER TABLE `subscription_products` DISABLE KEYS */;
/*!40000 ALTER TABLE `subscription_products` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `subscriptions`
--

DROP TABLE IF EXISTS `subscriptions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `subscriptions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `product_id` int NOT NULL,
  `order_id` bigint NOT NULL,
  `status` enum('pending','active','trialing','grace_period','expired','canceled','past_due','refunded','suspended') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `started_at` datetime DEFAULT NULL,
  `expires_at` datetime DEFAULT NULL,
  `canceled_at` datetime DEFAULT NULL,
  `external_sub_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `tier` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_subscriptions_user_id` (`user_id`),
  KEY `idx_subscriptions_status` (`status`),
  KEY `fk_subscriptions_product` (`product_id`),
  KEY `fk_subscriptions_order` (`order_id`),
  CONSTRAINT `fk_subscriptions_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_subscriptions_product` FOREIGN KEY (`product_id`) REFERENCES `subscription_products` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_subscriptions_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `subscriptions`
--

LOCK TABLES `subscriptions` WRITE;
/*!40000 ALTER TABLE `subscriptions` DISABLE KEYS */;
/*!40000 ALTER TABLE `subscriptions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `tags`
--

DROP TABLE IF EXISTS `tags`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tags` (
  `id` int NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL DEFAULT '0',
  `name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `slug` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tags_name` (`name`),
  UNIQUE KEY `uk_tenant_tag_slug` (`tenant_id`,`slug`),
  KEY `idx_tags_tenant` (`tenant_id`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `tags`
--

LOCK TABLES `tags` WRITE;
/*!40000 ALTER TABLE `tags` DISABLE KEYS */;
INSERT INTO `tags` VALUES (1,1,'aidc','aidc','2026-03-24 14:32:10'),(2,0,'Golang','golang','2026-04-06 18:13:31');
/*!40000 ALTER TABLE `tags` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `tenant_domains`
--

DROP TABLE IF EXISTS `tenant_domains`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenant_domains` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `domain` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_primary` tinyint(1) DEFAULT '0',
  `verify_token` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ssl_status` enum('pending','verifying','provisioning','active','failed') COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `verified_at` datetime(3) DEFAULT NULL,
  `last_check_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `domain` (`domain`),
  KEY `idx_td_tenant` (`tenant_id`),
  CONSTRAINT `fk_td_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `tenant_domains`
--

LOCK TABLES `tenant_domains` WRITE;
/*!40000 ALTER TABLE `tenant_domains` DISABLE KEYS */;
/*!40000 ALTER TABLE `tenant_domains` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `tenants`
--

DROP TABLE IF EXISTS `tenants`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenants` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `creator_id` bigint unsigned NOT NULL,
  `slug` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `platform_subdomain` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tagline` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `logo_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `favicon_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `cover_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `accent_color` varchar(7) COLLATE utf8mb4_unicode_ci DEFAULT '#15803d',
  `theme_mode` enum('platform','marketplace','custom') COLLATE utf8mb4_unicode_ci DEFAULT 'platform',
  `theme_engine` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'go',
  `theme_id` bigint unsigned DEFAULT NULL,
  `theme_name` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT 'default',
  `theme_params` json DEFAULT NULL,
  `custom_css` text COLLATE utf8mb4_unicode_ci,
  `git_repo_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `git_branch` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT 'main',
  `git_deploy_key_enc` text COLLATE utf8mb4_unicode_ci,
  `git_webhook_secret` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `git_sync_enabled` tinyint(1) DEFAULT '0',
  `git_last_synced_at` datetime(3) DEFAULT NULL,
  `git_last_commit` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `plan` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'free',
  `plan_id` int unsigned DEFAULT NULL,
  `plan_expires_at` timestamp NULL DEFAULT NULL,
  `ling_disabled` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'æ˜¯å¦ç¦ç”¨çµæ”¯ä»˜ï¼ˆè®¿å®¢æ”¯ä»˜å›žé€€ç›´è¿žç½‘å…³ï¼‰ï¼Œä»… admin å¯è®¾',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `language` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'zh',
  `timezone` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'Asia/Shanghai',
  `locale` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT 'zh-CN',
  `per_page` int unsigned DEFAULT '10',
  `content_moderation` enum('inherit','required','off') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'inherit' COMMENT '内容审核: inherit=继承平台默认, required=强制审核, off=无需审核',
  `comment_moderation` enum('inherit','required','off') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'inherit' COMMENT '评论审核: 同上',
  `suspend_reason` text COLLATE utf8mb4_unicode_ci COMMENT '管理员关闭理由 (创作者可见)',
  `suspend_message` text COLLATE utf8mb4_unicode_ci COMMENT '访客看到的友好提示',
  `settings` json DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uuid` (`uuid`),
  UNIQUE KEY `creator_id` (`creator_id`),
  UNIQUE KEY `slug` (`slug`),
  UNIQUE KEY `idx_tenants_platform_subdomain` (`platform_subdomain`),
  KEY `idx_tenants_creator` (`creator_id`),
  KEY `idx_tenants_status_plan` (`status`,`plan`),
  KEY `idx_tenants_slug` (`slug`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `tenants`
--

LOCK TABLES `tenants` WRITE;
/*!40000 ALTER TABLE `tenants` DISABLE KEYS */;
INSERT INTO `tenants` VALUES (1,'66352d3a-28cd-11f1-ba80-55d52a5428c9',1,'main','main','999991024','技术分享与思考','',NULL,NULL,NULL,'#2563eb','marketplace','go',2,'Magazine',NULL,NULL,NULL,'main',NULL,NULL,0,NULL,NULL,'pro',2,NULL,0,'active','zh','Asia/Shanghai','zh-CN',10,'inherit','inherit',NULL,NULL,'{\"seo\": {\"meta_title\": \"我的技术博客\", \"meta_description\": \"分享技术见解\"}, \"navigation\": [{\"url\": \"/\", \"label\": \"首页\"}, {\"url\": \"/about\", \"label\": \"关于\"}, {\"url\": \"/link\", \"label\": \"链接\"}]}','2026-03-26 12:36:47.336','2026-04-09 11:28:00.365',NULL),(2,'7ebcfb52-37ad-4c09-ab54-9ddb22b8f87a',8,'platform','platform','LookingGlass Platform','创作者计划与产品文档（中英双语）','平台创作者计划、编辑器能力、特色功能与迁移指南官方子站',NULL,NULL,NULL,'#15803d','platform','go',NULL,'platform-docs',NULL,NULL,NULL,'main',NULL,NULL,0,NULL,NULL,'business',3,NULL,0,'active','zh','Asia/Shanghai','zh-CN',10,'inherit','inherit',NULL,NULL,'{\"navigation\": [{\"url\": \"/u/platform/posts/home-zh\", \"label\": \"中文首页\"}, {\"url\": \"/u/platform/posts/plans-zh\", \"label\": \"计划介绍\"}, {\"url\": \"/u/platform/posts/editor-zh\", \"label\": \"编辑器\"}, {\"url\": \"/u/platform/posts/features-zh\", \"label\": \"特色功能\"}, {\"url\": \"/u/platform/posts/migration-zh\", \"label\": \"迁移指南\"}, {\"url\": \"/u/platform/posts/home-en\", \"label\": \"English Home\"}, {\"url\": \"/u/platform/posts/plans-en\", \"label\": \"Plans\"}, {\"url\": \"/u/platform/posts/editor-en\", \"label\": \"Editor\"}, {\"url\": \"/u/platform/posts/features-en\", \"label\": \"Features\"}, {\"url\": \"/u/platform/posts/migration-en\", \"label\": \"Migration\"}]}','2026-04-08 14:49:09.341','2026-04-09 11:28:00.365',NULL);
/*!40000 ALTER TABLE `tenants` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `theme_installations`
--

DROP TABLE IF EXISTS `theme_installations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `theme_installations` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `theme_id` bigint unsigned NOT NULL,
  `version` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `order_id` bigint unsigned DEFAULT NULL,
  `installed_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `uninstalled_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_theme` (`tenant_id`,`theme_id`),
  KEY `fk_ti_theme` (`theme_id`),
  CONSTRAINT `fk_ti_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `fk_ti_theme` FOREIGN KEY (`theme_id`) REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `theme_installations`
--

LOCK TABLES `theme_installations` WRITE;
/*!40000 ALTER TABLE `theme_installations` DISABLE KEYS */;
INSERT INTO `theme_installations` VALUES (1,1,1,'1.0.0',NULL,'2026-03-29 22:27:22.158',NULL),(2,1,2,'1.0.0',NULL,'2026-03-29 22:27:49.183',NULL);
/*!40000 ALTER TABLE `theme_installations` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `theme_marketplace`
--

DROP TABLE IF EXISTS `theme_marketplace`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `theme_marketplace` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `slug` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `long_description` text COLLATE utf8mb4_unicode_ci,
  `author_id` bigint unsigned DEFAULT NULL,
  `author_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '1.0.0',
  `changelog` text COLLATE utf8mb4_unicode_ci,
  `engine_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'go',
  `source_format` enum('native','hugo','ghost') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'native',
  `min_cms_version` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `category` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'blog',
  `tags` json DEFAULT NULL,
  `pricing` enum('free','paid','freemium') COLLATE utf8mb4_unicode_ci DEFAULT 'free',
  `price` decimal(10,2) DEFAULT '0.00',
  `currency` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT 'CNY',
  `screenshots` json DEFAULT NULL,
  `preview_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `demo_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `package_path` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `package_hash` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `features` json DEFAULT NULL,
  `install_count` int unsigned DEFAULT '0',
  `rating_avg` decimal(3,2) DEFAULT '0.00',
  `rating_count` int unsigned DEFAULT '0',
  `status` enum('draft','review','published','rejected','suspended') COLLATE utf8mb4_unicode_ci DEFAULT 'draft',
  `review_note` text COLLATE utf8mb4_unicode_ci,
  `published_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uuid` (`uuid`),
  UNIQUE KEY `slug` (`slug`),
  KEY `idx_tm_category_status` (`category`,`status`),
  KEY `idx_tm_source` (`source_format`),
  KEY `idx_tm_engine` (`engine_type`),
  KEY `idx_tm_pricing` (`pricing`),
  KEY `idx_tm_author` (`author_id`)
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `theme_marketplace`
--

LOCK TABLES `theme_marketplace` WRITE;
/*!40000 ALTER TABLE `theme_marketplace` DISABLE KEYS */;
INSERT INTO `theme_marketplace` VALUES (1,'228dae04-2b66-11f1-8f8e-f9fbfe092ece','Blog','blog','A clean Hugo-inspired technical blog theme with sidebar and table of contents','Clean and professional blog theme inspired by Hugo. Features include:\n- Sticky sidebar with categories, tags, and about section\n- Technical blog optimized typography\n- Code block syntax highlighting support\n- Responsive two-column layout\n- Reading time and word count display\n- SEO-optimized meta tags\n- RSS feed support',NULL,'LookingGlass','1.0.0',NULL,'go','hugo',NULL,'blog','[\"blog\", \"hugo\", \"tech\", \"sidebar\", \"minimal\"]','free',0.00,'CNY',NULL,NULL,NULL,'themes/blog',NULL,'[\"sidebar\", \"toc\", \"code-highlight\", \"responsive\", \"seo\", \"rss\"]',1,0.00,0,'published',NULL,'2026-03-29 19:55:09.000','2026-03-29 19:55:09.000','2026-03-29 22:27:22.162'),(2,'228de3b0-2b66-11f1-8f8e-f9fbfe092ece','Magzone','magazine','A bold Ghost-inspired magazine theme with featured posts and card grid layout','Bold and modern magazine theme inspired by Ghost. Features include:\n- Featured hero post with full-width image\n- 3-column responsive card grid\n- Dark header and footer for dramatic contrast\n- Cover image hero on single articles\n- Tag pills and category badges\n- Inter font for clean, modern typography\n- Smooth hover animations',NULL,'LookingGlass','1.0.0',NULL,'go','ghost',NULL,'magazine','[\"magazine\", \"ghost\", \"featured\", \"cards\", \"bold\", \"modern\"]','free',0.00,'CNY',NULL,NULL,NULL,'themes/magazine',NULL,'[\"featured-hero\", \"card-grid\", \"dark-header\", \"cover-hero\", \"responsive\", \"animations\"]',1,0.00,0,'published',NULL,'2026-03-29 19:55:09.000','2026-03-29 19:55:09.000','2026-03-29 22:35:28.677');
/*!40000 ALTER TABLE `theme_marketplace` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `theme_reviews`
--

DROP TABLE IF EXISTS `theme_reviews`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `theme_reviews` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `theme_id` bigint unsigned NOT NULL,
  `user_id` bigint unsigned NOT NULL,
  `rating` tinyint unsigned NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `body` text COLLATE utf8mb4_unicode_ci,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_theme_user` (`theme_id`,`user_id`),
  CONSTRAINT `fk_tr_theme` FOREIGN KEY (`theme_id`) REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `theme_reviews`
--

LOCK TABLES `theme_reviews` WRITE;
/*!40000 ALTER TABLE `theme_reviews` DISABLE KEYS */;
/*!40000 ALTER TABLE `theme_reviews` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `theme_versions`
--

DROP TABLE IF EXISTS `theme_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `theme_versions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `theme_id` bigint unsigned NOT NULL,
  `version` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `changelog` text COLLATE utf8mb4_unicode_ci,
  `package_path` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `package_hash` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_theme_version` (`theme_id`,`version`),
  CONSTRAINT `fk_tv_theme` FOREIGN KEY (`theme_id`) REFERENCES `theme_marketplace` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `theme_versions`
--

LOCK TABLES `theme_versions` WRITE;
/*!40000 ALTER TABLE `theme_versions` DISABLE KEYS */;
/*!40000 ALTER TABLE `theme_versions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `user_roles`
--

DROP TABLE IF EXISTS `user_roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_roles` (
  `user_id` bigint NOT NULL,
  `role_id` int NOT NULL,
  PRIMARY KEY (`user_id`,`role_id`),
  KEY `fk_user_roles_role` (`role_id`),
  CONSTRAINT `fk_user_roles_role` FOREIGN KEY (`role_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_user_roles_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `user_roles`
--

LOCK TABLES `user_roles` WRITE;
/*!40000 ALTER TABLE `user_roles` DISABLE KEYS */;
INSERT INTO `user_roles` VALUES (1,1),(7,1),(8,1),(1,2),(7,2),(8,2),(1,5),(2,5),(3,5),(4,5),(5,5),(6,5),(7,5),(8,5),(1,6),(2,6),(7,6),(8,6);
/*!40000 ALTER TABLE `user_roles` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `user_stats`
--

DROP TABLE IF EXISTS `user_stats`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_stats` (
  `user_id` bigint NOT NULL,
  `follower_count` int DEFAULT '0',
  `following_count` int DEFAULT '0',
  `post_count` int DEFAULT '0',
  `total_likes_received` int DEFAULT '0',
  `total_views` int DEFAULT '0',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`user_id`),
  CONSTRAINT `user_stats_ibfk_1` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `user_stats`
--

LOCK TABLES `user_stats` WRITE;
/*!40000 ALTER TABLE `user_stats` DISABLE KEYS */;
INSERT INTO `user_stats` VALUES (1,1,0,0,0,0,'2026-03-24 14:40:37'),(3,0,1,0,0,0,'2026-03-24 14:40:37');
/*!40000 ALTER TABLE `user_stats` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `user_wallets`
--

DROP TABLE IF EXISTS `user_wallets`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_wallets` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL,
  `balance` bigint unsigned NOT NULL DEFAULT '0',
  `frozen_balance` bigint unsigned NOT NULL DEFAULT '0',
  `total_recharged` bigint unsigned NOT NULL DEFAULT '0',
  `total_spent` bigint unsigned NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `user_id` (`user_id`),
  KEY `idx_uw_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `user_wallets`
--

LOCK TABLES `user_wallets` WRITE;
/*!40000 ALTER TABLE `user_wallets` DISABLE KEYS */;
/*!40000 ALTER TABLE `user_wallets` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `users`
--

DROP TABLE IF EXISTS `users`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `username` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `email` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'bcrypt hash',
  `display_name` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `avatar_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` enum('active','disabled','banned') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `is_creator` tinyint(1) NOT NULL DEFAULT '0',
  `creator_verified_at` timestamp NULL DEFAULT NULL,
  `email_verified_at` datetime DEFAULT NULL,
  `last_login_at` datetime DEFAULT NULL,
  `login_fail_count` tinyint NOT NULL DEFAULT '0',
  `locked_until` datetime DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_users_uuid` (`uuid`),
  UNIQUE KEY `uk_users_username` (`username`),
  UNIQUE KEY `uk_users_email` (`email`),
  KEY `idx_users_email` (`email`),
  KEY `idx_users_status` (`status`)
) ENGINE=InnoDB AUTO_INCREMENT=9 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `users`
--

LOCK TABLES `users` WRITE;
/*!40000 ALTER TABLE `users` DISABLE KEYS */;
INSERT INTO `users` VALUES (1,'58278cfa-8f2d-40cb-bc08-e7b7c6348c02','admin','admin@example.com','$2b$12$xhwkIr7QIXp0A0/iEuAo9.1b.Ghk730Zd0zYBdlpwaO0x.0FwVuS.','','','active',1,NULL,NULL,'2026-04-08 16:52:40',0,NULL,'2026-03-24 14:00:11','2026-04-08 16:52:40',NULL),(2,'bf1f6804-ebe8-41e9-b183-1aa61d5cd42c','xsb','sxb@sb.com','$2a$12$d1f4TdyO79WN./BuF1vdj.I6lOlhM3PQ73Hv68CWT733l4JBeObIu','','','active',0,NULL,NULL,'2026-03-24 14:46:05',0,NULL,'2026-03-24 14:38:02','2026-03-24 16:59:34',NULL),(3,'a73ecfbb-e1b6-462a-8661-45a4a22fd4fb','testuser1','test1@example.com','$2a$12$HVPEQieK6fr/fBUt.pLuPOzJqd/R/Ye20QUraj.0R57GAkt62qcbm','','','active',0,NULL,NULL,'2026-03-24 22:40:37',0,NULL,'2026-03-24 22:38:56','2026-03-24 22:40:37',NULL),(4,'c6c1fae4-20ac-4ea2-951d-649658df8690','testfix1','testfix1@example.com','$2a$12$rcKN4WuJ.Chwg2XxBYoUVOkubB9K/29sT4iTyT5BNiyAURrJlOI/O','','','active',0,NULL,NULL,NULL,0,NULL,'2026-03-25 11:57:35','2026-03-25 11:57:35',NULL),(5,'edb18b4b-482c-49b4-b0f7-f067410b8e86','testfix2','testfix2@example.com','$2a$12$JwKw1z1dqbL2MLr6Zj9k2./kG7hRcO.0arw62LIPPKtNKqUbgD1aa','','','active',0,NULL,NULL,NULL,0,NULL,'2026-03-25 12:23:18','2026-03-25 12:23:18',NULL),(6,'483276c2-26af-4cda-b2ff-ba99f3de36fc','chenliliang','1446130@qq.com','$2a$12$TvGPtYjEjN4q0bmftJ2ZFOLOPgV5QxoZ8gPJZY9sC2sKFuuFT4Fxq','','','active',0,NULL,NULL,NULL,0,NULL,'2026-04-08 10:52:14','2026-04-08 10:52:14',NULL),(7,'8439e305-e138-47d1-8f29-1d16d5447b0e','ops_admin','ops_admin@example.com','$2a$12$XdFHgbiHzIOp9E/Depz3GOSQnWG/gZ.CCFs.hYIUWWjVJBRifvgbG','','','active',1,'2026-04-08 06:48:32',NULL,'2026-04-08 15:03:49',0,NULL,'2026-04-08 14:48:32','2026-04-08 15:03:49',NULL),(8,'d2d8c57d-0bff-4e43-a24b-2827f3c6960b','platform','platform@example.com','$2a$12$Vh5tIjlR99m8VNEUbDO30uM.bjw1wRrOTDxIlTRXcyJLn.QJX/PpK','','','active',1,'2026-04-08 06:49:09',NULL,'2026-04-08 15:04:06',0,NULL,'2026-04-08 14:48:33','2026-04-08 15:04:06',NULL);
/*!40000 ALTER TABLE `users` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `visitor_plans`
--

DROP TABLE IF EXISTS `visitor_plans`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `visitor_plans` (
  `id` int unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `name` varchar(128) NOT NULL,
  `slug` varchar(128) NOT NULL,
  `description` text,
  `price` decimal(10,2) NOT NULL DEFAULT '0.00',
  `currency` varchar(8) NOT NULL DEFAULT 'CNY',
  `billing_cycle` enum('monthly','quarterly','yearly','lifetime','free') NOT NULL DEFAULT 'monthly',
  `trial_days` int unsigned NOT NULL DEFAULT '0',
  `access_scope` enum('all','tagged') NOT NULL DEFAULT 'all',
  `access_filter` json DEFAULT NULL,
  `tier_level` int unsigned NOT NULL DEFAULT '0',
  `sort_order` int unsigned NOT NULL DEFAULT '0',
  `highlight` tinyint(1) NOT NULL DEFAULT '0',
  `status` enum('active','inactive','archived') NOT NULL DEFAULT 'active',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_vp_tenant_slug` (`tenant_id`,`slug`),
  KEY `idx_vp_tenant_status` (`tenant_id`,`status`),
  CONSTRAINT `visitor_plans_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `visitor_plans`
--

LOCK TABLES `visitor_plans` WRITE;
/*!40000 ALTER TABLE `visitor_plans` DISABLE KEYS */;
INSERT INTO `visitor_plans` VALUES (1,1,'黄金会员','golden','11111',99.00,'CNY','monthly',7,'all',NULL,0,0,1,'active','2026-04-07 02:36:08','2026-04-07 02:36:08');
/*!40000 ALTER TABLE `visitor_plans` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `visitor_subscriptions`
--

DROP TABLE IF EXISTS `visitor_subscriptions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `visitor_subscriptions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `user_id` bigint NOT NULL,
  `plan_id` int unsigned NOT NULL,
  `order_id` bigint unsigned DEFAULT NULL,
  `status` enum('active','trialing','grace_period','expired','canceled','past_due') NOT NULL DEFAULT 'active',
  `started_at` timestamp NOT NULL,
  `expires_at` timestamp NULL DEFAULT NULL,
  `canceled_at` timestamp NULL DEFAULT NULL,
  `trial_ends_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_vs_user_tenant` (`user_id`,`tenant_id`),
  KEY `idx_vs_tenant_plan` (`tenant_id`,`plan_id`),
  KEY `plan_id` (`plan_id`),
  CONSTRAINT `visitor_subscriptions_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `visitor_subscriptions_ibfk_2` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`),
  CONSTRAINT `visitor_subscriptions_ibfk_3` FOREIGN KEY (`plan_id`) REFERENCES `visitor_plans` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `visitor_subscriptions`
--

LOCK TABLES `visitor_subscriptions` WRITE;
/*!40000 ALTER TABLE `visitor_subscriptions` DISABLE KEYS */;
/*!40000 ALTER TABLE `visitor_subscriptions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `wallet_transactions`
--

DROP TABLE IF EXISTS `wallet_transactions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `wallet_transactions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL,
  `type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `amount` bigint NOT NULL,
  `balance_after` bigint unsigned NOT NULL,
  `ref_type` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `ref_id` bigint unsigned DEFAULT NULL,
  `remark` varchar(256) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_wt_user` (`user_id`,`created_at`),
  KEY `idx_wt_ref` (`ref_type`,`ref_id`),
  KEY `idx_wt_type` (`type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `wallet_transactions`
--

LOCK TABLES `wallet_transactions` WRITE;
/*!40000 ALTER TABLE `wallet_transactions` DISABLE KEYS */;
/*!40000 ALTER TABLE `wallet_transactions` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `withdrawal_requests`
--

DROP TABLE IF EXISTS `withdrawal_requests`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `withdrawal_requests` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `creator_id` bigint unsigned NOT NULL,
  `tenant_id` bigint unsigned NOT NULL,
  `ling_amount` bigint unsigned NOT NULL,
  `exchange_rate` decimal(10,4) NOT NULL,
  `fiat_amount_gross` decimal(10,2) NOT NULL,
  `withdrawal_fee_rate` decimal(5,4) NOT NULL,
  `withdrawal_fee_fiat` decimal(10,2) NOT NULL,
  `fiat_amount_net` decimal(10,2) NOT NULL,
  `fiat_currency` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'CNY',
  `payment_channel` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `payment_account` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `auto_approved` tinyint(1) NOT NULL DEFAULT '0',
  `admin_note` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `processed_by` bigint unsigned DEFAULT NULL,
  `processed_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_wr_creator` (`creator_id`,`status`),
  KEY `idx_wr_tenant` (`tenant_id`),
  KEY `idx_wr_status` (`status`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `withdrawal_requests`
--

LOCK TABLES `withdrawal_requests` WRITE;
/*!40000 ALTER TABLE `withdrawal_requests` DISABLE KEYS */;
/*!40000 ALTER TABLE `withdrawal_requests` ENABLE KEYS */;
UNLOCK TABLES;
SET @@SESSION.SQL_LOG_BIN = @MYSQLDUMP_TEMP_LOG_BIN;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

-- Dump completed on 2026-04-20 12:04:35

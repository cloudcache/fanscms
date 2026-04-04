package moderation

import (
	"context"
	"testing"

	"cms/internal/siteconfig"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// siteConfig mirrors siteconfig.SiteConfig for test table creation.
type siteConfig struct {
	ID          uint   `gorm:"primaryKey;autoIncrement"`
	ConfigKey   string `gorm:"type:varchar(128);uniqueIndex"`
	ConfigValue string `gorm:"type:text"`
	ValueType   string `gorm:"type:varchar(10);default:string"`
	Description *string
	UpdatedBy   *uint64
}

func (siteConfig) TableName() string { return "site_configs" }

type tenantRow struct {
	ID                uint64         `gorm:"primaryKey;autoIncrement"`
	ContentModeration string         `gorm:"type:varchar(20);default:'inherit'"`
	CommentModeration string         `gorm:"type:varchar(20);default:'inherit'"`
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (tenantRow) TableName() string { return "tenants" }

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&siteConfig{}, &tenantRow{}))

	// Seed default configs (all moderation off)
	configs := []siteConfig{
		{ConfigKey: "platform.content_moderation", ConfigValue: "false", ValueType: "bool"},
		{ConfigKey: "platform.comment_moderation", ConfigValue: "false", ValueType: "bool"},
		{ConfigKey: "creator.content_moderation_default", ConfigValue: "false", ValueType: "bool"},
		{ConfigKey: "creator.comment_moderation_default", ConfigValue: "false", ValueType: "bool"},
	}
	for _, c := range configs {
		require.NoError(t, db.Create(&c).Error)
	}
	return db
}

func newResolver(db *gorm.DB) *Resolver {
	return NewResolver(db, siteconfig.NewService(db))
}

// ───────── Content Moderation Tests ─────────

func TestNeedsContentModeration_PlatformSite_DefaultOff(t *testing.T) {
	db := setupTestDB(t)
	r := newResolver(db)
	assert.False(t, r.NeedsContentModeration(context.Background(), 0))
}

func TestNeedsContentModeration_PlatformSite_EnabledOn(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "platform.content_moderation").
		Update("config_value", "true")
	r := newResolver(db)
	assert.True(t, r.NeedsContentModeration(context.Background(), 0))
}

func TestNeedsContentModeration_Tenant_Inherit_DefaultOff(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&tenantRow{ID: 10, ContentModeration: "inherit", CommentModeration: "inherit"})
	r := newResolver(db)
	assert.False(t, r.NeedsContentModeration(context.Background(), 10))
}

func TestNeedsContentModeration_Tenant_Inherit_GlobalOn(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "creator.content_moderation_default").
		Update("config_value", "true")
	db.Create(&tenantRow{ID: 11, ContentModeration: "inherit", CommentModeration: "inherit"})
	r := newResolver(db)
	assert.True(t, r.NeedsContentModeration(context.Background(), 11))
}

func TestNeedsContentModeration_Tenant_Required(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&tenantRow{ID: 12, ContentModeration: "required", CommentModeration: "inherit"})
	r := newResolver(db)
	// Should be true regardless of global setting
	assert.True(t, r.NeedsContentModeration(context.Background(), 12))
}

func TestNeedsContentModeration_Tenant_Off_OverridesGlobal(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "creator.content_moderation_default").
		Update("config_value", "true")
	db.Create(&tenantRow{ID: 13, ContentModeration: "off", CommentModeration: "inherit"})
	r := newResolver(db)
	// Tenant explicitly opts out, even if global says required
	assert.False(t, r.NeedsContentModeration(context.Background(), 13))
}

// ───────── Comment Moderation Tests ─────────

func TestNeedsCommentModeration_PlatformSite_DefaultOff(t *testing.T) {
	db := setupTestDB(t)
	r := newResolver(db)
	assert.False(t, r.NeedsCommentModeration(context.Background(), 0))
}

func TestNeedsCommentModeration_PlatformSite_EnabledOn(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "platform.comment_moderation").
		Update("config_value", "true")
	r := newResolver(db)
	assert.True(t, r.NeedsCommentModeration(context.Background(), 0))
}

func TestNeedsCommentModeration_Tenant_Inherit_DefaultOff(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&tenantRow{ID: 20, ContentModeration: "inherit", CommentModeration: "inherit"})
	r := newResolver(db)
	assert.False(t, r.NeedsCommentModeration(context.Background(), 20))
}

func TestNeedsCommentModeration_Tenant_Required(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&tenantRow{ID: 21, ContentModeration: "inherit", CommentModeration: "required"})
	r := newResolver(db)
	assert.True(t, r.NeedsCommentModeration(context.Background(), 21))
}

func TestNeedsCommentModeration_Tenant_Off_OverridesGlobal(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "creator.comment_moderation_default").
		Update("config_value", "true")
	db.Create(&tenantRow{ID: 22, ContentModeration: "inherit", CommentModeration: "off"})
	r := newResolver(db)
	assert.False(t, r.NeedsCommentModeration(context.Background(), 22))
}

func TestNeedsCommentModeration_Tenant_Inherit_GlobalOn(t *testing.T) {
	db := setupTestDB(t)
	db.Model(&siteConfig{}).Where("config_key = ?", "creator.comment_moderation_default").
		Update("config_value", "true")
	db.Create(&tenantRow{ID: 23, ContentModeration: "inherit", CommentModeration: "inherit"})
	r := newResolver(db)
	assert.True(t, r.NeedsCommentModeration(context.Background(), 23))
}

// ───────── Edge Cases ─────────

func TestNeedsContentModeration_NonExistentTenant_FailsOpen(t *testing.T) {
	db := setupTestDB(t)
	r := newResolver(db)
	// Tenant 999 doesn't exist; should fail open (no moderation)
	assert.False(t, r.NeedsContentModeration(context.Background(), 999))
}

func TestContentAndCommentIndependent(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&tenantRow{ID: 30, ContentModeration: "required", CommentModeration: "off"})
	r := newResolver(db)
	assert.True(t, r.NeedsContentModeration(context.Background(), 30))
	assert.False(t, r.NeedsCommentModeration(context.Background(), 30))
}

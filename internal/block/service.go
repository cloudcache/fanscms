package block

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"cms/internal/plangate"
	"cms/pkg/storage"
	"cms/pkg/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrVersionConflict is returned when the content was modified concurrently and
// the caller's version is stale (optimistic concurrency control).
var ErrVersionConflict = errors.New("content was modified by another session")

// allowedImageMIME is the whitelist of MIME types accepted for image upload.
var allowedImageMIME = map[string]bool{
	"image/jpeg":    true,
	"image/png":     true,
	"image/gif":     true,
	"image/webp":    true,
	"image/svg+xml": true,
}

// Content mirrors the columns the markdown service needs from the contents table.
// It is NOT the canonical content model; it exists only to avoid a circular import.
type Content struct {
	ID            uint64 `gorm:"primaryKey"`
	UUID          string `gorm:"type:varchar(36)"`
	Title         string `gorm:"type:varchar(512)"`
	Slug          string `gorm:"type:varchar(512)"`
	BlockFilePath string `gorm:"type:varchar(512)"`
	ContentHash   string `gorm:"type:varchar(64)"`
	Version       uint   `gorm:"default:1"`
}

func (Content) TableName() string { return "contents" }

// ContentVersion stores a snapshot of content for versioning.
type ContentVersion struct {
	ID            uint64 `gorm:"primaryKey;autoIncrement"`
	ContentID     uint64 `gorm:"index"`
	EditorID      uint64 `gorm:"index"`
	Version       uint   `gorm:"index"`
	Title         string `gorm:"type:varchar(512)"`
	BlockFilePath string `gorm:"type:varchar(512)"`
	ContentHash   string `gorm:"type:varchar(64)"`
	ChangeNote    string `gorm:"type:varchar(256)"`
	CreatedAt     time.Time
}

func (ContentVersion) TableName() string { return "content_versions" }

// MarkdownService contains the business logic for markdown content operations.
type MarkdownService struct {
	db              *gorm.DB
	contentFilePath string
	mediaStorage    storage.Storage
}

// NewMarkdownService creates a new MarkdownService.
func NewMarkdownService(db *gorm.DB, contentFilePath string, mediaStorage storage.Storage) *MarkdownService {
	return &MarkdownService{
		db:              db,
		contentFilePath: contentFilePath,
		mediaStorage:    mediaStorage,
	}
}

// GetMarkdown reads the raw markdown from the file for the given content.
func (s *MarkdownService) GetMarkdown(ctx context.Context, contentID uint64) (string, error) {
	var content Content
	if err := s.db.WithContext(ctx).Select("id", "block_file_path").First(&content, contentID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", fmt.Errorf("content not found")
		}
		return "", fmt.Errorf("query content: %w", err)
	}

	if content.BlockFilePath == "" {
		return "", nil
	}

	md, err := ReadMarkdownFile(s.contentFilePath, content.BlockFilePath)
	if err != nil {
		return "", fmt.Errorf("read markdown: %w", err)
	}
	return md, nil
}

// GetParsedMarkdown reads the markdown file and parses it into sections with access tags.
func (s *MarkdownService) GetParsedMarkdown(ctx context.Context, contentID uint64) (*ParsedMarkdown, error) {
	md, err := s.GetMarkdown(ctx, contentID)
	if err != nil {
		return nil, err
	}
	return ParseAccessTags(md), nil
}

// SaveMarkdown validates, persists, and checksums markdown data for a content item.
// The version is allocated from the authoritative contents.version counter. When
// autoSave is false, the counter is bumped atomically (guarded by the version the
// caller loaded) and a content_version row is inserted; autosave only updates the
// pending file pointer.
func (s *MarkdownService) SaveMarkdown(ctx context.Context, contentID, editorID uint64, markdown string, autoSave bool) error {
	markdown = utils.NormalizeWrappedTableLines(markdown)

	var content Content
	if err := s.db.WithContext(ctx).Select("id", "uuid", "title", "version").First(&content, contentID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("content not found")
		}
		return fmt.Errorf("query content: %w", err)
	}

	// Next version is always contents.version+1. For autosave the pending file is
	// rewritten in place at that slot; for an explicit save the counter is bumped
	// below so the slot becomes a committed history entry.
	nextVersion := content.Version + 1
	filePath := GenerateMarkdownFilePath(content.UUID, nextVersion)

	// Compute SHA256 hash of the markdown content.
	hash := sha256.Sum256([]byte(markdown))
	contentHash := hex.EncodeToString(hash[:])

	// Write markdown file to disk.
	if err := WriteMarkdownFile(s.contentFilePath, filePath, markdown); err != nil {
		return fmt.Errorf("write markdown file: %w", err)
	}

	// Update content record and optionally create a version inside a transaction.
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if autoSave {
			// Guard by version even though autosave does not bump it: if an explicit
			// save/rollback advanced the version meanwhile, this stale autosave must
			// not clobber the committed block_file_path/content_hash.
			res := tx.Model(&Content{}).
				Where("id = ? AND version = ?", contentID, content.Version).
				Updates(map[string]interface{}{
					"block_file_path": filePath,
					"content_hash":    contentHash,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return ErrVersionConflict
			}
			return nil
		}

		// Explicit save: bump the counter only if nobody else moved it since load.
		res := tx.Model(&Content{}).
			Where("id = ? AND version = ?", contentID, content.Version).
			Updates(map[string]interface{}{
				"version":         nextVersion,
				"block_file_path": filePath,
				"content_hash":    contentHash,
			})
		if res.Error != nil {
			return fmt.Errorf("update content: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrVersionConflict
		}

		cv := ContentVersion{
			ContentID:     contentID,
			EditorID:      editorID,
			Version:       nextVersion,
			Title:         content.Title,
			BlockFilePath: filePath,
			ContentHash:   contentHash,
			CreatedAt:     time.Now(),
		}
		if err := tx.Create(&cv).Error; err != nil {
			return fmt.Errorf("create content version: %w", err)
		}
		return nil
	})
}

// GetFilteredContent reads markdown for a content item and filters it by the user's access level.
// Gated sections the user cannot access are replaced with a placeholder.
func (s *MarkdownService) GetFilteredContent(ctx context.Context, contentID uint64, userAccess *UserAccessInfo) (string, error) {
	parsed, err := s.GetParsedMarkdown(ctx, contentID)
	if err != nil {
		return "", err
	}
	return FilterByAccess(parsed, userAccess), nil
}

// MediaRecord mirrors the media table for inserting image records.
type MediaRecord struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement"`
	UUID        string    `gorm:"type:varchar(36);uniqueIndex"`
	TenantID    uint64    `gorm:"column:tenant_id"`
	UploaderID  uint64    `gorm:"column:uploader_id"`
	Filename    string    `gorm:"type:varchar(255)"`
	StoragePath string    `gorm:"type:varchar(512)"`
	PublicURL   *string   `gorm:"type:varchar(512);column:public_url"`
	MimeType    string    `gorm:"type:varchar(128)"`
	FileSize    int64     `gorm:"column:file_size"`
	AccessLevel string    `gorm:"type:varchar(20);default:public"`
	CreatedAt   time.Time `gorm:"autoCreateTime"`
}

func (MediaRecord) TableName() string { return "media" }

// UploadImage validates and stores an image uploaded from the markdown editor.
// It also creates a media record so the image can be served via /api/v1/media/:id/file.
func (s *MarkdownService) UploadImage(ctx context.Context, contentID uint64, file multipart.File, header *multipart.FileHeader) (string, error) {
	// Resolve tenant from content record early — needed for plan-aware size check.
	var contentMeta struct {
		AuthorID uint64 `gorm:"column:author_id"`
		TenantID uint64 `gorm:"column:tenant_id"`
	}
	if err := s.db.Table("contents").
		Select("author_id, tenant_id").
		Where("id = ?", contentID).
		Scan(&contentMeta).Error; err != nil {
		return "", fmt.Errorf("load content meta: %w", err)
	}

	// Read first 512 bytes to detect MIME type from magic bytes.
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read file header: %w", err)
	}
	mimeType := http.DetectContentType(buf[:n])

	if !allowedImageMIME[mimeType] {
		return "", fmt.Errorf("unsupported image type: %s", mimeType)
	}

	// Enforce per-plan / global media upload size limit.
	const defaultImageFallback = 200 * 1024 * 1024 // 200 MB if no config
	maxBytes := plangate.ResolveMediaSizeBytes(ctx, s.db, contentMeta.TenantID, defaultImageFallback)
	if maxBytes > 0 && header.Size > maxBytes {
		maxMB := maxBytes / (1024 * 1024)
		return "", fmt.Errorf("image exceeds the %d MB upload limit for your plan. Please upgrade or contact the administrator", maxMB)
	}

	// Seek back to start so the full file can be saved.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("seek file: %w", err)
	}

	filename := normalizeUploadFilename(header.Filename, mimeType, time.Now())
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = mimeExtension(mimeType)
	}

	now := time.Now()
	fileUUID := uuid.New().String()
	storagePath := fmt.Sprintf("markdown/%d/images/%s/%s/%s%s",
		contentID,
		now.Format("2006"),
		now.Format("01"),
		fileUUID,
		ext,
	)

	fileSize := header.Size
	// Stream to storage when supported, so a large image is not fully buffered in
	// memory (the body itself is already capped by middleware.MaxBodyBytes).
	if sr, ok := s.mediaStorage.(interface {
		SaveReader(string, io.Reader) error
	}); ok {
		if err := sr.SaveReader(storagePath, file); err != nil {
			return "", fmt.Errorf("save image: %w", err)
		}
	} else {
		data, err := io.ReadAll(file)
		if err != nil {
			return "", fmt.Errorf("read file: %w", err)
		}
		if err := s.mediaStorage.Save(storagePath, data); err != nil {
			return "", fmt.Errorf("save image: %w", err)
		}
		fileSize = int64(len(data))
	}

	// Build the public URL based on the UUID (not the storage path).
	publicURL := fmt.Sprintf("/api/v1/media/%s/file", fileUUID)

	// Create a media record so the image can be served via /api/v1/media/:id/file.
	record := &MediaRecord{
		UUID:        fileUUID,
		TenantID:    contentMeta.TenantID,
		UploaderID:  contentMeta.AuthorID,
		Filename:    filename,
		StoragePath: storagePath,
		PublicURL:   &publicURL,
		MimeType:    mimeType,
		FileSize:    fileSize,
		AccessLevel: "public",
		CreatedAt:   now,
	}
	if err := s.db.Create(record).Error; err != nil {
		return "", fmt.Errorf("create media record: %w", err)
	}

	return publicURL, nil
}

func normalizeUploadFilename(name, mimeType string, now time.Time) string {
	base := strings.TrimSpace(filepath.Base(name))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "image-" + now.Format("20060102-150405") + mimeExtension(mimeType)
	}

	lower := strings.ToLower(base)
	if lower == "image.png" || lower == "image.jpg" || lower == "image.jpeg" || lower == "image.gif" || lower == "image.webp" || lower == "blob" {
		ext := filepath.Ext(base)
		if ext == "" {
			ext = mimeExtension(mimeType)
		}
		return "image-" + now.Format("20060102-150405") + ext
	}
	return base
}

// mimeExtension returns a file extension for common image MIME types.
func mimeExtension(mime string) string {
	switch {
	case strings.Contains(mime, "jpeg"):
		return ".jpg"
	case strings.Contains(mime, "png"):
		return ".png"
	case strings.Contains(mime, "gif"):
		return ".gif"
	case strings.Contains(mime, "webp"):
		return ".webp"
	case strings.Contains(mime, "svg"):
		return ".svg"
	default:
		return ".bin"
	}
}

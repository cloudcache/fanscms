package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"cms/internal/config"
	"cms/internal/plangate"
	"cms/pkg/middleware"
	"cms/pkg/storage"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// allowedMIMETypes is the set of MIME types accepted for media upload,
// validated by reading file header magic bytes.
var allowedMIMETypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"image/webp":      true,
	"image/svg+xml":   true,
	"video/mp4":       true,
	"video/webm":      true,
	"video/quicktime": true,
	"audio/mpeg":      true,
	"audio/ogg":       true,
	"audio/wav":       true,
	"application/pdf": true,
}

// MediaService contains the business logic for media operations.
type MediaService struct {
	repo    *MediaRepository
	storage *storage.LocalStorage
	cfg     *config.MediaConfig
	db      *gorm.DB
}

// NewMediaService creates a new MediaService.
func NewMediaService(repo *MediaRepository, st *storage.LocalStorage, cfg *config.MediaConfig) *MediaService {
	return &MediaService{
		repo:    repo,
		storage: st,
		cfg:     cfg,
		db:      repo.db,
	}
}

// Upload validates the uploaded file by reading its magic bytes, stores it, and
// creates a media database record.
func (s *MediaService) Upload(ctx context.Context, tenantID uint64, uploaderID uint64, file multipart.File, header *multipart.FileHeader, altText string, accessLevel string) (*Media, error) {
	// Read first 512 bytes to detect MIME from magic bytes.
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read file header: %w", err)
	}
	detectedMIME := detectUploadMIME(header, http.DetectContentType(buf[:n]))

	if !isAllowedUploadMIME(detectedMIME) {
		return nil, fmt.Errorf("unsupported file type: %s", detectedMIME)
	}

	// Enforce per-plan / global media upload size limit.
	// For video the config fallback is MaxVideoSize; for everything else MaxImageSize.
	fallback := s.cfg.MaxImageSize
	if strings.HasPrefix(detectedMIME, "video/") {
		fallback = s.cfg.MaxVideoSize
	}
	maxBytes := plangate.ResolveMediaSizeBytes(ctx, s.db, tenantID, fallback)
	if maxBytes > 0 && header.Size > maxBytes {
		maxMB := maxBytes / (1024 * 1024)
		return nil, fmt.Errorf("file exceeds the %d MB upload limit for your plan. Please upgrade or contact the administrator", maxMB)
	}

	// Enforce the plan's total storage quota (report 12 §P1). Blocks further uploads
	// once the tenant is at/over its storage_mb limit, preventing unbounded growth.
	if tenantID > 0 {
		res, qerr := plangate.NewGate(s.db).CheckQuota(ctx, tenantID, "storage_mb")
		if qerr != nil {
			return nil, fmt.Errorf("检查存储配额失败，请稍后重试")
		}
		if res == nil || !res.Allowed {
			return nil, fmt.Errorf("storage quota exceeded for your plan. Please free up space or upgrade")
		}
	}

	// Seek back to the beginning to read the full file.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek file: %w", err)
	}

	filename := normalizeUploadFilename(header.Filename, detectedMIME, time.Now())
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = extensionFromMIME(detectedMIME)
	}

	now := time.Now()
	fileUUID := uuid.New().String()
	storagePath := fmt.Sprintf("tenant_%d/%s/%s/%s%s", tenantID, now.Format("2006"), now.Format("01"), fileUUID, ext)

	// Stream the file to storage instead of buffering it all in memory.
	// `file` was already seeked back to the start above; SaveReader copies it
	// incrementally so large video uploads do not blow up server memory.
	if err := s.storage.SaveReader(storagePath, file); err != nil {
		return nil, fmt.Errorf("save file: %w", err)
	}

	publicURL := fmt.Sprintf("/api/v1/media/%s/file", fileUUID)

	if accessLevel == "" {
		accessLevel = "public"
	}

	m := &Media{
		UUID:        fileUUID,
		TenantID:    tenantID,
		UploaderID:  uploaderID,
		Filename:    filename,
		StoragePath: storagePath,
		PublicURL:   &publicURL,
		MimeType:    detectedMIME,
		FileSize:    header.Size,
		AltText:     nilIfEmpty(altText),
		AccessLevel: accessLevel,
		CreatedAt:   now,
	}

	if err := s.repo.WithContext(ctx).Create(m); err != nil {
		return nil, fmt.Errorf("create media record: %w", err)
	}

	return m, nil
}

// List returns a paginated list of media matching the given parameters.
func (s *MediaService) List(ctx context.Context, params ListParams) ([]Media, int64, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 100 {
		params.PerPage = 20
	}
	return s.repo.WithContext(ctx).List(params)
}

// GetByID retrieves a media record by internal ID.
func (s *MediaService) GetByID(ctx context.Context, id uint64) (*Media, error) {
	return s.repo.WithContext(ctx).FindByID(id)
}

// GetByUUID retrieves a media record by UUID.
func (s *MediaService) GetByUUID(ctx context.Context, uuid string, tenantID uint64) (*Media, error) {
	if tenantID > 0 {
		return s.repo.WithContext(ctx).FindByUUIDAndTenant(uuid, tenantID)
	}
	return s.repo.WithContext(ctx).FindByUUID(uuid)
}

// Delete removes a media record. Authors can only delete their own media;
// admins can delete any media.
func (s *MediaService) Delete(ctx context.Context, mediaUUID string, userID uint64, userRole string, tenantID uint64) error {
	var m *Media
	var err error
	if tenantID > 0 && !middleware.HasMinRole(userRole, "admin") {
		m, err = s.repo.WithContext(ctx).FindByUUIDAndTenant(mediaUUID, tenantID)
	} else {
		m, err = s.repo.WithContext(ctx).FindByUUID(mediaUUID)
	}
	if err != nil {
		return fmt.Errorf("media not found")
	}

	if m.UploaderID != userID && !middleware.HasMinRole(userRole, "admin") {
		return fmt.Errorf("forbidden: you can only delete your own media")
	}

	// Remove file from storage.
	_ = s.storage.Delete(m.StoragePath)

	return s.repo.WithContext(ctx).DeleteByUUID(mediaUUID)
}

// GetFileAccess checks whether the requesting user may access the media file
// and returns the storage path if allowed.
func (s *MediaService) GetFileAccess(ctx context.Context, mediaUUID string, userID uint64, userRole string, tenantID uint64) (string, string, error) {
	var m *Media
	var err error
	if tenantID > 0 && !middleware.HasMinRole(userRole, "admin") {
		m, err = s.repo.WithContext(ctx).FindByUUIDAndTenant(mediaUUID, tenantID)
		if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
			// Backward compatibility for legacy records created before tenant_id backfill.
			legacy, legacyErr := s.repo.WithContext(ctx).FindByUUID(mediaUUID)
			if legacyErr == nil && legacy.TenantID == 0 {
				m = legacy
				err = nil
			}
		}
	} else {
		m, err = s.repo.WithContext(ctx).FindByUUID(mediaUUID)
	}
	if err != nil {
		return "", "", fmt.Errorf("media not found")
	}

	switch m.AccessLevel {
	case "public":
		// Everyone can access.
	default:
		// For non-public media, require at least an authenticated user.
		if userID == 0 {
			return "", "", fmt.Errorf("authentication required")
		}
	}

	return m.StoragePath, m.MimeType, nil
}

func normalizeUploadFilename(name, mimeType string, now time.Time) string {
	base := strings.TrimSpace(filepath.Base(name))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "upload-" + now.Format("20060102-150405") + extensionFromMIME(mimeType)
	}

	lower := strings.ToLower(base)
	if lower == "image.png" || lower == "image.jpg" || lower == "image.jpeg" || lower == "image.gif" || lower == "image.webp" || lower == "blob" {
		ext := filepath.Ext(base)
		if ext == "" {
			ext = extensionFromMIME(mimeType)
		}
		return "image-" + now.Format("20060102-150405") + ext
	}
	return base
}

// extensionFromMIME returns a file extension for common MIME types.
func extensionFromMIME(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	case "audio/mpeg":
		return ".mp3"
	case "audio/ogg":
		return ".ogg"
	case "audio/wav":
		return ".wav"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}

func detectUploadMIME(header *multipart.FileHeader, sniffed string) string {
	sniffed = strings.TrimSpace(strings.ToLower(sniffed))
	if sniffed != "application/octet-stream" {
		return sniffed
	}
	if header == nil || !isVideoExtension(header.Filename) {
		return sniffed
	}
	switch strings.ToLower(filepath.Ext(header.Filename)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov", ".qt":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	default:
		return sniffed
	}
}

func isAllowedUploadMIME(mimeType string) bool {
	return allowedMIMETypes[strings.TrimSpace(strings.ToLower(mimeType))]
}

func isVideoExtension(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".mp4", ".m4v", ".mov", ".qt", ".webm":
		return true
	default:
		return false
	}
}

// nilIfEmpty returns a pointer to s if non-empty, or nil otherwise.
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

package build

import (
	"fmt"
	"log"

	"gorm.io/gorm"
)

// Notifier writes build notifications to the database.
type Notifier struct {
	db *gorm.DB
}

// NewNotifier creates a new Notifier.
func NewNotifier(db *gorm.DB) *Notifier {
	return &Notifier{db: db}
}

// NotifySuccess creates a success notification for the tenant.
func (n *Notifier) NotifySuccess(tenantID, buildID uint64, pagesBuilt uint, durationMs uint) {
	detail := fmt.Sprintf("成功构建 %d 个页面，耗时 %dms", pagesBuilt, durationMs)
	n.write(tenantID, buildID, "success", "构建成功", detail)
}

// NotifyFailure creates a failure notification with friendly error details.
func (n *Notifier) NotifyFailure(tenantID, buildID uint64, buildErr error) {
	friendly := ParseBuildError(buildErr)
	detail := friendly.String() + "\n\n最近成功版本仍在线上。"
	n.write(tenantID, buildID, "failure", friendly.Title, detail)
}

// NotifyRollback creates a rollback notification.
func (n *Notifier) NotifyRollback(tenantID, buildID uint64, targetBuildID uint64) {
	detail := fmt.Sprintf("已回退到构建 #%d 的版本", targetBuildID)
	n.write(tenantID, buildID, "rollback", "版本已回退", detail)
}

func (n *Notifier) write(tenantID, buildID uint64, typ, title, detail string) {
	notification := BuildNotification{
		TenantID: tenantID,
		BuildID:  buildID,
		Type:     typ,
		Title:    title,
		Detail:   &detail,
	}
	if err := n.db.Create(&notification).Error; err != nil {
		log.Printf("[build] failed to write notification: %v", err)
	}
}

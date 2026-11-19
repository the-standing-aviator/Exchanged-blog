package repositories

import (
	"exchangeapp/models"

	"gorm.io/gorm"
)

// NotificationRepository 通知数据访问接口。
type NotificationRepository interface {
	// Create 写入一条通知。
	Create(notification *models.Notification) error
	// ListByRecipient 分页查某人的通知，按时间倒序，预加载触发者与文章。
	ListByRecipient(recipientID uint, unreadOnly bool, offset, limit int) ([]models.Notification, int64, error)
	// CountUnread 未读数。前端轮询这个接口。
	CountUnread(recipientID uint) (int64, error)
	// MarkRead 把单条通知标记为已读。
	// 只允许标记自己的通知——WHERE 条件里带 recipientID 就是权限校验。
	MarkRead(id, recipientID uint) error
	// MarkAllRead 把某人的所有未读标记为已读。
	MarkAllRead(recipientID uint) error
}

type notificationRepository struct {
	db *gorm.DB
}

func NewNotificationRepository(db *gorm.DB) NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) Create(notification *models.Notification) error {
	return r.db.Create(notification).Error
}

// ListByRecipient 分页查通知。
//
// 两个查询都走索引：
//   - 列表：(recipient_id, created_at) 覆盖 WHERE + ORDER BY
//   - 计数：unreadOnly 时走 (recipient_id, is_read)
//
// Preload("Actor") 与 Preload("Article") 是批量查询（IN ?），
// 整页只多两次 SQL，不会 N+1。
func (r *notificationRepository) ListByRecipient(
	recipientID uint, unreadOnly bool, offset, limit int,
) ([]models.Notification, int64, error) {
	var (
		list  []models.Notification
		total int64
	)

	base := r.db.Model(&models.Notification{}).Where("recipient_id = ?", recipientID)
	if unreadOnly {
		base = base.Where("is_read = ?", false)
	}

	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := base.
		Preload("Actor").
		Preload("Article").
		Preload("Comment").
		Order("created_at DESC").
		Offset(offset).
		Limit(limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

func (r *notificationRepository) CountUnread(recipientID uint) (int64, error) {
	var count int64
	if err := r.db.Model(&models.Notification{}).
		Where("recipient_id = ? AND is_read = ?", recipientID, false).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// MarkRead 标记单条已读。
//
// WHERE 里同时带 recipient_id 是权限校验的一部分：
// 即使客户端猜到别人的通知 ID，也改不了别人的通知。
// 这种「把权限写进查询条件」比「先查再判断」更可靠——
// 少一次查询，也不会因为忘记判断而漏掉。
func (r *notificationRepository) MarkRead(id, recipientID uint) error {
	result := r.db.Model(&models.Notification{}).
		Where("id = ? AND recipient_id = ?", id, recipientID).
		UpdateColumn("is_read", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *notificationRepository) MarkAllRead(recipientID uint) error {
	return r.db.Model(&models.Notification{}).
		Where("recipient_id = ? AND is_read = ?", recipientID, false).
		UpdateColumn("is_read", true).Error
}

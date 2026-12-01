package model

import (
	"strings"

	"cf_outlook/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Email struct {
	ID            string  `gorm:"type:varchar(191);primaryKey" json:"id"`
	UserID        string  `gorm:"type:varchar(64);not null;index:idx_em_user_recv,priority:1;index:idx_em_user_acc_recv,priority:1;index:idx_em_user_acc_read,priority:1" json:"user_id"`
	AccountEmail  string  `gorm:"type:varchar(191);not null;index:idx_em_user_acc_recv,priority:2;index:idx_em_user_acc_read,priority:2" json:"account_email"`
	Subject       string  `gorm:"type:varchar(512)" json:"subject"`
	SenderName    string  `gorm:"type:varchar(255)" json:"sender_name"`
	SenderAddress string  `gorm:"type:varchar(255)" json:"sender_address"`
	ReceivedAt    string  `gorm:"type:varchar(64);not null;index:idx_em_user_recv,priority:2;index:idx_em_user_acc_recv,priority:3" json:"received_at"`
	BodyPreview   string  `gorm:"type:text" json:"body_preview"`
	BodyHTML      string  `gorm:"type:longtext" json:"body_html,omitempty"`
	HasBody       int     `gorm:"->;-:migration" json:"has_body,omitempty"`
	ExtractedCode *string `gorm:"type:varchar(64);index" json:"extracted_code,omitempty"`
	IsJunk        int     `gorm:"default:0;index" json:"is_junk"`
	IsRead        int     `gorm:"default:0;index;index:idx_em_user_acc_read,priority:3" json:"is_read"`
	RawHeaders    *string `gorm:"type:longtext" json:"raw_headers,omitempty"`
}

type EmailQueryOptions struct {
	AccountEmail *string
	IsJunk       *bool
	HasCode      bool
	UnreadOnly   bool
	IncludeBody  bool
	Search       *string
	Limit        int
	Offset       int
}

type EmailFilterParams struct {
	AccountEmail string `json:"account_email,omitempty"`
	Folder       string `json:"folder,omitempty"`     // 'inbox' | 'code_radar' | 'junk'
	SubFilter    string `json:"sub_filter,omitempty"` // 'all' | 'unread' | 'code'
	Search       string `json:"search,omitempty"`
}

type EmailActionTarget struct {
	ID           string `json:"id"`
	AccountEmail string `json:"account_email"`
	ReceivedAt   string `json:"received_at"`
	IsRead       int    `json:"is_read"`
}

func (Email) TableName() string {
	return "emails"
}

func ListEmails(userID string, opts EmailQueryOptions) ([]Email, error) {
	var list []Email
	query := common.DB.Model(&Email{}).Where("user_id = ?", userID)

	if !opts.IncludeBody {
		query = query.Select("id, user_id, account_email, subject, sender_name, sender_address, received_at, body_preview, extracted_code, is_junk, is_read, CASE WHEN body_html IS NOT NULL AND body_html != '' THEN 1 ELSE 0 END AS has_body")
	}

	if opts.AccountEmail != nil && *opts.AccountEmail != "" {
		query = query.Where("LOWER(account_email) = ?", strings.ToLower(strings.TrimSpace(*opts.AccountEmail)))
	}

	if opts.IsJunk != nil {
		junkVal := 0
		if *opts.IsJunk {
			junkVal = 1
		}
		query = query.Where("is_junk = ?", junkVal)
	}

	if opts.HasCode {
		query = query.Where("extracted_code IS NOT NULL AND extracted_code != ''")
	}

	if opts.UnreadOnly {
		query = query.Where("is_read = 0")
	}

	if opts.Search != nil && strings.TrimSpace(*opts.Search) != "" {
		s := "%" + strings.ToLower(strings.TrimSpace(*opts.Search)) + "%"
		query = query.Where(
			"(LOWER(subject) LIKE ? OR LOWER(sender_name) LIKE ? OR LOWER(sender_address) LIKE ? OR LOWER(account_email) LIKE ? OR LOWER(body_preview) LIKE ? OR LOWER(extracted_code) LIKE ?)",
			s, s, s, s, s, s,
		)
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}

	query = query.Order("received_at desc").Limit(limit)
	if opts.Offset > 0 {
		query = query.Offset(opts.Offset)
	}

	err := query.Find(&list).Error
	return list, err
}

func GetEmailByID(userID, emailID string) (*Email, error) {
	var mail Email
	err := common.DB.Where("id = ? AND user_id = ?", emailID, userID).First(&mail).Error
	if err != nil {
		return nil, err
	}
	if mail.BodyHTML != "" {
		mail.HasBody = 1
	}
	return &mail, nil
}

// SaveEmailsBatch 批量插入新邮件 (ON CONFLICT DO NOTHING 避免重复覆写)
func SaveEmailsBatch(emails []Email) error {
	if len(emails) == 0 {
		return nil
	}

	const chunkSize = 50
	return common.DB.Transaction(func(tx *gorm.DB) error {
		for i := 0; i < len(emails); i += chunkSize {
			end := i + chunkSize
			if end > len(emails) {
				end = len(emails)
			}
			chunk := emails[i:end]

			err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "id"}},
				DoNothing: true,
			}).Create(&chunk).Error

			if err != nil {
				return err
			}
		}
		return nil
	})
}

func CountUnreadForAccount(userID, accountEmail string) (int, error) {
	var cnt int64
	err := common.DB.Model(&Email{}).
		Where("user_id = ? AND LOWER(account_email) = ? AND is_read = 0", userID, strings.ToLower(accountEmail)).
		Count(&cnt).Error
	return int(cnt), err
}

func UpdateEmailReadStatus(userID, emailID string, isRead bool) (*EmailActionTarget, error) {
	var target EmailActionTarget
	if err := common.DB.Model(&Email{}).
		Select("id, account_email, received_at, is_read").
		Where("id = ? AND user_id = ?", emailID, userID).
		First(&target).Error; err != nil {
		return nil, err
	}

	if _, err := BatchUpdateEmailsRead(userID, []EmailActionTarget{target}, isRead); err != nil {
		return nil, err
	}
	return &target, nil
}

func DeleteEmail(userID, emailID string) (*EmailActionTarget, error) {
	var target EmailActionTarget
	if err := common.DB.Model(&Email{}).
		Select("id, account_email, received_at, is_read").
		Where("id = ? AND user_id = ?", emailID, userID).
		First(&target).Error; err != nil {
		return nil, err
	}

	if _, err := BatchDeleteEmails(userID, []EmailActionTarget{target}); err != nil {
		return nil, err
	}
	return &target, nil
}

func QueryEmailsForBatchAction(userID string, ids []string, filter *EmailFilterParams, onlyUnread bool) ([]EmailActionTarget, error) {
	if len(ids) > 0 {
		var result []EmailActionTarget
		const chunkSize = 85
		for i := 0; i < len(ids); i += chunkSize {
			end := i + chunkSize
			if end > len(ids) {
				end = len(ids)
			}
			var chunk []EmailActionTarget
			if err := common.DB.Model(&Email{}).
				Select("id, account_email, received_at, is_read").
				Where("user_id = ? AND id IN ?", userID, ids[i:end]).
				Find(&chunk).Error; err != nil {
				return nil, err
			}
			result = append(result, chunk...)
		}
		return result, nil
	}

	query := common.DB.Model(&Email{}).
		Select("id, account_email, received_at, is_read").
		Where("user_id = ?", userID)

	if filter != nil {
		if strings.TrimSpace(filter.AccountEmail) != "" {
			query = query.Where("LOWER(account_email) = ?", strings.ToLower(strings.TrimSpace(filter.AccountEmail)))
		}
		switch filter.Folder {
		case "inbox":
			query = query.Where("is_junk = 0")
		case "junk":
			query = query.Where("is_junk = 1")
		case "code_radar":
			query = query.Where("extracted_code IS NOT NULL AND extracted_code != ''")
		}
		switch filter.SubFilter {
		case "unread":
			query = query.Where("is_read = 0")
		case "code":
			query = query.Where("extracted_code IS NOT NULL AND extracted_code != ''")
		}
		if strings.TrimSpace(filter.Search) != "" {
			s := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			query = query.Where(
				"(LOWER(subject) LIKE ? OR LOWER(sender_name) LIKE ? OR LOWER(sender_address) LIKE ? OR LOWER(account_email) LIKE ? OR LOWER(body_preview) LIKE ? OR LOWER(extracted_code) LIKE ?)",
				s, s, s, s, s, s,
			)
		}
	}

	if onlyUnread {
		query = query.Where("is_read = 0")
	}

	var result []EmailActionTarget
	err := query.Find(&result).Error
	return result, err
}

func refreshAffectedAccounts(tx *gorm.DB, userID string, affectedEmails []string, refreshCodes bool) ([]AccountSummaryUpdate, error) {
	updates := make([]AccountSummaryUpdate, 0, len(affectedEmails))
	for _, accEmail := range affectedEmails {
		lowEmail := strings.ToLower(accEmail)
		var unreadCnt int64
		if err := tx.Model(&Email{}).
			Where("user_id = ? AND LOWER(account_email) = ? AND is_read = 0", userID, lowEmail).
			Count(&unreadCnt).Error; err != nil {
			return nil, err
		}

		patch := map[string]interface{}{
			"unread_count": int(unreadCnt),
		}

		if refreshCodes {
			var latest Email
			err := tx.Select("extracted_code, received_at").
				Where("user_id = ? AND LOWER(account_email) = ? AND extracted_code IS NOT NULL AND extracted_code != ''", userID, lowEmail).
				Order("received_at desc").
				First(&latest).Error
			if err == nil && latest.ExtractedCode != nil {
				patch["latest_code"] = *latest.ExtractedCode
				patch["latest_code_time"] = latest.ReceivedAt
			} else {
				patch["latest_code"] = nil
				patch["latest_code_time"] = nil
			}
		}

		if err := tx.Model(&Account{}).
			Where("user_id = ? AND LOWER(email) = ?", userID, lowEmail).
			Updates(patch).Error; err != nil {
			return nil, err
		}

		var acc Account
		if err := tx.Select("id, email, unread_count, last_email_received_at, latest_code, latest_code_time").
			Where("user_id = ? AND LOWER(email) = ?", userID, lowEmail).
			First(&acc).Error; err == nil {
			updates = append(updates, AccountSummaryUpdate{
				ID:                  acc.ID,
				Email:               acc.Email,
				UnreadCount:         acc.UnreadCount,
				LastEmailReceivedAt: acc.LastEmailReceivedAt,
				LatestCode:          acc.LatestCode,
				LatestCodeTime:      acc.LatestCodeTime,
			})
		}
	}
	return updates, nil
}

func BatchUpdateEmailsRead(userID string, targets []EmailActionTarget, isRead bool) ([]AccountSummaryUpdate, error) {
	if len(targets) == 0 {
		return []AccountSummaryUpdate{}, nil
	}

	readVal := 0
	if isRead {
		readVal = 1
	}

	ids := make([]string, 0, len(targets))
	emailSet := make(map[string]struct{})
	affectedEmails := make([]string, 0)
	for _, t := range targets {
		ids = append(ids, t.ID)
		low := strings.ToLower(t.AccountEmail)
		if _, ok := emailSet[low]; !ok {
			emailSet[low] = struct{}{}
			affectedEmails = append(affectedEmails, low)
		}
	}

	var updatedAccounts []AccountSummaryUpdate
	err := common.DB.Transaction(func(tx *gorm.DB) error {
		const chunkSize = 85
		for i := 0; i < len(ids); i += chunkSize {
			end := i + chunkSize
			if end > len(ids) {
				end = len(ids)
			}
			if err := tx.Model(&Email{}).
				Where("user_id = ? AND id IN ?", userID, ids[i:end]).
				Update("is_read", readVal).Error; err != nil {
				return err
			}
		}

		var err error
		updatedAccounts, err = refreshAffectedAccounts(tx, userID, affectedEmails, false)
		return err
	})
	return updatedAccounts, err
}

func BatchDeleteEmails(userID string, targets []EmailActionTarget) ([]AccountSummaryUpdate, error) {
	if len(targets) == 0 {
		return []AccountSummaryUpdate{}, nil
	}

	ids := make([]string, 0, len(targets))
	maxReceived := make(map[string]string)
	affectedEmails := make([]string, 0)
	for _, t := range targets {
		ids = append(ids, t.ID)
		low := strings.ToLower(t.AccountEmail)
		prev, exists := maxReceived[low]
		if !exists {
			affectedEmails = append(affectedEmails, low)
			maxReceived[low] = t.ReceivedAt
		} else if t.ReceivedAt > prev {
			maxReceived[low] = t.ReceivedAt
		}
	}

	var updatedAccounts []AccountSummaryUpdate
	err := common.DB.Transaction(func(tx *gorm.DB) error {
		// 1. 推进账号增量水位线防复活
		for accEmail, maxRec := range maxReceived {
			if maxRec == "" {
				continue
			}
			var acc Account
			if err := tx.Select("id, last_email_received_at").
				Where("user_id = ? AND LOWER(email) = ?", userID, accEmail).
				First(&acc).Error; err == nil {
				if acc.LastEmailReceivedAt == nil || *acc.LastEmailReceivedAt < maxRec {
					if err := tx.Model(&Account{}).Where("id = ?", acc.ID).
						Update("last_email_received_at", maxRec).Error; err != nil {
						return err
					}
				}
			}
		}

		// 2. 分块删除邮件
		const chunkSize = 85
		for i := 0; i < len(ids); i += chunkSize {
			end := i + chunkSize
			if end > len(ids) {
				end = len(ids)
			}
			if err := tx.Where("user_id = ? AND id IN ?", userID, ids[i:end]).Delete(&Email{}).Error; err != nil {
				return err
			}
		}

		// 3. 重算未读数与最新验证码
		var err error
		updatedAccounts, err = refreshAffectedAccounts(tx, userID, affectedEmails, true)
		return err
	})
	return updatedAccounts, err
}

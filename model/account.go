package model

import (
	"encoding/json"
	"strings"

	"cf_outlook/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Account struct {
	ID                  string  `gorm:"type:varchar(191);primaryKey" json:"id"`
	UserID              string  `gorm:"type:varchar(64);not null;index:idx_acc_user_created,priority:1;index:idx_acc_user_email,priority:1" json:"user_id"`
	Email               string  `gorm:"type:varchar(191);not null;index;index:idx_acc_user_email,priority:2" json:"email"`
	Password            *string `gorm:"type:varchar(255)" json:"password,omitempty"`
	RefreshToken        string  `gorm:"type:text;not null" json:"refresh_token"`
	ClientID            *string `gorm:"type:varchar(128)" json:"client_id,omitempty"`
	Status              string  `gorm:"type:varchar(32);default:'idle';not null;index" json:"status"`
	DeadReason          *string `gorm:"type:text" json:"dead_reason,omitempty"`
	RateLimitUntil      *int64  `json:"rate_limit_until,omitempty"`
	LastCheckedAt       *int64  `json:"last_checked_at,omitempty"`
	LastEmailReceivedAt *string `gorm:"type:varchar(64)" json:"last_email_received_at,omitempty"`
	UnreadCount         int     `gorm:"default:0" json:"unread_count"`
	LatestCode          *string `gorm:"type:varchar(64)" json:"latest_code,omitempty"`
	LatestCodeTime      *string `gorm:"type:varchar(64)" json:"latest_code_time,omitempty"`
	Tags                string  `gorm:"type:text" json:"tags"` // JSON string
	CreatedAt           int64   `gorm:"not null;index:idx_acc_user_created,priority:2" json:"created_at"`
}

type AccountSummaryUpdate struct {
	ID                  string  `json:"id"`
	Email               string  `json:"email"`
	UnreadCount         int     `json:"unread_count"`
	LastEmailReceivedAt *string `json:"last_email_received_at,omitempty"`
	LatestCode          *string `json:"latest_code"`
	LatestCodeTime      *string `json:"latest_code_time"`
}

func (Account) TableName() string {
	return "accounts"
}

func ListAccountsByUser(userID string, limit, offset int) ([]Account, error) {
	var list []Account
	query := common.DB.Where("user_id = ?", userID).Order("created_at desc")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	err := query.Find(&list).Error
	return list, err
}

func GetAccountByID(userID, accountID string) (*Account, error) {
	var acc Account
	err := common.DB.Where("id = ? AND user_id = ?", accountID, userID).First(&acc).Error
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func GetAccountsByIDs(userID string, ids []string) ([]Account, error) {
	if len(ids) == 0 {
		return []Account{}, nil
	}
	var list []Account
	const chunkSize = 85
	for i := 0; i < len(ids); i += chunkSize {
		end := i + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		var chunk []Account
		if err := common.DB.Where("user_id = ? AND id IN ?", userID, ids[i:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		list = append(list, chunk...)
	}
	return list, nil
}

func GetAccountsByEmails(userID string, emails []string) ([]Account, error) {
	if len(emails) == 0 {
		return []Account{}, nil
	}
	clean := make([]string, 0, len(emails))
	seen := make(map[string]struct{})
	for _, e := range emails {
		low := strings.ToLower(strings.TrimSpace(e))
		if low != "" {
			if _, ok := seen[low]; !ok {
				seen[low] = struct{}{}
				clean = append(clean, low)
			}
		}
	}
	if len(clean) == 0 {
		return []Account{}, nil
	}
	var list []Account
	const chunkSize = 85
	for i := 0; i < len(clean); i += chunkSize {
		end := i + chunkSize
		if end > len(clean) {
			end = len(clean)
		}
		var chunk []Account
		if err := common.DB.Where("user_id = ? AND LOWER(email) IN ?", userID, clean[i:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		list = append(list, chunk...)
	}
	return list, nil
}

// SaveAccountsBatch 批量分批导入账号 (50条/批，原子 UPSERT 兼顾 MySQL 5.7/8, Postgres, SQLite)
func SaveAccountsBatch(accounts []Account) (int64, error) {
	if len(accounts) == 0 {
		return 0, nil
	}

	const chunkSize = 50
	var totalSaved int64

	err := common.DB.Transaction(func(tx *gorm.DB) error {
		for i := 0; i < len(accounts); i += chunkSize {
			end := i + chunkSize
			if end > len(accounts) {
				end = len(accounts)
			}
			chunk := accounts[i:end]

			err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"refresh_token",
					"password",
					"client_id",
					"status",
					"dead_reason",
					"rate_limit_until",
					"tags",
				}),
			}).Create(&chunk).Error

			if err != nil {
				return err
			}
			totalSaved += int64(len(chunk))
		}
		return nil
	})

	return totalSaved, err
}

func UpdateAccountTags(userID, accountID string, tags []string) error {
	cleanTags := make([]string, 0, len(tags))
	for _, t := range tags {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" {
			cleanTags = append(cleanTags, trimmed)
		}
	}
	bytes, _ := json.Marshal(cleanTags)
	return common.DB.Model(&Account{}).
		Where("id = ? AND user_id = ?", accountID, userID).
		Update("tags", string(bytes)).Error
}

func UpdateAccountSyncResult(accountID string, updates map[string]interface{}) error {
	return common.DB.Model(&Account{}).Where("id = ?", accountID).Updates(updates).Error
}

func DeleteAccount(userID, accountID string) error {
	return common.DB.Transaction(func(tx *gorm.DB) error {
		var acc Account
		if err := tx.Where("id = ? AND user_id = ?", accountID, userID).First(&acc).Error; err == nil {
			_ = tx.Where("user_id = ? AND LOWER(account_email) = ?", userID, strings.ToLower(acc.Email)).Delete(&Email{}).Error
		}
		return tx.Where("id = ? AND user_id = ?", accountID, userID).Delete(&Account{}).Error
	})
}

func PurgeDeadAccounts(userID string) (int64, error) {
	var deleted int64
	err := common.DB.Transaction(func(tx *gorm.DB) error {
		var deadAccounts []Account
		if err := tx.Select("email").Where("user_id = ? AND status = 'dead'", userID).Find(&deadAccounts).Error; err != nil {
			return err
		}
		if len(deadAccounts) > 0 {
			emails := make([]string, 0, len(deadAccounts))
			for _, a := range deadAccounts {
				emails = append(emails, strings.ToLower(a.Email))
			}
			if err := tx.Where("user_id = ? AND LOWER(account_email) IN ?", userID, emails).Delete(&Email{}).Error; err != nil {
				return err
			}
		}
		res := tx.Where("user_id = ? AND status = 'dead'", userID).Delete(&Account{})
		deleted = res.RowsAffected
		return res.Error
	})
	return deleted, err
}

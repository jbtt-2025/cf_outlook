package controller

import (
	"net/http"
	"strconv"
	"strings"

	"cf_outlook/model"
	"cf_outlook/service"
	"github.com/gin-gonic/gin"
)

func ListEmails(c *gin.Context) {
	userID := c.GetString("user_id")

	opts := model.EmailQueryOptions{}

	if accEmail := c.Query("account_email"); accEmail != "" {
		opts.AccountEmail = &accEmail
	}

	if junkStr := c.Query("is_junk"); junkStr != "" {
		val := junkStr == "true" || junkStr == "1"
		opts.IsJunk = &val
	}

	if codeStr := c.Query("has_code"); codeStr == "true" || codeStr == "1" {
		opts.HasCode = true
	}

	if unreadStr := c.Query("unread_only"); unreadStr == "true" || unreadStr == "1" {
		opts.UnreadOnly = true
	}

	if includeBodyStr := c.Query("include_body"); includeBodyStr == "true" || includeBodyStr == "1" {
		opts.IncludeBody = true
	}

	if search := c.Query("search"); strings.TrimSpace(search) != "" {
		trimmed := strings.TrimSpace(search)
		opts.Search = &trimmed
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			opts.Limit = limit
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil {
			opts.Offset = offset
		}
	}

	emails, err := model.ListEmails(userID, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询邮件失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "emails": emails})
}

func GetEmailDetail(c *gin.Context) {
	userID := c.GetString("user_id")
	emailID := c.Param("id")

	mail, err := model.GetEmailByID(userID, emailID)
	if err != nil || mail == nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "未找到该邮件"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "email": mail})
}

type UpdateReadRequest struct {
	IsRead       bool              `json:"is_read"`
	SyncRemote   *bool             `json:"sync_remote,omitempty"`
	AccessTokens map[string]string `json:"access_tokens,omitempty"`
}

func UpdateEmailRead(c *gin.Context) {
	userID := c.GetString("user_id")
	emailID := c.Param("id")

	var req UpdateReadRequest
	_ = c.ShouldBindJSON(&req)

	target, err := model.UpdateEmailReadStatus(userID, emailID, req.IsRead)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "更新已读状态失败: " + err.Error()})
		return
	}

	syncRemote := true
	if req.SyncRemote != nil {
		syncRemote = *req.SyncRemote
	}

	var remoteSync *service.RemoteSyncSummary
	if syncRemote && target != nil {
		rs := service.SyncRemoteEmailsAction(
			userID,
			[]service.PendingRemoteItem{{ID: target.ID, AccountEmail: target.AccountEmail}},
			"read",
			req.IsRead,
			req.AccessTokens,
		)
		remoteSync = &rs
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "remote_sync": remoteSync})
}

type DeleteSingleEmailRequest struct {
	SyncRemote   *bool             `json:"sync_remote,omitempty"`
	AccessTokens map[string]string `json:"access_tokens,omitempty"`
}

func DeleteEmail(c *gin.Context) {
	userID := c.GetString("user_id")
	emailID := c.Param("id")

	var req DeleteSingleEmailRequest
	_ = c.ShouldBindJSON(&req)

	target, err := model.DeleteEmail(userID, emailID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "删除邮件失败: " + err.Error()})
		return
	}

	syncRemote := true
	if req.SyncRemote != nil {
		syncRemote = *req.SyncRemote
	}

	var remoteSync *service.RemoteSyncSummary
	if syncRemote && target != nil {
		rs := service.SyncRemoteEmailsAction(
			userID,
			[]service.PendingRemoteItem{{ID: target.ID, AccountEmail: target.AccountEmail}},
			"delete",
			false,
			req.AccessTokens,
		)
		remoteSync = &rs
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "remote_sync": remoteSync})
}

type BatchEmailReadRequest struct {
	IDs          []string                    `json:"ids,omitempty"`
	Filter       *model.EmailFilterParams    `json:"filter,omitempty"`
	IsRead       bool                        `json:"is_read"`
	SyncRemote   *bool                       `json:"sync_remote,omitempty"`
	RemoteOnly   bool                        `json:"remote_only,omitempty"`
	PendingItems []service.PendingRemoteItem `json:"pending_items,omitempty"`
	AccessTokens map[string]string           `json:"access_tokens,omitempty"`
}

func BatchUpdateEmailRead(c *gin.Context) {
	userID := c.GetString("user_id")

	var req BatchEmailReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "请求参数格式无效"})
		return
	}

	syncRemote := true
	if req.SyncRemote != nil {
		syncRemote = *req.SyncRemote
	}

	if req.RemoteOnly && len(req.PendingItems) > 0 {
		rs := service.SyncRemoteEmailsAction(userID, req.PendingItems, "read", req.IsRead, req.AccessTokens)
		c.JSON(http.StatusOK, gin.H{
			"success":          true,
			"affected_count":   0,
			"affected_ids":     []string{},
			"updated_accounts": []model.AccountSummaryUpdate{},
			"remote_sync":      rs,
		})
		return
	}

	onlyUnread := len(req.IDs) == 0 && req.IsRead
	targets, err := model.QueryEmailsForBatchAction(userID, req.IDs, req.Filter, onlyUnread)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询目标邮件失败: " + err.Error()})
		return
	}

	if len(targets) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success":          true,
			"affected_count":   0,
			"affected_ids":     []string{},
			"updated_accounts": []model.AccountSummaryUpdate{},
			"remote_sync": service.RemoteSyncSummary{
				PermissionDeniedAccounts: []string{},
				RateLimitedAccounts:      []string{},
				PendingIDs:               []string{},
				PendingItems:             []service.PendingRemoteItem{},
			},
		})
		return
	}

	updatedAccounts, err := model.BatchUpdateEmailsRead(userID, targets, req.IsRead)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "批量更新已读状态失败: " + err.Error()})
		return
	}

	affectedIDs := make([]string, 0, len(targets))
	remoteTargets := make([]service.PendingRemoteItem, 0, len(targets))
	for _, t := range targets {
		affectedIDs = append(affectedIDs, t.ID)
		remoteTargets = append(remoteTargets, service.PendingRemoteItem{
			ID:           t.ID,
			AccountEmail: t.AccountEmail,
		})
	}

	var remoteSync *service.RemoteSyncSummary
	if syncRemote {
		rs := service.SyncRemoteEmailsAction(userID, remoteTargets, "read", req.IsRead, req.AccessTokens)
		remoteSync = &rs
	}

	c.JSON(http.StatusOK, gin.H{
		"success":          true,
		"affected_count":   len(affectedIDs),
		"affected_ids":     affectedIDs,
		"updated_accounts": updatedAccounts,
		"remote_sync":      remoteSync,
	})
}

type BatchEmailDeleteRequest struct {
	IDs          []string                    `json:"ids,omitempty"`
	Filter       *model.EmailFilterParams    `json:"filter,omitempty"`
	SyncRemote   *bool                       `json:"sync_remote,omitempty"`
	RemoteOnly   bool                        `json:"remote_only,omitempty"`
	PendingItems []service.PendingRemoteItem `json:"pending_items,omitempty"`
	AccessTokens map[string]string           `json:"access_tokens,omitempty"`
}

func BatchDeleteEmails(c *gin.Context) {
	userID := c.GetString("user_id")

	var req BatchEmailDeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "请求参数格式无效"})
		return
	}

	syncRemote := true
	if req.SyncRemote != nil {
		syncRemote = *req.SyncRemote
	}

	if req.RemoteOnly && len(req.PendingItems) > 0 {
		rs := service.SyncRemoteEmailsAction(userID, req.PendingItems, "delete", false, req.AccessTokens)
		c.JSON(http.StatusOK, gin.H{
			"success":          true,
			"affected_count":   0,
			"affected_ids":     []string{},
			"updated_accounts": []model.AccountSummaryUpdate{},
			"remote_sync":      rs,
		})
		return
	}

	targets, err := model.QueryEmailsForBatchAction(userID, req.IDs, req.Filter, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询待删除邮件失败: " + err.Error()})
		return
	}

	if len(targets) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success":          true,
			"affected_count":   0,
			"affected_ids":     []string{},
			"updated_accounts": []model.AccountSummaryUpdate{},
			"remote_sync": service.RemoteSyncSummary{
				PermissionDeniedAccounts: []string{},
				RateLimitedAccounts:      []string{},
				PendingIDs:               []string{},
				PendingItems:             []service.PendingRemoteItem{},
			},
		})
		return
	}

	updatedAccounts, err := model.BatchDeleteEmails(userID, targets)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "批量删除邮件失败: " + err.Error()})
		return
	}

	affectedIDs := make([]string, 0, len(targets))
	remoteTargets := make([]service.PendingRemoteItem, 0, len(targets))
	for _, t := range targets {
		affectedIDs = append(affectedIDs, t.ID)
		remoteTargets = append(remoteTargets, service.PendingRemoteItem{
			ID:           t.ID,
			AccountEmail: t.AccountEmail,
		})
	}

	var remoteSync *service.RemoteSyncSummary
	if syncRemote {
		rs := service.SyncRemoteEmailsAction(userID, remoteTargets, "delete", false, req.AccessTokens)
		remoteSync = &rs
	}

	c.JSON(http.StatusOK, gin.H{
		"success":          true,
		"affected_count":   len(affectedIDs),
		"affected_ids":     affectedIDs,
		"updated_accounts": updatedAccounts,
		"remote_sync":      remoteSync,
	})
}

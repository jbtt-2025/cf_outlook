package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"cf_outlook/common"
	"cf_outlook/model"
	"cf_outlook/service"
	"github.com/gin-gonic/gin"
)

// Bootstrap 启动聚合接口：1 次请求返回 user + accounts + 轻量 emails 元数据
func Bootstrap(c *gin.Context) {
	userID := c.GetString("user_id")
	user, err := model.GetUserByID(userID)
	if err != nil || user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "用户不存在"})
		return
	}
	if user.Status == "disabled" {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "账号已被停用"})
		return
	}

	emailLimit := 200
	if limitStr := c.Query("email_limit"); limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil && parsed > 0 {
			emailLimit = parsed
		}
	}

	accounts, err := model.ListAccountsByUser(userID, 0, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询账号失败: " + err.Error()})
		return
	}

	emails, err := model.ListEmails(userID, model.EmailQueryOptions{
		IncludeBody: false,
		Limit:       emailLimit,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询邮件失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"user":        user,
		"accounts":    accounts,
		"emails":      emails,
		"server_time": time.Now().UnixMilli(),
	})
}

func ListAccounts(c *gin.Context) {
	userID := c.GetString("user_id")

	limitStr := c.Query("limit")
	offsetStr := c.Query("offset")

	limit := 0
	offset := 0
	if limitStr != "" {
		limit, _ = strconv.Atoi(limitStr)
	}
	if offsetStr != "" {
		offset, _ = strconv.Atoi(offsetStr)
	}

	accounts, err := model.ListAccountsByUser(userID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询账号失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "accounts": accounts})
}

type AccountImportItem struct {
	Email        string   `json:"email"`
	Password     *string  `json:"password,omitempty"`
	RefreshToken string   `json:"refresh_token"`
	ClientID     *string  `json:"client_id,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

type ImportAccountsRequest struct {
	Accounts []AccountImportItem `json:"accounts"`
}

func ImportAccounts(c *gin.Context) {
	userID := c.GetString("user_id")

	var req ImportAccountsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "导入数据格式无效"})
		return
	}

	now := time.Now().UnixMilli()
	records := make([]model.Account, 0, len(req.Accounts))

	for _, item := range req.Accounts {
		cleanEmail := strings.ToLower(strings.TrimSpace(item.Email))
		cleanRT := strings.TrimSpace(item.RefreshToken)
		if cleanEmail == "" || cleanRT == "" {
			continue
		}

		accountID := userID + "_" + cleanEmail
		cid := common.DefaultClientID
		if item.ClientID != nil && strings.TrimSpace(*item.ClientID) != "" {
			cid = strings.TrimSpace(*item.ClientID)
		}

		tagBytes, _ := json.Marshal(item.Tags)
		if len(item.Tags) == 0 {
			tagBytes = []byte("[]")
		}

		records = append(records, model.Account{
			ID:           accountID,
			UserID:       userID,
			Email:        cleanEmail,
			Password:     item.Password,
			RefreshToken: cleanRT,
			ClientID:     &cid,
			Status:       "idle",
			Tags:         string(tagBytes),
			CreatedAt:    now,
		})
	}

	savedCount, err := model.SaveAccountsBatch(records)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "批量保存账号失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "count": savedCount, "accounts": records})
}

type UpdateTagsRequest struct {
	Tags []string `json:"tags"`
}

func UpdateAccountTags(c *gin.Context) {
	userID := c.GetString("user_id")
	accountID := c.Param("id")

	var req UpdateTagsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "标签数据格式无效"})
		return
	}

	cleanTags := make([]string, 0, len(req.Tags))
	seen := make(map[string]struct{})
	for _, t := range req.Tags {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" {
			if _, ok := seen[trimmed]; !ok {
				seen[trimmed] = struct{}{}
				cleanTags = append(cleanTags, trimmed)
			}
		}
	}

	if err := model.UpdateAccountTags(userID, accountID, cleanTags); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "更新标签失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "tags": cleanTags})
}

type SyncAccountRequest struct {
	AccessToken string `json:"access_token,omitempty"`
	ForceFull   bool   `json:"force_full,omitempty"`
}

func SyncAccount(c *gin.Context) {
	userID := c.GetString("user_id")
	accountID := c.Param("id")

	acc, err := model.GetAccountByID(userID, accountID)
	if err != nil || acc == nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "未找到该邮箱账号"})
		return
	}

	var req SyncAccountRequest
	_ = c.ShouldBindJSON(&req)

	res, err := service.DoSyncAccountMailWithOptions(acc, service.SyncOptions{
		CachedAccessToken: req.AccessToken,
		ForceFull:         req.ForceFull,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":           true,
		"account":           res.Account,
		"emails":            res.Emails,
		"messages_count":    res.MessagesCount,
		"new_refresh_token": res.NewRefreshToken,
		"access_token":      res.AccessToken,
		"expires_in":        res.ExpiresIn,
	})
}

type SyncStreamRequest struct {
	AccountIDs   []string          `json:"account_ids"`
	AccessTokens map[string]string `json:"access_tokens,omitempty"`
	ForceFull    bool              `json:"force_full,omitempty"`
}

// SyncAccountsStream SSE 流式批量同步（与 Cloudflare Pages /api/accounts/sync-stream 契约一致）
func SyncAccountsStream(c *gin.Context) {
	userID := c.GetString("user_id")

	var req SyncStreamRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.AccountIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "缺少 account_ids 参数"})
		return
	}

	fetched, err := model.GetAccountsByIDs(userID, req.AccountIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "查询账号失败: " + err.Error()})
		return
	}

	byID := make(map[string]model.Account, len(fetched))
	for _, a := range fetched {
		byID[a.ID] = a
	}

	ordered := make([]model.Account, 0, len(req.AccountIDs))
	for _, id := range req.AccountIDs {
		if a, ok := byID[id]; ok && a.Status != "dead" {
			ordered = append(ordered, a)
		}
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	var writeMu sync.Mutex
	sendEvent := func(event string, payload interface{}) {
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, string(data))
		if flusher != nil {
			flusher.Flush()
		}
	}

	const concurrency = 5
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var statsMu sync.Mutex
	syncedCount := 0
	skippedWrites := 0

	for i := range ordered {
		acc := ordered[i]
		wg.Add(1)
		sem <- struct{}{}
		go func(account model.Account) {
			defer wg.Done()
			defer func() { <-sem }()

			cachedAT := ""
			if req.AccessTokens != nil {
				if t := req.AccessTokens[account.ID]; t != "" {
					cachedAT = t
				} else if t := req.AccessTokens[account.Email]; t != "" {
					cachedAT = t
				}
			}

			res, err := service.DoSyncAccountMailWithOptions(&account, service.SyncOptions{
				CachedAccessToken: cachedAT,
				ForceFull:         req.ForceFull,
			})

			if err != nil {
				sendEvent("account", gin.H{
					"account":   account,
					"emails":    []interface{}{},
					"new_count": 0,
					"error":     err.Error(),
				})
				return
			}

			statsMu.Lock()
			syncedCount++
			if res.DBSkipped {
				skippedWrites++
			}
			statsMu.Unlock()

			sendEvent("account", gin.H{
				"account":      res.Account,
				"emails":       res.Emails,
				"new_count":    len(res.Emails),
				"access_token": res.AccessToken,
				"expires_in":   res.ExpiresIn,
				"db_skipped":   res.DBSkipped,
				"error":        res.Error,
			})
		}(acc)
	}

	wg.Wait()

	sendEvent("done", gin.H{
		"synced_count":   syncedCount,
		"remaining_ids":  []string{},
		"skipped_writes": skippedWrites,
		"db_flushed":     true,
	})
}

func DeleteAccount(c *gin.Context) {
	userID := c.GetString("user_id")
	accountID := c.Param("id")

	if err := model.DeleteAccount(userID, accountID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "删除账号失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func PurgeDeadAccounts(c *gin.Context) {
	userID := c.GetString("user_id")

	count, err := model.PurgeDeadAccounts(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "清理失效账号失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "count": count})
}

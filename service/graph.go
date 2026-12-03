package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cf_outlook/common"
	"cf_outlook/model"
)

var deadPattern = regexp.MustCompile(`(?i)AADSTS50173|AADSTS700082|AADSTS700084|AADSTS700016|invalid_grant|interaction_required`)

type GraphRecipient struct {
	EmailAddress GraphEmailAddress `json:"emailAddress"`
}

type GraphEmailAddress struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type GraphItemBody struct {
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

type GraphHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type GraphMessageItem struct {
	ID                     string          `json:"id"`
	Subject                string          `json:"subject"`
	ReceivedDateTime       string          `json:"receivedDateTime"`
	From                   *GraphRecipient `json:"from"`
	BodyPreview            string          `json:"bodyPreview"`
	Body                   *GraphItemBody  `json:"body"`
	IsRead                 bool            `json:"isRead"`
	InternetMessageHeaders []GraphHeader   `json:"internetMessageHeaders"`
	IsJunk                 bool            `json:"__is_junk"`
}

type RefreshTokenResponse struct {
	Success          bool   `json:"success"`
	AccessToken      string `json:"access_token,omitempty"`
	ExpiresIn        int    `json:"expires_in,omitempty"`
	NewRefreshToken  string `json:"new_refresh_token,omitempty"`
	ClientID         string `json:"client_id,omitempty"`
	Error            string `json:"error,omitempty"`
	IsDead           bool   `json:"is_dead,omitempty"`
	RateLimitSeconds int    `json:"retry_after,omitempty"`
}

type cachedAccessToken struct {
	accessToken string
	expiresAt   time.Time
	clientID    string
}

var (
	httpClient = &http.Client{
		Timeout: 30 * time.Second,
	}
	tokenCacheMu sync.RWMutex
	tokenCache   = make(map[string]cachedAccessToken)
)

func getCachedToken(accountID string) (cachedAccessToken, bool) {
	tokenCacheMu.RLock()
	entry, ok := tokenCache[accountID]
	tokenCacheMu.RUnlock()
	if !ok {
		return cachedAccessToken{}, false
	}
	if time.Now().Add(5 * time.Minute).After(entry.expiresAt) {
		tokenCacheMu.Lock()
		delete(tokenCache, accountID)
		tokenCacheMu.Unlock()
		return cachedAccessToken{}, false
	}
	return entry, true
}

func setCachedToken(accountID, accessToken string, expiresIn int, clientID string) {
	if expiresIn < 300 {
		expiresIn = 300
	}
	tokenCacheMu.Lock()
	if len(tokenCache) > 2000 {
		tokenCache = make(map[string]cachedAccessToken)
	}
	tokenCache[accountID] = cachedAccessToken{
		accessToken: accessToken,
		expiresAt:   time.Now().Add(time.Duration(expiresIn) * time.Second),
		clientID:    clientID,
	}
	tokenCacheMu.Unlock()
}

func clearCachedToken(accountID string) {
	tokenCacheMu.Lock()
	delete(tokenCache, accountID)
	tokenCacheMu.Unlock()
}

// DoRefreshToken 使用微软 OAuth2 刷新 Access Token (两阶段 Client ID 优先轮换与死号快速识别)
func DoRefreshToken(refreshToken, preferredClientID string) (*RefreshTokenResponse, error) {
	clientIDs := make([]string, 0, len(common.FallbackClientIDs)+1)
	if preferredClientID != "" {
		clientIDs = append(clientIDs, preferredClientID)
	}
	for _, cid := range common.FallbackClientIDs {
		if cid != preferredClientID {
			clientIDs = append(clientIDs, cid)
		}
	}

	type attemptPair struct {
		clientID string
		ep       common.TokenEndpoint
	}
	var plan []attemptPair
	if len(common.TokenEndpoints) > 0 {
		primaryEp := common.TokenEndpoints[0]
		fallbackEps := common.TokenEndpoints[1:]
		for _, cid := range clientIDs {
			plan = append(plan, attemptPair{clientID: cid, ep: primaryEp})
		}
		if len(clientIDs) > 0 {
			for _, ep := range fallbackEps {
				plan = append(plan, attemptPair{clientID: clientIDs[0], ep: ep})
			}
		}
		for _, cid := range clientIDs[1:] {
			for _, ep := range fallbackEps {
				plan = append(plan, attemptPair{clientID: cid, ep: ep})
			}
		}
	}

	var lastError string

	for _, item := range plan {
		clientID := item.clientID
		ep := item.ep
		form := url.Values{}
		form.Set("client_id", clientID)
		form.Set("refresh_token", refreshToken)
		form.Set("grant_type", "refresh_token")
		if ep.Scope != "" {
			form.Set("scope", ep.Scope)
		}

		req, err := http.NewRequest("POST", ep.URL, strings.NewReader(form.Encode()))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			lastError = err.Error()
			continue
		}

		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		var data map[string]interface{}
		_ = json.Unmarshal(bodyBytes, &data)

		if resp.StatusCode == http.StatusOK {
			tokenStr, _ := data["access_token"].(string)
			newRT, _ := data["refresh_token"].(string)
			if newRT == "" {
				newRT = refreshToken
			}
			expiresIn := 3600
			if exp, ok := data["expires_in"].(float64); ok && exp > 0 {
				expiresIn = int(exp)
			}

			return &RefreshTokenResponse{
				Success:         true,
				AccessToken:     tokenStr,
				ExpiresIn:       expiresIn,
				NewRefreshToken: newRT,
				ClientID:        clientID,
			}, nil
		}

		errDesc := ""
		if ed, ok := data["error_description"].(string); ok && ed != "" {
			errDesc = ed
		} else if e, ok := data["error"].(string); ok && e != "" {
			errDesc = e
		} else {
			errDesc = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		lastError = errDesc

		if deadPattern.MatchString(errDesc) {
			return &RefreshTokenResponse{
				Success: false,
				Error:   errDesc,
				IsDead:  true,
			}, nil
		}
	}

	return &RefreshTokenResponse{
		Success: false,
		Error:   lastError,
		IsDead:  false,
	}, nil
}

func formatGraphSinceUTC(sinceISO string) string {
	if sinceISO == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, sinceISO)
	if err != nil {
		t, err = time.Parse(time.RFC3339, sinceISO)
		if err != nil {
			return ""
		}
	}
	return t.Add(-2 * time.Second).UTC().Format("2006-01-02T15:04:05Z")
}

// FetchMailMessages 兼容旧签名（全量拉取）
func FetchMailMessages(accessToken string, top int, includeJunk bool) ([]GraphMessageItem, int, error) {
	items, retryAfter, _, err := FetchMailMessagesIncremental(accessToken, top, includeJunk, "")
	return items, retryAfter, err
}

// FetchMailMessagesIncremental 使用 Graph POST /$batch 在单次请求内增量拉取收件箱与垃圾箱
func FetchMailMessagesIncremental(accessToken string, top int, includeJunk bool, sinceISO string) ([]GraphMessageItem, int, int, error) {
	if top < 5 {
		top = 5
	}
	if top > 50 {
		top = 50
	}

	selectFields := "id,subject,receivedDateTime,from,bodyPreview,body,isRead,internetMessageHeaders"
	query := fmt.Sprintf("$top=%d&$orderby=receivedDateTime desc&$select=%s", top, selectFields)
	if filterUTC := formatGraphSinceUTC(sinceISO); filterUTC != "" {
		query = fmt.Sprintf("$filter=%s&%s", url.QueryEscape("receivedDateTime gt "+filterUTC), query)
	}

	if !includeJunk {
		req, err := http.NewRequest("GET", "https://graph.microsoft.com/v1.0/me/mailFolders/inbox/messages?"+query, nil)
		if err != nil {
			return nil, 0, 0, err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Accept", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, 0, 0, err
		}
		defer resp.Body.Close()

		retrySec := parseRetryAfter(resp.Header.Get("Retry-After"))
		bodyBytes, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, retrySec, 429, fmt.Errorf("rate limited (429)")
		}
		if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
			return nil, 0, resp.StatusCode, fmt.Errorf("graph API status %d", resp.StatusCode)
		}

		var payload struct {
			Value []GraphMessageItem `json:"value"`
		}
		_ = json.Unmarshal(bodyBytes, &payload)
		return dedupeAndSort(payload.Value), 0, resp.StatusCode, nil
	}

	batchPayload := map[string]interface{}{
		"requests": []map[string]interface{}{
			{
				"id":     "inbox",
				"method": "GET",
				"url":    "/me/mailFolders/inbox/messages?" + query,
			},
			{
				"id":     "junk",
				"method": "GET",
				"url":    "/me/mailFolders/junkemail/messages?" + query,
			},
		},
	}
	reqBytes, _ := json.Marshal(batchPayload)

	req, err := http.NewRequest("POST", "https://graph.microsoft.com/v1.0/$batch", bytes.NewReader(reqBytes))
	if err != nil {
		return nil, 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer resp.Body.Close()

	outerRetry := parseRetryAfter(resp.Header.Get("Retry-After"))
	bodyBytes, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, outerRetry, 429, fmt.Errorf("rate limited (429)")
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, 0, 401, fmt.Errorf("graph API status 401")
	}
	if resp.StatusCode >= 400 {
		return nil, 0, resp.StatusCode, fmt.Errorf("graph $batch status %d", resp.StatusCode)
	}

	var batchResp struct {
		Responses []struct {
			ID      string            `json:"id"`
			Status  int               `json:"status"`
			Headers map[string]string `json:"headers"`
			Body    struct {
				Value []GraphMessageItem `json:"value"`
			} `json:"body"`
		} `json:"responses"`
	}
	_ = json.Unmarshal(bodyBytes, &batchResp)

	var rawList []GraphMessageItem
	for _, r := range batchResp.Responses {
		if r.Status == http.StatusTooManyRequests {
			retrySec := parseRetryAfter(r.Headers["Retry-After"])
			if retrySec == 0 {
				retrySec = parseRetryAfter(r.Headers["retry-after"])
			}
			if retrySec == 0 {
				retrySec = outerRetry
			}
			if retrySec == 0 {
				retrySec = 30
			}
			return nil, retrySec, 429, fmt.Errorf("rate limited (429)")
		}
		if r.Status == http.StatusUnauthorized {
			return nil, 0, 401, fmt.Errorf("graph API status 401")
		}
		if r.Status >= 400 && r.Status != http.StatusNotFound && r.ID == "inbox" {
			return nil, 0, r.Status, fmt.Errorf("graph inbox status %d", r.Status)
		}
		for i := range r.Body.Value {
			if r.ID == "junk" {
				r.Body.Value[i].IsJunk = true
			}
			rawList = append(rawList, r.Body.Value[i])
		}
	}

	return dedupeAndSort(rawList), 0, resp.StatusCode, nil
}

func parseRetryAfter(val string) int {
	if val == "" {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(val))
	if n <= 0 {
		return 30
	}
	return n
}

func dedupeAndSort(rawList []GraphMessageItem) []GraphMessageItem {
	seen := make(map[string]struct{}, len(rawList))
	deduped := make([]GraphMessageItem, 0, len(rawList))
	for _, m := range rawList {
		if m.ID == "" {
			continue
		}
		if _, ok := seen[m.ID]; !ok {
			seen[m.ID] = struct{}{}
			deduped = append(deduped, m)
		}
	}
	sort.Slice(deduped, func(i, j int) bool {
		return deduped[i].ReceivedDateTime > deduped[j].ReceivedDateTime
	})
	return deduped
}

type EmailSummaryDTO struct {
	ID            string  `json:"id"`
	UserID        string  `json:"user_id"`
	AccountEmail  string  `json:"account_email"`
	Subject       string  `json:"subject"`
	SenderName    string  `json:"sender_name"`
	SenderAddress string  `json:"sender_address"`
	ReceivedAt    string  `json:"received_at"`
	BodyPreview   string  `json:"body_preview"`
	HasBody       int     `json:"has_body"`
	ExtractedCode *string `json:"extracted_code,omitempty"`
	IsJunk        int     `json:"is_junk"`
	IsRead        int     `json:"is_read"`
}

type SyncOptions struct {
	CachedAccessToken string
	ForceFull         bool
}

type SyncResult struct {
	Account         *model.Account
	Emails          []EmailSummaryDTO
	NewRefreshToken string
	AccessToken     string
	ExpiresIn       int
	ClientID        string
	MessagesCount   int
	DBSkipped       bool
	Error           string
}

const accountNoopWriteThrottleMs = int64(15 * 60 * 1000)

func DoSyncAccountMail(account *model.Account) (*SyncResult, error) {
	return DoSyncAccountMailWithOptions(account, SyncOptions{})
}

func DoSyncAccountMailWithOptions(account *model.Account, opts SyncOptions) (*SyncResult, error) {
	now := time.Now().UnixMilli()

	prefCID := ""
	if account.ClientID != nil {
		prefCID = *account.ClientID
	}

	accessToken := ""
	expiresIn := 3600
	newRT := account.RefreshToken
	usedCID := prefCID
	fromCache := false
	rtChanged := false

	if opts.CachedAccessToken != "" {
		accessToken = opts.CachedAccessToken
		fromCache = true
	} else if cached, ok := getCachedToken(account.ID); ok {
		accessToken = cached.accessToken
		expiresIn = int(time.Until(cached.expiresAt).Seconds())
		if cached.clientID != "" {
			usedCID = cached.clientID
		}
		fromCache = true
	}

	refreshNow := func() (*RefreshTokenResponse, error) {
		res, err := DoRefreshToken(account.RefreshToken, prefCID)
		if res != nil && res.Success {
			setCachedToken(account.ID, res.AccessToken, res.ExpiresIn, res.ClientID)
		}
		return res, err
	}

	if accessToken == "" {
		tokenRes, _ := refreshNow()
		if !tokenRes.Success {
			deadReason := tokenRes.Error
			status := "idle"
			if tokenRes.IsDead {
				status = "dead"
			}
			_ = model.UpdateAccountSyncResult(account.ID, map[string]interface{}{
				"status":          status,
				"dead_reason":     deadReason,
				"last_checked_at": now,
			})
			account.Status = status
			account.DeadReason = &deadReason
			account.LastCheckedAt = &now
			return &SyncResult{Account: account, Emails: []EmailSummaryDTO{}, Error: deadReason}, nil
		}
		accessToken = tokenRes.AccessToken
		expiresIn = tokenRes.ExpiresIn
		if tokenRes.NewRefreshToken != "" && tokenRes.NewRefreshToken != account.RefreshToken {
			newRT = tokenRes.NewRefreshToken
			rtChanged = true
		}
		if tokenRes.ClientID != "" {
			usedCID = tokenRes.ClientID
		}
	}

	sinceISO := ""
	if !opts.ForceFull && account.LastEmailReceivedAt != nil {
		sinceISO = *account.LastEmailReceivedAt
	}
	topLimit := 20
	if sinceISO != "" {
		topLimit = 25
	}

	messages, retryAfter, statusCode, err := FetchMailMessagesIncremental(accessToken, topLimit, true, sinceISO)
	if err != nil && statusCode == 401 && fromCache {
		clearCachedToken(account.ID)
		tokenRes, _ := refreshNow()
		if !tokenRes.Success {
			deadReason := tokenRes.Error
			status := "idle"
			if tokenRes.IsDead {
				status = "dead"
			}
			_ = model.UpdateAccountSyncResult(account.ID, map[string]interface{}{
				"status":          status,
				"dead_reason":     deadReason,
				"last_checked_at": now,
			})
			account.Status = status
			account.DeadReason = &deadReason
			account.LastCheckedAt = &now
			return &SyncResult{Account: account, Emails: []EmailSummaryDTO{}, Error: deadReason}, nil
		}
		accessToken = tokenRes.AccessToken
		expiresIn = tokenRes.ExpiresIn
		if tokenRes.NewRefreshToken != "" && tokenRes.NewRefreshToken != account.RefreshToken {
			newRT = tokenRes.NewRefreshToken
			rtChanged = true
		}
		if tokenRes.ClientID != "" {
			usedCID = tokenRes.ClientID
		}
		messages, retryAfter, _, err = FetchMailMessagesIncremental(accessToken, topLimit, true, sinceISO)
	}

	if err != nil {
		if retryAfter > 0 {
			rateLimitUntil := now + int64(retryAfter)*1000
			_ = model.UpdateAccountSyncResult(account.ID, map[string]interface{}{
				"status":           "rate_limited",
				"rate_limit_until": rateLimitUntil,
				"refresh_token":    newRT,
				"client_id":        usedCID,
				"last_checked_at":  now,
			})
			account.Status = "rate_limited"
			account.RateLimitUntil = &rateLimitUntil
			account.RefreshToken = newRT
			account.ClientID = &usedCID
			account.LastCheckedAt = &now
			return &SyncResult{Account: account, Emails: []EmailSummaryDTO{}, AccessToken: accessToken, ExpiresIn: expiresIn, Error: err.Error()}, nil
		}

		_ = model.UpdateAccountSyncResult(account.ID, map[string]interface{}{
			"status":          "idle",
			"refresh_token":   newRT,
			"client_id":       usedCID,
			"last_checked_at": now,
		})
		account.RefreshToken = newRT
		account.ClientID = &usedCID
		account.LastCheckedAt = &now
		return &SyncResult{Account: account, Emails: []EmailSummaryDTO{}, AccessToken: accessToken, ExpiresIn: expiresIn, Error: err.Error()}, nil
	}

	latestCode := ""
	latestCodeTime := ""
	if account.LatestCode != nil {
		latestCode = *account.LatestCode
	}
	if account.LatestCodeTime != nil {
		latestCodeTime = *account.LatestCodeTime
	}
	maxReceivedAt := sinceISO
	if account.LastEmailReceivedAt != nil && *account.LastEmailReceivedAt > maxReceivedAt {
		maxReceivedAt = *account.LastEmailReceivedAt
	}

	emailsToSave := make([]model.Email, 0, len(messages))
	summaries := make([]EmailSummaryDTO, 0, len(messages))
	lowerEmail := strings.ToLower(account.Email)

	for _, m := range messages {
		htmlContent := ""
		if m.Body != nil {
			htmlContent = m.Body.Content
		}

		code := ExtractVerificationCode(m.Subject, m.BodyPreview, htmlContent)
		dateStr := m.ReceivedDateTime
		if dateStr == "" {
			dateStr = time.Now().UTC().Format(time.RFC3339)
		}

		if code != "" && (latestCodeTime == "" || dateStr >= latestCodeTime) {
			latestCode = code
			latestCodeTime = dateStr
		}
		if dateStr > maxReceivedAt {
			maxReceivedAt = dateStr
		}

		senderName := ""
		senderAddress := ""
		if m.From != nil {
			senderName = m.From.EmailAddress.Name
			senderAddress = m.From.EmailAddress.Address
		}

		junkVal := 0
		if m.IsJunk {
			junkVal = 1
		}
		readVal := 0
		if m.IsRead {
			readVal = 1
		}
		hasBodyVal := 0
		if htmlContent != "" {
			hasBodyVal = 1
		}

		var rawHeadersStr *string
		if len(m.InternetMessageHeaders) > 0 {
			hBytes, _ := json.Marshal(m.InternetMessageHeaders)
			s := string(hBytes)
			rawHeadersStr = &s
		}

		var codePtr *string
		if code != "" {
			c := code
			codePtr = &c
		}

		subject := m.Subject
		if subject == "" {
			subject = "(无主题)"
		}

		emailsToSave = append(emailsToSave, model.Email{
			ID:            m.ID,
			UserID:        account.UserID,
			AccountEmail:  lowerEmail,
			Subject:       subject,
			SenderName:    senderName,
			SenderAddress: senderAddress,
			ReceivedAt:    dateStr,
			BodyPreview:   m.BodyPreview,
			BodyHTML:      htmlContent,
			ExtractedCode: codePtr,
			IsJunk:        junkVal,
			IsRead:        readVal,
			RawHeaders:    rawHeadersStr,
		})

		summaries = append(summaries, EmailSummaryDTO{
			ID:            m.ID,
			UserID:        account.UserID,
			AccountEmail:  lowerEmail,
			Subject:       subject,
			SenderName:    senderName,
			SenderAddress: senderAddress,
			ReceivedAt:    dateStr,
			BodyPreview:   m.BodyPreview,
			HasBody:       hasBodyVal,
			ExtractedCode: codePtr,
			IsJunk:        junkVal,
			IsRead:        readVal,
		})
	}

	if len(emailsToSave) > 0 {
		_ = model.SaveEmailsBatch(emailsToSave)
	}

	// 只要同步无报错（包含空箱 0 封邮件）统一视为正常 active
	status := "active"

	unreadCount := account.UnreadCount
	if len(emailsToSave) > 0 {
		if cnt, cntErr := model.CountUnreadForAccount(account.UserID, lowerEmail); cntErr == nil {
			unreadCount = cnt
		}
	}

	prevWatermark := ""
	if account.LastEmailReceivedAt != nil {
		prevWatermark = *account.LastEmailReceivedAt
	}
	prevCode := ""
	if account.LatestCode != nil {
		prevCode = *account.LatestCode
	}
	statusChanged := status != account.Status || account.DeadReason != nil || account.RateLimitUntil != nil
	watermarkChanged := maxReceivedAt != "" && maxReceivedAt != prevWatermark
	codeChanged := latestCode != prevCode
	throttleExpired := account.LastCheckedAt == nil || (now-*account.LastCheckedAt >= accountNoopWriteThrottleMs)
	shouldWrite := rtChanged || (usedCID != prefCID) || statusChanged || watermarkChanged || codeChanged || len(emailsToSave) > 0 || throttleExpired

	if shouldWrite {
		updates := map[string]interface{}{
			"refresh_token":    newRT,
			"client_id":        usedCID,
			"status":           status,
			"last_checked_at":  now,
			"unread_count":     unreadCount,
			"dead_reason":      nil,
			"rate_limit_until": nil,
		}
		if maxReceivedAt != "" {
			updates["last_email_received_at"] = maxReceivedAt
		}
		if latestCode != "" {
			updates["latest_code"] = latestCode
			updates["latest_code_time"] = latestCodeTime
		}
		_ = model.UpdateAccountSyncResult(account.ID, updates)
	}

	account.RefreshToken = newRT
	account.ClientID = &usedCID
	account.Status = status
	account.LastCheckedAt = &now
	account.DeadReason = nil
	account.RateLimitUntil = nil
	account.UnreadCount = unreadCount
	if maxReceivedAt != "" {
		wm := maxReceivedAt
		account.LastEmailReceivedAt = &wm
	}
	if latestCode != "" {
		lc := latestCode
		lct := latestCodeTime
		account.LatestCode = &lc
		account.LatestCodeTime = &lct
	}

	return &SyncResult{
		Account:         account,
		Emails:          summaries,
		NewRefreshToken: newRT,
		AccessToken:     accessToken,
		ExpiresIn:       expiresIn,
		ClientID:        usedCID,
		MessagesCount:   len(summaries),
		DBSkipped:       !shouldWrite && len(emailsToSave) == 0,
	}, nil
}

type RemoteTokenUpdate struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

type PendingRemoteItem struct {
	ID           string `json:"id"`
	AccountEmail string `json:"account_email"`
}

type RemoteSyncSummary struct {
	Attempted                int                          `json:"attempted"`
	Succeeded                int                          `json:"succeeded"`
	Failed                   int                          `json:"failed"`
	Skipped                  int                          `json:"skipped,omitempty"`
	PermissionDeniedAccounts []string                     `json:"permission_denied_accounts"`
	RateLimitedAccounts      []string                     `json:"rate_limited_accounts"`
	PendingIDs               []string                     `json:"pending_ids"`
	PendingItems             []PendingRemoteItem          `json:"pending_items"`
	NewAccessTokens          map[string]RemoteTokenUpdate `json:"new_access_tokens,omitempty"`
}

// SyncRemoteEmailsAction 使用 Graph POST /$batch (20封/批) 同步远端已读或删除
func SyncRemoteEmailsAction(
	userID string,
	targets []PendingRemoteItem,
	actionType string, // "read" | "delete"
	isRead bool,
	accessTokens map[string]string,
) RemoteSyncSummary {
	summary := RemoteSyncSummary{
		Attempted:                len(targets),
		PermissionDeniedAccounts: []string{},
		RateLimitedAccounts:      []string{},
		PendingIDs:               []string{},
		PendingItems:             []PendingRemoteItem{},
		NewAccessTokens:          map[string]RemoteTokenUpdate{},
	}
	if len(targets) == 0 {
		return summary
	}

	grouped := make(map[string][]string)
	emails := make([]string, 0)
	for _, t := range targets {
		low := strings.ToLower(strings.TrimSpace(t.AccountEmail))
		if _, ok := grouped[low]; !ok {
			emails = append(emails, low)
		}
		grouped[low] = append(grouped[low], t.ID)
	}

	accounts, _ := model.GetAccountsByEmails(userID, emails)
	accountByEmail := make(map[string]*model.Account, len(accounts))
	for i := range accounts {
		accountByEmail[strings.ToLower(accounts[i].Email)] = &accounts[i]
	}

	permDenied := make(map[string]struct{})
	rateLimited := make(map[string]struct{})

	for accEmail, msgIDs := range grouped {
		acc, ok := accountByEmail[accEmail]
		if !ok || acc.Status == "dead" {
			summary.Skipped += len(msgIDs)
			continue
		}

		token := ""
		fromCache := false
		if accessTokens != nil {
			if t := accessTokens[acc.ID]; t != "" {
				token = t
				fromCache = true
			} else if t := accessTokens[accEmail]; t != "" {
				token = t
				fromCache = true
			}
		}
		if token == "" {
			if cached, ok := getCachedToken(acc.ID); ok {
				token = cached.accessToken
				fromCache = true
			}
		}

		refreshAccountToken := func() bool {
			prefCID := ""
			if acc.ClientID != nil {
				prefCID = *acc.ClientID
			}
			res, _ := DoRefreshToken(acc.RefreshToken, prefCID)
			if res == nil || !res.Success {
				return false
			}
			token = res.AccessToken
			fromCache = false
			setCachedToken(acc.ID, res.AccessToken, res.ExpiresIn, res.ClientID)
			summary.NewAccessTokens[acc.ID] = RemoteTokenUpdate{
				AccessToken: res.AccessToken,
				ExpiresIn:   res.ExpiresIn,
			}
			if res.NewRefreshToken != "" && res.NewRefreshToken != acc.RefreshToken {
				_ = model.UpdateAccountSyncResult(acc.ID, map[string]interface{}{
					"refresh_token": res.NewRefreshToken,
					"client_id":     res.ClientID,
				})
			}
			return true
		}

		if token == "" && !refreshAccountToken() {
			summary.Failed += len(msgIDs)
			continue
		}

		stopAccount := false
		const batchLimit = 20
		for i := 0; i < len(msgIDs); i += batchLimit {
			end := i + batchLimit
			if end > len(msgIDs) {
				end = len(msgIDs)
			}
			chunk := msgIDs[i:end]
			if stopAccount {
				summary.Failed += len(chunk)
				continue
			}

			doBatch := func(tok string) (int, []struct {
				ID     string `json:"id"`
				Status int    `json:"status"`
			}) {
				reqs := make([]map[string]interface{}, 0, len(chunk))
				for idx, mid := range chunk {
					encID := url.PathEscape(mid)
					if actionType == "read" {
						reqs = append(reqs, map[string]interface{}{
							"id":      strconv.Itoa(idx),
							"method":  "PATCH",
							"url":     "/me/messages/" + encID + "?$select=id,isRead",
							"headers": map[string]string{"Content-Type": "application/json"},
							"body":    map[string]bool{"isRead": isRead},
						})
					} else {
						reqs = append(reqs, map[string]interface{}{
							"id":     strconv.Itoa(idx),
							"method": "DELETE",
							"url":    "/me/messages/" + encID,
						})
					}
				}
				payloadBytes, _ := json.Marshal(map[string]interface{}{"requests": reqs})
				req, err := http.NewRequest("POST", "https://graph.microsoft.com/v1.0/$batch", bytes.NewReader(payloadBytes))
				if err != nil {
					return 500, nil
				}
				req.Header.Set("Authorization", "Bearer "+tok)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept", "application/json")

				resp, err := httpClient.Do(req)
				if err != nil {
					return 500, nil
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(resp.Body)
				var parsed struct {
					Responses []struct {
						ID     string `json:"id"`
						Status int    `json:"status"`
					} `json:"responses"`
				}
				_ = json.Unmarshal(raw, &parsed)
				return resp.StatusCode, parsed.Responses
			}

			statusCode, responses := doBatch(token)
			if statusCode == http.StatusUnauthorized && fromCache {
				clearCachedToken(acc.ID)
				if refreshAccountToken() {
					statusCode, responses = doBatch(token)
				}
			}

			if statusCode == http.StatusTooManyRequests {
				rateLimited[accEmail] = struct{}{}
				summary.Failed += len(chunk)
				stopAccount = true
				continue
			}
			if statusCode == http.StatusForbidden {
				permDenied[accEmail] = struct{}{}
				summary.Failed += len(chunk)
				stopAccount = true
				continue
			}
			if statusCode < 200 || statusCode >= 300 || len(responses) == 0 {
				summary.Failed += len(chunk)
				continue
			}

			statusByIdx := make(map[string]int, len(responses))
			for _, r := range responses {
				statusByIdx[r.ID] = r.Status
			}
			for idx := range chunk {
				st := statusByIdx[strconv.Itoa(idx)]
				if (st >= 200 && st < 300) || st == http.StatusNotFound {
					summary.Succeeded++
				} else if st == http.StatusForbidden {
					permDenied[accEmail] = struct{}{}
					summary.Failed++
					stopAccount = true
				} else if st == http.StatusTooManyRequests {
					rateLimited[accEmail] = struct{}{}
					summary.Failed++
					stopAccount = true
				} else {
					summary.Failed++
				}
			}
		}
	}

	for accEmail := range permDenied {
		summary.PermissionDeniedAccounts = append(summary.PermissionDeniedAccounts, accEmail)
	}
	for accEmail := range rateLimited {
		summary.RateLimitedAccounts = append(summary.RateLimitedAccounts, accEmail)
	}
	return summary
}

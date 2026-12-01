package router

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"cf_outlook/common"
	"cf_outlook/model"
	"cf_outlook/service"
)

func setupTestRouter(t *testing.T) http.Handler {
	common.DBDriver = "sqlite"
	common.DBDSN = ":memory:"
	common.GinMode = "release"

	if err := common.InitDB(); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	if err := model.InitModel(); err != nil {
		t.Fatalf("InitModel failed: %v", err)
	}

	return SetupRouter(nil)
}

func TestAPIIntegration(t *testing.T) {
	app := setupTestRouter(t)
	defer common.CloseDB()

	// 1. 测试 GET /api/auth/status
	req := httptest.NewRequest("GET", "/api/auth/status", nil)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d", w.Code)
	}

	var statusRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &statusRes)
	if statusRes["has_admin"] != false || statusRes["db_ready"] != true {
		t.Fatalf("unexpected status: %+v", statusRes)
	}

	// 2. 测试 GET /api/auth/captcha
	req = httptest.NewRequest("GET", "/api/auth/captcha", nil)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("captcha code = %d", w.Code)
	}

	// 3. 构造验证码并注册首位管理员
	testCode := "9876"
	testCaptchaID, _ := service.CreateCaptchaToken(testCode)

	regPayload := map[string]string{
		"username":     "SuperAdmin",
		"password":     "AdminPass123!",
		"captcha_id":   testCaptchaID,
		"captcha_code": testCode,
	}
	regBytes, _ := json.Marshal(regPayload)
	req = httptest.NewRequest("POST", "/api/auth/register", bytes.NewReader(regBytes))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("register failed, code = %d, body = %s", w.Code, w.Body.String())
	}

	var regRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &regRes)
	token, ok := regRes["token"].(string)
	if !ok || token == "" {
		t.Fatalf("token missing in register response: %+v", regRes)
	}

	// 4. 测试需要认证的 GET /api/auth/me
	req = httptest.NewRequest("GET", "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("get me failed, code = %d", w.Code)
	}

	// 5. 测试批量导入 POST /api/accounts/import
	importPayload := map[string]interface{}{
		"accounts": []map[string]interface{}{
			{
				"email":         "user1@outlook.com",
				"refresh_token": "rt_mock_1",
				"tags":          []string{"主力", "重要"},
			},
			{
				"email":         "user2@outlook.com",
				"refresh_token": "rt_mock_2",
				"tags":          []string{"备用"},
			},
		},
	}
	impBytes, _ := json.Marshal(importPayload)
	req = httptest.NewRequest("POST", "/api/accounts/import", bytes.NewReader(impBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("import failed, code = %d, body = %s", w.Code, w.Body.String())
	}

	// 6. 测试账号查询 GET /api/accounts
	req = httptest.NewRequest("GET", "/api/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("list accounts failed, code = %d", w.Code)
	}

	var accListRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &accListRes)
	accs, _ := accListRes["accounts"].([]interface{})
	if len(accs) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accs))
	}

	// 7. 注入测试邮件并验证 /api/bootstrap 元数据分离与 /api/emails/:id 按需正文加载
	userObj := regRes["user"].(map[string]interface{})
	userID := userObj["id"].(string)
	codeStr := "739201"
	headersStr := `[{"name":"From","value":"noreply@openai.com"}]`
	err := model.SaveEmailsBatch([]model.Email{
		{
			ID:            "go_mail_1",
			UserID:        userID,
			AccountEmail:  "user1@outlook.com",
			Subject:       "Verification code 739201",
			SenderName:    "OpenAI",
			SenderAddress: "noreply@openai.com",
			ReceivedAt:    "2026-12-01T01:00:00Z",
			BodyPreview:   "Code is 739201",
			BodyHTML:      "<h1>739201</h1>",
			ExtractedCode: &codeStr,
			IsJunk:        0,
			IsRead:        0,
			RawHeaders:    &headersStr,
		},
		{
			ID:            "go_mail_2",
			UserID:        userID,
			AccountEmail:  "user1@outlook.com",
			Subject:       "Junk promo",
			SenderName:    "Spam",
			SenderAddress: "spam@test.com",
			ReceivedAt:    "2026-12-01T02:00:00Z",
			BodyPreview:   "Discount",
			BodyHTML:      "<p>Discount</p>",
			IsJunk:        1,
			IsRead:        0,
		},
	})
	if err != nil {
		t.Fatalf("SaveEmailsBatch failed: %v", err)
	}

	// 7.1 GET /api/bootstrap 返回轻量元数据 (不含 body_html)
	req = httptest.NewRequest("GET", "/api/bootstrap", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("bootstrap failed, code = %d, body = %s", w.Code, w.Body.String())
	}
	var bootRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &bootRes)
	bootEmails := bootRes["emails"].([]interface{})
	if len(bootEmails) != 2 {
		t.Fatalf("expected 2 emails in bootstrap, got %d", len(bootEmails))
	}
	firstBootMail := bootEmails[0].(map[string]interface{})
	if _, hasHTML := firstBootMail["body_html"]; hasHTML {
		t.Fatalf("bootstrap emails must omit body_html for CPU/bandwidth savings")
	}

	// 7.2 GET /api/emails/go_mail_1 按需返回完整正文
	req = httptest.NewRequest("GET", "/api/emails/go_mail_1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("get email detail failed, code = %d", w.Code)
	}
	var detailRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &detailRes)
	detailMail := detailRes["email"].(map[string]interface{})
	if detailMail["body_html"] != "<h1>739201</h1>" {
		t.Fatalf("unexpected detail body_html: %v", detailMail["body_html"])
	}

	// 8. POST /api/emails/batch-read (一键筛选已读：仅 inbox)
	batchReadPayload := map[string]interface{}{
		"filter": map[string]interface{}{
			"account_email": "user1@outlook.com",
			"folder":        "inbox",
		},
		"is_read":     true,
		"sync_remote": false,
	}
	brBytes, _ := json.Marshal(batchReadPayload)
	req = httptest.NewRequest("POST", "/api/emails/batch-read", bytes.NewReader(brBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("batch-read failed, code = %d, body = %s", w.Code, w.Body.String())
	}
	var brRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &brRes)
	if int(brRes["affected_count"].(float64)) != 1 {
		t.Fatalf("expected affected_count=1, got %v", brRes["affected_count"])
	}

	// 9. POST /api/emails/batch-delete (批量删除 + 推进水位线)
	batchDelPayload := map[string]interface{}{
		"ids":         []string{"go_mail_1", "go_mail_2"},
		"sync_remote": false,
	}
	bdBytes, _ := json.Marshal(batchDelPayload)
	req = httptest.NewRequest("POST", "/api/emails/batch-delete", bytes.NewReader(bdBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("batch-delete failed, code = %d, body = %s", w.Code, w.Body.String())
	}
	var bdRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &bdRes)
	if int(bdRes["affected_count"].(float64)) != 2 {
		t.Fatalf("expected affected_count=2, got %v", bdRes["affected_count"])
	}
	accAfterDel, err := model.GetAccountByID(userID, userID+"_user1@outlook.com")
	if err != nil || accAfterDel.LastEmailReceivedAt == nil || *accAfterDel.LastEmailReceivedAt != "2026-12-01T02:00:00Z" {
		t.Fatalf("expected watermark 2026-12-01T02:00:00Z after delete, got %+v", accAfterDel)
	}
}

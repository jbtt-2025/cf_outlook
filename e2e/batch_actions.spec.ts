import { test, expect } from '@playwright/test';

test.describe('Batch Read/Delete & Low-Request Bootstrap E2E', () => {
  test('1. Authenticated reload uses single /api/bootstrap with zero AuthModal requests, lazy-loads body once, and supports batch + one-click read/delete', async ({ page }) => {
    // 拦截 API 路由，验证真实网络请求次数与前端 UI/IndexedDB 联动
    const apiHits: string[] = [];

    const mockUser = {
      id: 'usr_e2e_1',
      username: 'e2e_admin',
      role: 'admin',
      status: 'active',
    };

    const mockAccounts = [
      {
        id: 'usr_e2e_1_alpha@outlook.com',
        user_id: 'usr_e2e_1',
        email: 'alpha@outlook.com',
        refresh_token: 'mock_rt_alpha',
        status: 'active',
        unread_count: 3,
        tags: '["测试"]',
        created_at: Date.now(),
      },
    ];

    let serverEmails: Array<any> = [
      {
        id: 'e2e_mail_1',
        user_id: 'usr_e2e_1',
        account_email: 'alpha@outlook.com',
        subject: 'OpenAI Login Code 112233',
        sender_name: 'OpenAI',
        sender_address: 'noreply@openai.com',
        received_at: '2026-12-01T05:00:00Z',
        body_preview: 'Your verification code is 112233',
        has_body: 1,
        extracted_code: '112233',
        is_junk: 0,
        is_read: 0,
      },
      {
        id: 'e2e_mail_2',
        user_id: 'usr_e2e_1',
        account_email: 'alpha@outlook.com',
        subject: 'GitHub Security Alert',
        sender_name: 'GitHub',
        sender_address: 'noreply@github.com',
        received_at: '2026-12-01T04:00:00Z',
        body_preview: 'New sign-in detected',
        has_body: 1,
        is_junk: 0,
        is_read: 0,
      },
      {
        id: 'e2e_mail_3',
        user_id: 'usr_e2e_1',
        account_email: 'alpha@outlook.com',
        subject: 'Weekly Update',
        sender_name: 'Newsletter',
        sender_address: 'news@example.com',
        received_at: '2026-12-01T03:00:00Z',
        body_preview: 'Here is your weekly digest',
        has_body: 1,
        is_junk: 0,
        is_read: 0,
      },
    ];

    await page.route('**/api/**', async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      apiHits.push(`${req.method()} ${url.pathname}`);

      if (url.pathname === '/api/bootstrap' && req.method() === 'GET') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            success: true,
            user: mockUser,
            accounts: mockAccounts,
            emails: serverEmails,
            server_time: Date.now(),
          }),
        });
      }

      if (url.pathname.startsWith('/api/emails/') && req.method() === 'GET') {
        const id = decodeURIComponent(url.pathname.slice('/api/emails/'.length));
        const found = serverEmails.find(m => m.id === id);
        return route.fulfill({
          status: found ? 200 : 404,
          contentType: 'application/json',
          body: JSON.stringify({
            success: Boolean(found),
            email: found ? {
              ...found,
              body_html: `<div class="lazy-loaded"><h1>Lazy Body for ${id}</h1></div>`,
              raw_headers: JSON.stringify([{ name: 'X-Lazy', value: id }]),
            } : null,
          }),
        });
      }

      if (url.pathname === '/api/emails/batch-read' && req.method() === 'POST') {
        const body = req.postDataJSON() || {};
        if (!Array.isArray(body.ids) || body.ids.length === 0) {
          await new Promise(r => setTimeout(r, 300));
        }
        const targetIds: string[] = Array.isArray(body.ids) && body.ids.length > 0
          ? body.ids
          : serverEmails.filter(m => !m.is_read).map(m => m.id);
        for (const m of serverEmails) {
          if (targetIds.includes(m.id)) {
            m.is_read = body.is_read ? 1 : 0;
          }
        }
        const unread = serverEmails.filter(m => !m.is_read).length;
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            success: true,
            affected_count: targetIds.length,
            affected_ids: targetIds,
            updated_accounts: [{ id: mockAccounts[0].id, email: mockAccounts[0].email, unread_count: unread }],
            remote_sync: {
              attempted: targetIds.length,
              succeeded: targetIds.length,
              failed: 0,
              permission_denied_accounts: [],
              rate_limited_accounts: [],
              pending_ids: [],
              pending_items: [],
            },
          }),
        });
      }

      if (url.pathname === '/api/emails/batch-delete' && req.method() === 'POST') {
        const body = req.postDataJSON() || {};
        if (!Array.isArray(body.ids) || body.ids.length === 0) {
          await new Promise(r => setTimeout(r, 300));
        }
        const targetIds: string[] = Array.isArray(body.ids) && body.ids.length > 0
          ? body.ids
          : serverEmails.map(m => m.id);
        serverEmails = serverEmails.filter(m => !targetIds.includes(m.id));
        const unread = serverEmails.filter(m => !m.is_read).length;
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            success: true,
            affected_count: targetIds.length,
            affected_ids: targetIds,
            updated_accounts: [{ id: mockAccounts[0].id, email: mockAccounts[0].email, unread_count: unread }],
            remote_sync: {
              attempted: targetIds.length,
              succeeded: targetIds.length,
              failed: 0,
              permission_denied_accounts: [],
              rate_limited_accounts: [],
              pending_ids: [],
              pending_items: [],
            },
          }),
        });
      }

      return route.fulfill({ status: 404, contentType: 'application/json', body: '{"success":false}' });
    });

    // 预置已登录 Token
    await page.addInitScript(() => {
      localStorage.setItem('cf_outlook_jwt_token', 'mock.jwt.token');
    });

    await page.goto('/');
    await expect(page.locator('text=OpenAI Login Code 112233')).toBeVisible();
    await expect(page.locator('text=GitHub Security Alert')).toBeVisible();
    await expect(page.locator('text=Weekly Update')).toBeVisible();

    // 1. 断言首屏仅触发 1 次 /api/bootstrap，彻底消除 AuthModal 静默请求和 3 次串行初始化
    expect(apiHits).toEqual(['GET /api/bootstrap']);

    // 2. 点击第一封邮件：按需懒加载正文 1 次，渲染 iframe，再切回 0 次重复请求
    const mailListPane = page.locator('section').first();
    await mailListPane.getByText('OpenAI Login Code 112233').click();
    const iframe = page.frameLocator('iframe');
    await expect(iframe.locator('h1')).toHaveText('Lazy Body for e2e_mail_1');
    expect(apiHits.filter(h => h === 'GET /api/emails/e2e_mail_1').length).toBe(1);

    await mailListPane.getByText('GitHub Security Alert').click();
    await expect(iframe.locator('h1')).toHaveText('Lazy Body for e2e_mail_2');

    // 切回第一封，不再发网络请求
    await mailListPane.getByText('OpenAI Login Code 112233').click();
    await expect(iframe.locator('h1')).toHaveText('Lazy Body for e2e_mail_1');
    expect(apiHits.filter(h => h === 'GET /api/emails/e2e_mail_1').length).toBe(1);

    // 3. 测试「批量选择 -> 勾选 2 封 -> 批量标为未读 -> 批量删除」
    await page.getByTestId('enter-batch-mode').click();
    await expect(page.getByTestId('batch-action-bar')).toBeVisible();
    await mailListPane.getByText('OpenAI Login Code 112233').click();
    await mailListPane.getByText('GitHub Security Alert').click();
    await expect(page.getByTestId('batch-delete-btn')).toContainText('删除 (2)');

    await page.getByTestId('batch-mark-unread-btn').click();
    await expect(page.locator('text=已标为未读 2 封邮件')).toBeVisible();

    // 4. 测试「一键已读」与实时进度横幅展示
    await expect(page.getByTestId('mark-all-read-btn')).toContainText('(3)');
    await page.getByTestId('mark-all-read-btn').click();
    await expect(page.getByTestId('batch-progress-banner')).toBeVisible();
    await expect(page.getByTestId('batch-progress-banner')).toContainText('正在一键已读 (3 封)');
    await expect(page.locator('text=已一键已读 3 封邮件')).toBeVisible();
    await expect(page.getByTestId('batch-progress-banner')).not.toBeVisible();
    await expect(page.getByTestId('mark-all-read-btn')).toBeDisabled();

    // 5. 测试「批量删除」选中的 1 封
    page.on('dialog', dialog => dialog.accept());
    await page.getByTestId('enter-batch-mode').click();
    await mailListPane.getByText('Weekly Update').click();
    await page.getByTestId('batch-delete-btn').click();
    await expect(mailListPane.getByText('Weekly Update')).not.toBeVisible();

    // 6. 测试「一键删除」剩余全部 2 封
    await page.getByTestId('delete-all-btn').click();
    await expect(page.locator('text=暂无匹配邮件')).toBeVisible();
  });
});

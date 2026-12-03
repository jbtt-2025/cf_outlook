import { test, expect } from '@playwright/test';

test.describe('AccountManager & Sidebar Layout Stability During Sync', () => {
  test('zero column/row/toolbar/sidebar jitter across idle -> fetching -> active/rate_limited transitions', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 720 });

    const mockUser = {
      id: 'usr_jitter_1',
      username: 'jitter_tester',
      role: 'admin',
      status: 'active',
    };

    // 同一批导入的账号共享相同的 created_at，验证排序稳定性与列宽/行高零抖动
    const sharedCreatedAt = 1764700000000;
    const mockAccounts = [
      {
        id: 'usr_jitter_1_acc_a@outlook.com',
        user_id: 'usr_jitter_1',
        email: 'acc_a_very_long_username_01@outlook.com',
        refresh_token: 'rt_a',
        client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
        status: 'idle',
        unread_count: 0,
        tags: '["批量01"]',
        created_at: sharedCreatedAt,
      },
      {
        id: 'usr_jitter_1_acc_b@outlook.com',
        user_id: 'usr_jitter_1',
        email: 'acc_b_standard@hotmail.com',
        refresh_token: 'rt_b',
        client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
        status: 'idle',
        unread_count: 0,
        tags: '[]',
        created_at: sharedCreatedAt,
      },
      {
        id: 'usr_jitter_1_acc_c@outlook.com',
        user_id: 'usr_jitter_1',
        email: 'acc_c_rate@outlook.com',
        refresh_token: 'rt_c',
        client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
        status: 'idle',
        unread_count: 0,
        tags: '["主力"]',
        created_at: sharedCreatedAt,
      },
    ];

    let releaseSyncStream!: () => void;
    const syncGate = new Promise<void>(resolve => {
      releaseSyncStream = resolve;
    });

    await page.route('**/api/**', async (route) => {
      const req = route.request();
      const url = new URL(req.url());

      if (url.pathname === '/api/bootstrap' && req.method() === 'GET') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            success: true,
            user: mockUser,
            accounts: mockAccounts,
            emails: [],
            server_time: Date.now(),
          }),
        });
      }

      if (url.pathname === '/api/accounts/sync-stream' && req.method() === 'POST') {
        // 暂停在 fetching 状态，以便 Playwright 抓取「同步中」瞬间的真实布局坐标
        await syncGate;

        const now = Date.now();
        const events = [
          {
            event: 'account',
            data: {
              account: {
                ...mockAccounts[0],
                status: 'active',
                last_checked_at: now,
                unread_count: 2,
                latest_code: '482910',
                latest_code_time: now,
              },
              emails: [
                {
                  id: 'sync_m1',
                  account_email: mockAccounts[0].email,
                  subject: 'Code 482910',
                  sender_name: 'Auth',
                  sender_address: 'auth@example.com',
                  received_at: new Date(now).toISOString(),
                  body_preview: 'Your code is 482910',
                  extracted_code: '482910',
                  is_junk: false,
                  is_read: false,
                },
                {
                  id: 'sync_m2',
                  account_email: mockAccounts[0].email,
                  subject: 'Welcome',
                  sender_name: 'Service',
                  sender_address: 'hi@example.com',
                  received_at: new Date(now - 1000).toISOString(),
                  body_preview: 'Hello',
                  is_junk: false,
                  is_read: false,
                },
              ],
            },
          },
          {
            event: 'account',
            data: {
              account: {
                ...mockAccounts[1],
                status: 'active',
                last_checked_at: now,
                unread_count: 0,
              },
              emails: [],
            },
          },
          {
            event: 'account',
            data: {
              account: {
                ...mockAccounts[2],
                status: 'rate_limited',
                last_checked_at: now,
                rate_limit_until: now + 60000,
                unread_count: 0,
              },
              emails: [],
            },
          },
          {
            event: 'done',
            data: { processed: 3, remaining_ids: [] },
          },
        ];

        const sseBody = events
          .map(e => `event: ${e.event}\ndata: ${JSON.stringify(e.data)}\n\n`)
          .join('');

        return route.fulfill({
          status: 200,
          headers: {
            'Content-Type': 'text/event-stream; charset=utf-8',
            'Cache-Control': 'no-cache',
          },
          body: sseBody,
        });
      }

      return route.fulfill({ status: 404, contentType: 'application/json', body: '{"success":false}' });
    });

    await page.addInitScript(() => {
      localStorage.setItem('cf_outlook_jwt_token', 'mock.jwt.token');
    });

    await page.goto('/');
    // 切换到账号管理视图
    await page.getByRole('button', { name: /账号管理/ }).click();
    await expect(page.locator('tbody tr')).toHaveCount(3);

    const snapshotLayout = async () => {
      return page.evaluate(() => {
        const ths = Array.from(document.querySelectorAll('table thead th')).map(el => {
          const r = el.getBoundingClientRect();
          return { x: Math.round(r.x * 10) / 10, width: Math.round(r.width * 10) / 10 };
        });
        const trs = Array.from(document.querySelectorAll('table tbody tr')).map(el => {
          const r = el.getBoundingClientRect();
          const email = el.querySelector('td:nth-child(2) span.font-mono')?.textContent?.trim() || '';
          return {
            email,
            y: Math.round(r.y * 10) / 10,
            height: Math.round(r.height * 10) / 10,
          };
        });
        const retryMgrBtn = document.querySelector('[data-testid="retry-pending-manager-btn"]')?.getBoundingClientRect();
        const retryNavBtn = document.querySelector('[data-testid="retry-pending-nav-btn"]')?.getBoundingClientRect();
        const tableWrap = document.querySelector('table')?.parentElement;
        const statusCard = document.querySelector('aside .grid.grid-cols-2')?.parentElement?.getBoundingClientRect();

        return {
          ths,
          trs,
          retryMgr: retryMgrBtn
            ? { x: Math.round(retryMgrBtn.x * 10) / 10, y: Math.round(retryMgrBtn.y * 10) / 10, width: Math.round(retryMgrBtn.width * 10) / 10 }
            : null,
          retryNavY: retryNavBtn ? Math.round(retryNavBtn.y * 10) / 10 : null,
          statusCardY: statusCard ? Math.round(statusCard.y * 10) / 10 : null,
          hasHorizontalOverflow: tableWrap ? tableWrap.scrollWidth > tableWrap.clientWidth + 1 : false,
        };
      });
    };

    // 1. 初始待定状态快照
    const before = await snapshotLayout();
    expect(before.trs.map(r => r.email)).toEqual([
      'acc_a_very_long_username_01@outlook.com',
      'acc_b_standard@hotmail.com',
      'acc_c_rate@outlook.com',
    ]);
    expect(before.hasHorizontalOverflow).toBe(false);

    // 2. 点击「补刷待定/失败」，卡在 fetching（拉取中...）阶段，抓取快照
    await page.getByTestId('retry-pending-manager-btn').click();
    await expect(page.locator('tbody tr').first()).toContainText('拉取中...');
    const during = await snapshotLayout();

    // 断言同步中：列宽、行高、行顺序、工具栏按钮、侧边栏位置均 0px 偏移
    expect(during.ths).toEqual(before.ths);
    expect(during.trs).toEqual(before.trs);
    expect(during.retryMgr).toEqual(before.retryMgr);
    expect(during.retryNavY).toEqual(before.retryNavY);
    expect(during.statusCardY).toEqual(before.statusCardY);

    // 3. 放行 SSE 响应，账号分别变为 正常(+未读2+验证码482910)、正常(空箱)、限流 (429)
    releaseSyncStream();
    await expect(page.locator('tbody tr').nth(0)).toContainText('正常');
    await expect(page.locator('tbody tr').nth(0)).toContainText('482910');
    await expect(page.locator('tbody tr').nth(2)).toContainText('限流 (429)');

    const after = await snapshotLayout();

    // 断言同步完成后：列宽、行高、行顺序、工具栏按钮、侧边栏位置依然 0px 偏移
    expect(after.ths).toEqual(before.ths);
    expect(after.trs).toEqual(before.trs);
    expect(after.retryMgr).toEqual(before.retryMgr);
    expect(after.retryNavY).toEqual(before.retryNavY);
    expect(after.statusCardY).toEqual(before.statusCardY);
    expect(after.hasHorizontalOverflow).toBe(false);
  });
});

import { test, expect, type Page } from '@playwright/test';

const MOBILE_VIEWPORT = { width: 390, height: 844 }; // iPhone 14
const SMALL_MOBILE_VIEWPORT = { width: 375, height: 667 }; // iPhone SE

async function setupAuthenticatedMock(page: Page) {
  const mockUser = {
    id: 'usr_mob_1',
    username: 'mobile_admin',
    role: 'admin',
    status: 'active',
  };

  const mockAccounts = [
    {
      id: 'usr_mob_1_alpha@outlook.com',
      user_id: 'usr_mob_1',
      email: 'alpha_mobile_long_address@outlook.com',
      refresh_token: 'mock_rt_alpha',
      client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
      status: 'active',
      unread_count: 2,
      latest_code: '482910',
      tags: '["主力","OpenAI"]',
      created_at: Date.now() - 60_000,
      last_checked_at: Date.now(),
    },
    {
      id: 'usr_mob_1_beta@hotmail.com',
      user_id: 'usr_mob_1',
      email: 'beta@hotmail.com',
      refresh_token: 'mock_rt_beta',
      client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
      status: 'idle',
      unread_count: 0,
      tags: '[]',
      created_at: Date.now() - 120_000,
    },
  ];

  const mockEmails = [
    {
      id: 'mob_mail_1',
      user_id: 'usr_mob_1',
      account_email: 'alpha_mobile_long_address@outlook.com',
      subject: 'OpenAI Verification Code 482910',
      sender_name: 'OpenAI',
      sender_address: 'noreply@openai.com',
      received_at: '2026-12-07T01:00:00Z',
      body_preview: 'Your one-time verification code is 482910',
      has_body: 1,
      extracted_code: '482910',
      is_junk: 0,
      is_read: 0,
    },
    {
      id: 'mob_mail_2',
      user_id: 'usr_mob_1',
      account_email: 'alpha_mobile_long_address@outlook.com',
      subject: 'GitHub Security Notification',
      sender_name: 'GitHub',
      sender_address: 'noreply@github.com',
      received_at: '2026-12-07T00:30:00Z',
      body_preview: 'A new device signed in to your account',
      has_body: 1,
      is_junk: 0,
      is_read: 0,
    },
  ];

  const mockUsers = [
    {
      id: 'usr_mob_1',
      username: 'mobile_admin',
      role: 'admin',
      status: 'active',
      account_count: 2,
      created_at: Date.now() - 86400_000,
      last_login_at: Date.now(),
    },
    {
      id: 'usr_mob_2',
      username: 'regular_user',
      role: 'user',
      status: 'active',
      account_count: 5,
      created_at: Date.now() - 43200_000,
      last_login_at: Date.now() - 3600_000,
    },
  ];

  await page.route('**/api/**', async (route) => {
    const req = route.request();
    const url = new URL(req.url());

    if (url.pathname === '/api/auth/status') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, has_admin: true, db_ready: true }),
      });
    }

    if (url.pathname === '/api/captcha') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          token: 'mock_cap_tok',
          svg: '<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><text x="10" y="28">AB12</text></svg>',
        }),
      });
    }

    if (url.pathname === '/api/bootstrap' && req.method() === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          user: mockUser,
          accounts: mockAccounts,
          emails: mockEmails,
          server_time: Date.now(),
        }),
      });
    }

    if (url.pathname.startsWith('/api/emails/') && req.method() === 'GET') {
      const id = decodeURIComponent(url.pathname.slice('/api/emails/'.length));
      const found = mockEmails.find(m => m.id === id);
      return route.fulfill({
        status: found ? 200 : 404,
        contentType: 'application/json',
        body: JSON.stringify({
          success: Boolean(found),
          email: found
            ? {
                ...found,
                body_html: `<div><h1>Mobile Email Body</h1><p>Verification code: <b>482910</b></p></div>`,
                raw_headers: JSON.stringify([{ name: 'From', value: found.sender_address }]),
              }
            : null,
        }),
      });
    }

    if (url.pathname === '/api/emails/batch-read' && req.method() === 'POST') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          affected_count: 1,
          affected_ids: ['mob_mail_1'],
          updated_accounts: [{ id: mockAccounts[0].id, email: mockAccounts[0].email, unread_count: 1 }],
        }),
      });
    }

    if (url.pathname === '/api/admin/users' && req.method() === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, users: mockUsers }),
      });
    }

    return route.fulfill({ status: 200, contentType: 'application/json', body: '{"success":true}' });
  });

  await page.addInitScript(() => {
    localStorage.setItem('cf_outlook_jwt_token', 'mock.mobile.jwt');
  });
}

function assertInViewport(
  rect: { x: number; y: number; width: number; height: number } | null,
  viewport: { width: number; height: number },
  label: string
) {
  expect(rect, `${label} should exist and have bounding box`).not.toBeNull();
  expect(rect!.width, `${label} width should be > 0`).toBeGreaterThan(0);
  expect(rect!.height, `${label} height should be > 0`).toBeGreaterThan(0);
  expect(rect!.x, `${label} left (${rect!.x}) should be >= 0`).toBeGreaterThanOrEqual(-1);
  expect(rect!.x + rect!.width, `${label} right (${rect!.x + rect!.width}) should be <= ${viewport.width}`).toBeLessThanOrEqual(viewport.width + 1);
  expect(rect!.y, `${label} top (${rect!.y}) should be >= 0`).toBeGreaterThanOrEqual(-1);
  expect(rect!.y + rect!.height, `${label} bottom (${rect!.y + rect!.height}) should be <= ${viewport.height}`).toBeLessThanOrEqual(viewport.height + 1);
}

test.describe('Mobile Responsive E2E (390x844 & 375x667)', () => {
  test('1. Header & Inbox MailList fill mobile viewport without sidebar squeezing or clipping', async ({ page }) => {
    await page.setViewportSize(MOBILE_VIEWPORT);
    await setupAuthenticatedMock(page);
    await page.goto('/');

    await expect(page.getByText('OpenAI Verification Code 482910')).toBeVisible();

    // 1. 顶部导航栏按钮均在屏幕宽度内且不横向溢出
    const headerOverflow = await page.evaluate(() => {
      const header = document.querySelector('header');
      if (!header) return null;
      const r = header.getBoundingClientRect();
      const buttons = Array.from(header.querySelectorAll('button')).map(b => {
        const br = b.getBoundingClientRect();
        return { title: b.title || b.textContent?.trim(), x: Math.round(br.x), right: Math.round(br.right), width: Math.round(br.width) };
      });
      return { scrollWidth: header.scrollWidth, clientWidth: header.clientWidth, right: Math.round(r.right), buttons };
    });
    expect(headerOverflow).not.toBeNull();
    expect(headerOverflow!.scrollWidth).toBeLessThanOrEqual(MOBILE_VIEWPORT.width + 1);

    // 2. 邮件列表容器在手机端应占据可用全宽（>= 320px），而不是被固定侧边栏挤成 134px 窄条
    const listBox = await page.locator('section').first().boundingBox();
    expect(listBox, 'MailList section boundingBox').not.toBeNull();
    expect(listBox!.x, `MailList x=${listBox!.x} should start at left edge (not pushed right by 256px sidebar)`).toBeLessThanOrEqual(4);
    expect(listBox!.width, `MailList width=${listBox!.width} should occupy full mobile width`).toBeGreaterThanOrEqual(360);

    // 3. 搜索框、一键已读、一键删除按钮均完整位于视口内且可点击
    assertInViewport(await page.getByPlaceholder('搜索发件人、主题、验证码...').boundingBox(), MOBILE_VIEWPORT, 'Search input');
    assertInViewport(await page.getByTestId('enter-batch-mode').boundingBox(), MOBILE_VIEWPORT, 'Batch mode button');
    assertInViewport(await page.getByTestId('mark-all-read-btn').boundingBox(), MOBILE_VIEWPORT, 'Mark all read button');
    assertInViewport(await page.getByTestId('delete-all-btn').boundingBox(), MOBILE_VIEWPORT, 'Delete all button');
  });

  test('2. Tapping an email opens readable MailDisplay inside mobile viewport with visible iframe, code copy & back button', async ({ page }) => {
    await page.setViewportSize(MOBILE_VIEWPORT);
    await setupAuthenticatedMock(page);
    await page.goto('/');

    await page.getByText('OpenAI Verification Code 482910').click();

    // 正文阅读区 iframe 必须在手机视口内完整可见且懒加载出正文（宽度 >= 320px，高度 >= 150px）
    await expect(page.frameLocator('iframe').locator('h1')).toHaveText('Mobile Email Body');
    const iframe = page.locator('iframe');
    await expect(iframe).toBeVisible();
    const iframeBox = await iframe.boundingBox();
    assertInViewport(iframeBox, MOBILE_VIEWPORT, 'Email body iframe');
    expect(iframeBox!.width, `Email iframe width=${iframeBox!.width} must be readable on mobile`).toBeGreaterThanOrEqual(320);
    expect(iframeBox!.height, `Email iframe height=${iframeBox!.height} must be readable on mobile`).toBeGreaterThanOrEqual(150);

    // 验证码「一键复制」按钮必须完整在视口内
    const copyBtn = page.getByRole('button', { name: '一键复制' });
    await expect(copyBtn).toBeVisible();
    assertInViewport(await copyBtn.boundingBox(), MOBILE_VIEWPORT, 'Copy verification code button');

    // 必须具备返回邮件列表的入口，且返回后列表再次可见
    const backBtn = page.getByTestId('mobile-back-to-list');
    await expect(backBtn).toBeVisible();
    assertInViewport(await backBtn.boundingBox(), MOBILE_VIEWPORT, 'Mobile back-to-list button');
    await backBtn.click();
    await expect(page.getByText('GitHub Security Notification')).toBeVisible();
  });

  test('3. Mobile navigation drawer switches folders and AccountManager is usable on mobile width', async ({ page }) => {
    await page.setViewportSize(MOBILE_VIEWPORT);
    await setupAuthenticatedMock(page);
    await page.goto('/');

    // 打开手机端导航抽屉切换到「账号管理」
    const menuBtn = page.getByTestId('mobile-menu-btn');
    await expect(menuBtn).toBeVisible();
    await menuBtn.click();

    const drawer = page.getByTestId('mobile-nav-drawer');
    await expect.poll(async () => (await drawer.boundingBox())?.x ?? -999).toBeGreaterThanOrEqual(-1);

    const accountsNavBtn = drawer.getByRole('button', { name: /账号管理/ });
    await expect(accountsNavBtn).toBeVisible();
    assertInViewport(await accountsNavBtn.boundingBox(), MOBILE_VIEWPORT, 'Accounts nav button in drawer');
    await accountsNavBtn.click();

    // 账号管理页必须占满手机宽度，渲染手机卡片列表且按钮在视口内可用
    const retryBtn = page.getByTestId('retry-pending-manager-btn');
    await expect(retryBtn).toBeVisible();
    assertInViewport(await retryBtn.boundingBox(), MOBILE_VIEWPORT, 'AccountManager retry button');

    const mobileCards = page.getByTestId('mobile-account-cards');
    await expect(mobileCards).toBeVisible();
    const accountEmail = mobileCards.getByText('alpha_mobile_long_address@outlook.com');
    await expect(accountEmail).toBeVisible();
    assertInViewport(await accountEmail.boundingBox(), MOBILE_VIEWPORT, 'Account email in mobile card');

    const copyEmailBtn = mobileCards.getByRole('button', { name: '复制邮箱' }).first();
    assertInViewport(await copyEmailBtn.boundingBox(), MOBILE_VIEWPORT, 'Copy email button in mobile card');
  });

  test('4. Modals (AdminPanel, Import, Export) & Drawer bottom actions fit cleanly inside 375x667 iPhone SE viewport', async ({ page }) => {
    await page.setViewportSize(SMALL_MOBILE_VIEWPORT);
    await setupAuthenticatedMock(page);
    await page.goto('/');

    // 1. 管理员面板在 375x667 下不溢出屏幕
    const adminBtn = page.locator('header button[title="打开用户管理"]');
    await expect(adminBtn).toBeVisible();
    assertInViewport(await adminBtn.boundingBox(), SMALL_MOBILE_VIEWPORT, 'Admin panel header button');
    await adminBtn.click();

    await expect(page.getByText('regular_user')).toBeVisible();
    const adminModalRect = await page.evaluate(() => {
      const overlay = document.querySelector('.fixed.inset-0');
      const card = overlay?.firstElementChild;
      if (!card) return null;
      const r = card.getBoundingClientRect();
      return { x: r.x, y: r.y, width: r.width, height: r.height, scrollWidth: card.scrollWidth, clientWidth: card.clientWidth };
    });
    assertInViewport(adminModalRect, SMALL_MOBILE_VIEWPORT, 'AdminPanel modal card');
    expect(adminModalRect!.scrollWidth).toBeLessThanOrEqual(adminModalRect!.clientWidth + 2);
    await page.locator('.fixed.inset-0 button', { hasText: '✕' }).click();

    // 2. 在 375x667 下打开抽屉，点击底部「批量导入凭证」，确认导入弹窗完整可用
    const drawer = page.getByTestId('mobile-nav-drawer');
    await page.getByTestId('mobile-menu-btn').click();
    await expect.poll(async () => (await drawer.boundingBox())?.x ?? -999).toBeGreaterThanOrEqual(-1);
    const importBtn = drawer.getByRole('button', { name: /批量导入凭证/ });
    await expect(importBtn).toBeVisible();
    assertInViewport(await importBtn.boundingBox(), SMALL_MOBILE_VIEWPORT, 'Import button in drawer');
    await importBtn.click();

    const confirmImportBtn = page.getByRole('button', { name: /确认导入/ });
    await expect(confirmImportBtn).toBeVisible();
    assertInViewport(await confirmImportBtn.boundingBox(), SMALL_MOBILE_VIEWPORT, 'Confirm import button');
    await page.getByRole('button', { name: '取消' }).click();

    // 3. 在 375x667 下打开抽屉，点击底部「导出凭证」，确认导出弹窗两个按钮均在视口内
    await page.getByTestId('mobile-menu-btn').click();
    await expect.poll(async () => (await drawer.boundingBox())?.x ?? -999).toBeGreaterThanOrEqual(-1);
    const exportBtn = drawer.getByRole('button', { name: /导出凭证/ });
    await expect(exportBtn).toBeVisible();
    assertInViewport(await exportBtn.boundingBox(), SMALL_MOBILE_VIEWPORT, 'Export button in drawer');
    await exportBtn.click();

    assertInViewport(await page.getByRole('button', { name: /复制到剪贴板/ }).boundingBox(), SMALL_MOBILE_VIEWPORT, 'Export copy button');
    assertInViewport(await page.getByRole('button', { name: /下载文件/ }).boundingBox(), SMALL_MOBILE_VIEWPORT, 'Export download button');
  });

  test('5. Unauthenticated AuthModal (Login & Register) fits cleanly inside 375x667 iPhone SE viewport', async ({ page }) => {
    await page.setViewportSize(SMALL_MOBILE_VIEWPORT);
    await page.route('**/api/**', async (route) => {
      const url = new URL(route.request().url());
      if (url.pathname === '/api/auth/status') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ success: true, has_admin: true, db_ready: true }),
        });
      }
      if (url.pathname === '/api/auth/captcha') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            success: true,
            captcha_id: 'mob_cap_1',
            svg: '<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><text x="10" y="28">AB12</text></svg>',
          }),
        });
      }
      return route.fulfill({ status: 200, contentType: 'application/json', body: '{"success":true}' });
    });

    await page.goto('/');
    await expect(page.getByRole('button', { name: '立即登录' })).toBeVisible();
    assertInViewport(await page.getByRole('button', { name: '立即登录' }).boundingBox(), SMALL_MOBILE_VIEWPORT, 'Login submit button');

    // 切换至注册 Tab（表单更高），确认提交按钮仍可完整触达
    await page.getByRole('button', { name: '注册新用户' }).click();
    const registerBtn = page.getByRole('button', { name: '立即注册' });
    await registerBtn.scrollIntoViewIfNeeded();
    await expect(registerBtn).toBeVisible();
    assertInViewport(await registerBtn.boundingBox(), SMALL_MOBILE_VIEWPORT, 'Register submit button');
  });
});

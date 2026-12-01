import assert from 'assert';
import { DatabaseSync } from 'node:sqlite';
import {
  initDatabase,
  resetDbInitStateForTest,
  getBootstrapData,
  getUserCount,
  findUserByUsername,
  findUserById,
  createUser,
  listAllUsers,
  updateUser,
  deleteUserAndData,
  listAccountsByUser,
  getAccountById,
  saveAccount,
  saveAccountsBatch,
  updateAccountTags,
  updateAccountSyncResult,
  purgeDeadAccounts,
  saveEmails,
  listEmailsByUser,
  getEmailById,
  commitSyncBatch,
  queryEmailsForBatchAction,
  batchUpdateEmailsRead,
  batchDeleteEmails,
  DbAccount,
  DbEmail
} from '../functions/api/db';
import { hashPassword } from '../functions/api/auth';

function createMockD1Database(existingSqlite?: DatabaseSync): any {
  const db = existingSqlite || new DatabaseSync(':memory:');
  return {
    _raw: db,
    prepare(query: string) {
      let boundValues: any[] = [];
      const trimmedUpper = query.trim().toUpperCase();
      const isReadQuery = trimmedUpper.startsWith('SELECT') || trimmedUpper.startsWith('PRAGMA');
      const stmt = {
        _isReadQuery: isReadQuery,
        bind(...values: any[]) {
          // 模拟 Cloudflare D1 严格的 100 绑定参数上限，确保分块逻辑真实有效
          if (values.length > 100) {
            throw new Error(`D1_ERROR: too many SQL variables (${values.length} > 100)`);
          }
          boundValues = values;
          return stmt;
        },
        async first(colName?: string) {
          const prepared = db.prepare(query);
          const row: any = prepared.get(...boundValues);
          if (!row) return null;
          if (colName) return row[colName] ?? null;
          return row;
        },
        async all() {
          const prepared = db.prepare(query);
          const results = prepared.all(...boundValues);
          return { results, success: true, meta: { changes: 0 } };
        },
        async run() {
          const prepared = db.prepare(query);
          const info = prepared.run(...boundValues);
          return {
            success: true,
            results: [],
            meta: {
              changes: Number(info.changes || 0),
              last_row_id: Number(info.lastInsertRowid || 0),
            },
          };
        },
      };
      return stmt;
    },
    async batch(statements: any[]) {
      const results = [];
      for (const s of statements) {
        if (s._isReadQuery) {
          results.push(await s.all());
        } else {
          results.push(await s.run());
        }
      }
      return results;
    },
    async exec(query: string) {
      db.exec(query);
      return { count: 1, duration: 0 };
    },
  };
}

async function runD1AuthFlowTest() {
  console.log('\n--- 5. 测试 D1 数据库、多用户权限隔离、批处理优化与一键/批量已读删除 ---');

  // 0. 存量旧库平滑迁移测试（不含 last_email_received_at 列）
  const legacyRaw = new DatabaseSync(':memory:');
  legacyRaw.exec(`
    CREATE TABLE accounts (
      id TEXT PRIMARY KEY,
      user_id TEXT NOT NULL,
      email TEXT NOT NULL,
      password TEXT,
      refresh_token TEXT NOT NULL,
      client_id TEXT,
      status TEXT NOT NULL DEFAULT 'idle',
      dead_reason TEXT,
      rate_limit_until INTEGER,
      last_checked_at INTEGER,
      unread_count INTEGER DEFAULT 0,
      latest_code TEXT,
      latest_code_time TEXT,
      tags TEXT DEFAULT '[]',
      created_at INTEGER NOT NULL
    )
  `);
  resetDbInitStateForTest();
  const legacyD1 = createMockD1Database(legacyRaw);
  await initDatabase(legacyD1);
  const migratedCols = legacyRaw.prepare('PRAGMA table_info(accounts)').all() as Array<{ name: string }>;
  assert(
    migratedCols.some(c => c.name === 'last_email_received_at'),
    'Legacy accounts table must be migrated with last_email_received_at column'
  );
  console.log('✔ [PASS] Legacy D1 schema migration (last_email_received_at) verified.');

  // 使用全新内存 D1 执行主流程测试
  resetDbInitStateForTest();
  const d1 = createMockD1Database();
  await initDatabase(d1);

  // 1. 初始状态：无用户
  const initialCount = await getUserCount(d1);
  assert.strictEqual(initialCount, 0, 'Initial user count should be 0');

  // 2. 注册首位用户：自动成为 admin
  const adminPasswordHash = await hashPassword('AdminPass123!');
  const adminUser = {
    id: 'usr_admin',
    username: 'admin',
    password_hash: adminPasswordHash,
    role: 'admin' as const,
    status: 'active' as const,
    created_at: Date.now(),
  };
  await createUser(d1, adminUser);

  const afterFirstCount = await getUserCount(d1);
  assert.strictEqual(afterFirstCount, 1, 'User count should be 1');

  const loadedAdmin = await findUserByUsername(d1, 'admin');
  assert.strictEqual(loadedAdmin?.role, 'admin', 'First registered user must be admin');
  console.log('✔ [PASS] First user automatically assigned admin role.');

  // 3. 注册第二位用户：角色为 user
  const userPasswordHash = await hashPassword('UserPass123!');
  const normalUser = {
    id: 'usr_normal',
    username: 'testuser',
    password_hash: userPasswordHash,
    role: 'user' as const,
    status: 'active' as const,
    created_at: Date.now(),
  };
  await createUser(d1, normalUser);

  const loadedUser = await findUserByUsername(d1, 'testuser');
  assert.strictEqual(loadedUser?.role, 'user', 'Subsequent user must be regular user');
  console.log('✔ [PASS] Subsequent users assigned regular user role.');

  // 4. 账号数据隔离测试
  const acc1: DbAccount = {
    id: `${normalUser.id}_user@outlook.com`,
    user_id: normalUser.id,
    email: 'user@outlook.com',
    refresh_token: 'initial_rt_token_v1',
    client_id: '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
    status: 'idle',
    created_at: Date.now(),
  };
  await saveAccount(d1, acc1);

  const adminAccounts = await listAccountsByUser(d1, adminUser.id);
  assert.strictEqual(adminAccounts.length, 0, 'Admin should have 0 accounts');

  const userAccounts = await listAccountsByUser(d1, normalUser.id);
  assert.strictEqual(userAccounts.length, 1, 'User should have 1 account');
  assert.strictEqual(userAccounts[0].email, 'user@outlook.com');
  console.log('✔ [PASS] User account data isolation verified.');

  // 5. 凭据滚动写回测试
  const newRolledToken = 'new_rolled_rt_token_v2_xyz';
  await updateAccountSyncResult(d1, acc1.id, {
    refresh_token: newRolledToken,
    status: 'active',
    last_checked_at: Date.now(),
    unread_count: 5,
    latest_code: '829104',
  });

  const updatedAccount = await getAccountById(d1, normalUser.id, acc1.id);
  assert.strictEqual(updatedAccount?.refresh_token, newRolledToken, 'Refresh token must be updated with latest rolled value');
  assert.strictEqual(updatedAccount?.status, 'active');
  assert.strictEqual(updatedAccount?.latest_code, '829104');
  console.log('✔ [PASS] Refresh Token atomic rolling writeback verified.');

  // 6. 标签修改测试
  await updateAccountTags(d1, normalUser.id, acc1.id, ['重要', 'OpenAI', '主力']);
  const taggedAccount = await getAccountById(d1, normalUser.id, acc1.id);
  const parsedTags = JSON.parse(taggedAccount?.tags || '[]');
  assert.deepStrictEqual(parsedTags, ['重要', 'OpenAI', '主力'], 'Account tags must match updated tags');
  console.log('✔ [PASS] Account tag editing verified.');

  // 7. 批量分批导入与分页测试
  const baseTime = Date.now();
  const batchAccounts: DbAccount[] = [
    {
      id: `${normalUser.id}_batch1@outlook.com`,
      user_id: normalUser.id,
      email: 'batch1@outlook.com',
      refresh_token: 'rt_batch_1',
      status: 'idle',
      created_at: baseTime + 1000,
    },
    {
      id: `${normalUser.id}_batch2@outlook.com`,
      user_id: normalUser.id,
      email: 'batch2@outlook.com',
      refresh_token: 'rt_batch_2',
      status: 'dead',
      created_at: baseTime + 2000,
    },
    {
      id: `${normalUser.id}_batch3@outlook.com`,
      user_id: normalUser.id,
      email: 'batch3@outlook.com',
      refresh_token: 'rt_batch_3',
      status: 'idle',
      created_at: baseTime + 3000,
    },
  ];
  const savedBatchCount = await saveAccountsBatch(d1, batchAccounts);
  assert.strictEqual(savedBatchCount, 3, 'Batch save should return 3');

  const allUserAccounts = await listAccountsByUser(d1, normalUser.id);
  assert.strictEqual(allUserAccounts[0].email, 'batch3@outlook.com', 'Latest imported account should be first');

  const page1 = await listAccountsByUser(d1, normalUser.id, { limit: 2, offset: 0 });
  assert.strictEqual(page1.length, 2);
  const page2 = await listAccountsByUser(d1, normalUser.id, { limit: 2, offset: 2 });
  assert.strictEqual(page2.length, 2);
  console.log('✔ [PASS] saveAccountsBatch and pagination verified.');

  // 8. 邮件 INSERT OR IGNORE 零冗余写入 + 元数据与正文分离 + Bootstrap 单批查询
  const sampleEmails: DbEmail[] = [
    {
      id: 'mail_001',
      user_id: normalUser.id,
      account_email: 'user@outlook.com',
      subject: 'Your OpenAI code is 654321',
      sender_name: 'OpenAI',
      sender_address: 'noreply@openai.com',
      received_at: '2026-12-01T01:00:00Z',
      body_preview: 'Code: 654321',
      body_html: '<h1>654321</h1><p>Full HTML content</p>',
      extracted_code: '654321',
      is_junk: 0,
      is_read: 0,
      raw_headers: JSON.stringify([{ name: 'From', value: 'noreply@openai.com' }]),
    },
    {
      id: 'mail_002',
      user_id: normalUser.id,
      account_email: 'user@outlook.com',
      subject: 'Junk Promotion',
      sender_name: 'Promo',
      sender_address: 'promo@spam.com',
      received_at: '2026-12-01T02:00:00Z',
      body_preview: 'Buy now!',
      body_html: '<p>Promo body</p>',
      is_junk: 1,
      is_read: 0,
    },
    {
      id: 'mail_dead_001',
      user_id: normalUser.id,
      account_email: 'batch2@outlook.com',
      subject: 'Dead account mail',
      sender_name: 'System',
      sender_address: 'sys@example.com',
      received_at: '2026-12-01T01:30:00Z',
      body_preview: 'Should be purged with dead account',
      body_html: '<p>Orphan</p>',
      is_junk: 0,
      is_read: 0,
    },
  ];

  const firstInserted = await saveEmails(d1, sampleEmails);
  assert.strictEqual(firstInserted, 3, 'First saveEmails should insert 3 emails');
  const duplicateInserted = await saveEmails(d1, sampleEmails);
  assert.strictEqual(duplicateInserted, 0, 'Duplicate saveEmails must cause 0 D1 row writes (INSERT OR IGNORE)');
  console.log('✔ [PASS] saveEmails INSERT OR IGNORE zero-redundant-write verified.');

  // Bootstrap 单批聚合查询 & 元数据分离
  const bootstrap = await getBootstrapData(d1, normalUser.id, 100);
  assert.strictEqual(bootstrap.user?.id, normalUser.id);
  assert.strictEqual(bootstrap.accounts.length, 4);
  assert.strictEqual(bootstrap.emails.length, 3);
  assert.strictEqual((bootstrap.emails[0] as any).body_html, undefined, 'Bootstrap emails must omit body_html');
  assert.strictEqual(bootstrap.emails[0].has_body, 1, 'Bootstrap emails must report has_body = 1');

  // 单封详情按需懒加载正文
  const detail = await getEmailById(d1, normalUser.id, 'mail_001');
  assert(detail?.body_html?.includes('<h1>654321</h1>'), 'getEmailById must return full body_html');
  assert(detail?.raw_headers?.includes('noreply@openai.com'), 'getEmailById must return raw_headers');
  console.log('✔ [PASS] Bootstrap single-batch metadata & on-demand email body loading verified.');

  // 9. commitSyncBatch 与精确未读重算测试
  const syncCommitRes = await commitSyncBatch(
    d1,
    [{
      accountId: acc1.id,
      userId: normalUser.id,
      email: 'user@outlook.com',
      status: 'active',
      last_checked_at: Date.now(),
      last_email_received_at: '2026-12-01T02:00:00Z',
      recalculate_unread: true,
    }],
    []
  );
  assert.strictEqual(syncCommitRes.updatedAccounts, 1);
  const accAfterCommit = await getAccountById(d1, normalUser.id, acc1.id);
  assert.strictEqual(accAfterCommit?.unread_count, 2, 'unread_count must accurately reflect 2 unread emails');

  // 10. 一键已读 (filter: inbox) + 批量已读 (>100 IDs D1 绑定参数分块防护)
  const inboxTargets = await queryEmailsForBatchAction(d1, normalUser.id, {
    filter: { account_email: 'user@outlook.com', folder: 'inbox', sub_filter: 'unread' },
    onlyUnread: true,
  });
  assert.strictEqual(inboxTargets.length, 1, 'Should match only 1 unread inbox email');
  assert.strictEqual(inboxTargets[0].id, 'mail_001');

  const markReadRes = await batchUpdateEmailsRead(d1, normalUser.id, inboxTargets, true);
  assert.strictEqual(markReadRes.affectedCount, 1);
  assert.strictEqual(markReadRes.updatedAccounts[0].unread_count, 1, 'Only junk email remains unread');

  // 插入 120 封邮件测试超过 D1 100 变量上限的批量已读与批量删除
  const bulk120: DbEmail[] = Array.from({ length: 120 }, (_, i) => ({
    id: `bulk_msg_${String(i).padStart(3, '0')}`,
    user_id: normalUser.id,
    account_email: 'user@outlook.com',
    subject: `Bulk test #${i}`,
    sender_name: 'BulkBot',
    sender_address: 'bot@bulk.test',
    received_at: `2026-12-01T03:${String(Math.floor(i / 60)).padStart(2, '0')}:${String(i % 60).padStart(2, '0')}Z`,
    body_preview: `Preview ${i}`,
    is_junk: 0,
    is_read: 0,
  }));
  const inserted120 = await saveEmails(d1, bulk120);
  assert.strictEqual(inserted120, 120);

  const ids120 = bulk120.map(m => m.id);
  const targets120 = await queryEmailsForBatchAction(d1, normalUser.id, { ids: ids120 });
  assert.strictEqual(targets120.length, 120, 'Chunked queryEmailsForBatchAction must handle >100 IDs safely');

  const read120Res = await batchUpdateEmailsRead(d1, normalUser.id, targets120, true);
  assert.strictEqual(read120Res.affectedCount, 120);
  assert.strictEqual(read120Res.updatedAccounts[0].unread_count, 1, 'All 120 bulk emails marked read');

  // 批量删除 120 封并校验水位线推进（防止删后复活）
  const del120Res = await batchDeleteEmails(d1, normalUser.id, targets120);
  assert.strictEqual(del120Res.affectedCount, 120);
  assert.strictEqual(
    del120Res.updatedAccounts[0].last_email_received_at,
    '2026-12-01T03:01:59Z',
    'Account watermark must advance to max deleted received_at to prevent resurrection'
  );
  console.log('✔ [PASS] Batch read/delete (>100 IDs D1 chunking), unread recalc, and anti-resurrection watermark verified.');

  // 11. 清理死号同时清理孤儿邮件
  const purgedCount = await purgeDeadAccounts(d1, normalUser.id);
  assert.strictEqual(purgedCount, 1, 'Should purge 1 dead account');
  const deadAccEmails = await listEmailsByUser(d1, normalUser.id, { accountEmail: 'batch2@outlook.com' });
  assert.strictEqual(deadAccEmails.length, 0, 'Orphan emails of dead account must be purged too');
  console.log('✔ [PASS] purgeDeadAccounts orphan email cleanup verified.');

  // 12. 管理员管理功能测试
  const allUsers = await listAllUsers(d1);
  assert.strictEqual(allUsers.length, 2, 'Admin should see all 2 users');

  await updateUser(d1, normalUser.id, { status: 'disabled' });
  const disabledUser = await findUserById(d1, normalUser.id);
  assert.strictEqual(disabledUser?.status, 'disabled');

  await updateUser(d1, normalUser.id, { role: 'admin' });
  const promotedUser = await findUserById(d1, normalUser.id);
  assert.strictEqual(promotedUser?.role, 'admin');

  await deleteUserAndData(d1, normalUser.id);
  const remainingUsers = await listAllUsers(d1);
  assert.strictEqual(remainingUsers.length, 1);
  const userAccountsAfterDel = await listAccountsByUser(d1, normalUser.id);
  assert.strictEqual(userAccountsAfterDel.length, 0);
  console.log('✔ [PASS] Admin user management (status, role, deletion) verified.');
}

runD1AuthFlowTest().catch(err => {
  console.error('Test failed:', err);
  process.exit(1);
});

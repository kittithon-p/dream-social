// Browser E2E against a RUNNING stack (web + api + worker + scheduler + Postgres). Never point it at production.
// Usage: cd <dir with playwright installed> && BASE_URL=http://127.0.0.1:3000 E2E_PASSWORD=... node scripts/smoke/web-e2e.js
// It creates a brand, a mock account and a post (approved, scheduled, then cancelled). E2E_APPROVER_EMAIL approves
// when the brand forbids self-approval. Everything it creates is deleted at the end, also when a step fails.
// The API's APP_URL must equal BASE_URL's origin (Origin check), and the web build's API_ORIGIN must reach the API.
// Leave CHROME_PATH unset: Playwright then runs its headless shell. A full Chrome takes the keyboard focus on macOS.
// web-open.js, next to this file, takes the same variables and checks that every page opens with its data already drawn.

const { chromium } = require('playwright');
const BASE = process.env.BASE_URL || 'http://127.0.0.1:3000';
const EMAIL = process.env.E2E_EMAIL || 'owner@example.com';
const PASSWORD = process.env.E2E_PASSWORD;
if (!PASSWORD) { console.error('E2E_PASSWORD is required'); process.exit(2); }
const SUFFIX = Date.now().toString(36);
const out = [];
const log = (k, v) => { out.push(k + ': ' + v); };
let cleanup = async () => {}; // set once signed in; removes what this run created, also after a failed step
(async () => {
  const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {});
  const ctx = await browser.newContext({ locale: 'th-TH', timezoneId: 'Asia/Bangkok', viewport: { width: 1366, height: 900 } });
  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', e => errors.push('pageerror ' + e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push('console ' + m.text()); });
  // 1) unauthenticated redirect
  await page.goto(BASE + '/brands');
  await page.waitForURL(/\/login/);
  log('redirect', page.url());
  // 2) login
  await page.locator('input[type=email]').fill(EMAIL);
  await page.locator('input[type=password]').fill(PASSWORD);
  await Promise.all([page.waitForURL(/\/brands/, { timeout: 15000 }), page.locator('button[type=submit]').click()]);
  log('after login', page.url());
  // Works on a fresh install too: the run creates the brand it needs in step 4.
  await page.locator('main h1').first().waitFor({ timeout: 10000 });
  log('brands page', true);
  await page.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-brands.png', fullPage: true });
  let cleaned = false;
  cleanup = async () => {
    if (cleaned) return;
    cleaned = true;
    await page.goto(BASE + '/dashboard');
    const result = await page.evaluate(async (suffix) => {
      const csrf = () => (document.cookie.split('; ').find((c) => c.startsWith('ds_csrf=')) || '=').split('=')[1];
      const get = async (path) => (await (await fetch('/api/v1' + path)).json()).data || [];
      const send = async (method, path) => (await fetch('/api/v1' + path, { method, headers: { 'X-CSRF-Token': csrf(), 'Content-Type': 'application/json' }, body: method === 'POST' ? '{}' : undefined })).status;
      const ws = '/workspaces/' + (await (await fetch('/api/v1/me')).json()).data.workspaces[0].id;
      const done = [];
      for (const post of await get(ws + '/posts?q=' + encodeURIComponent(suffix))) {
        if (['SCHEDULED', 'QUEUED', 'PAUSED'].includes(post.status)) await send('POST', ws + '/posts/' + post.id + '/cancel');
        done.push('post ' + await send('DELETE', ws + '/posts/' + post.id));
      }
      for (const account of (await get(ws + '/social-accounts')).filter((a) => a.display_name.includes(suffix))) done.push('account ' + await send('DELETE', ws + '/social-accounts/' + account.id));
      for (const brand of (await get(ws + '/brands')).filter((b) => b.name.includes(suffix))) done.push('brand ' + await send('DELETE', ws + '/brands/' + brand.id));
      return done;
    }, SUFFIX);
    log('cleanup', result.join(', ') || 'nothing to remove');
  };
  // 3) dashboard
  await page.goto(BASE + '/dashboard');
  await page.waitForLoadState('networkidle');
  await page.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-dashboard.png', fullPage: true });
  log('dashboard title', await page.title());
  // 4) create brand via form
  await page.goto(BASE + '/brands/new');
  await page.waitForLoadState('networkidle');
  log('brand form labels', JSON.stringify((await page.locator('main label').allInnerTexts()).slice(0, 8)));
  await page.locator('main input[name=name]').first().fill('E2E แบรนด์ทดสอบ ' + SUFFIX);
  const slug = page.locator('main input[name=slug]').first();
  if (await slug.count()) await slug.fill('e2e-' + SUFFIX);
  await page.locator('main button[type=submit]').last().click();
  await page.waitForTimeout(2500);
  log('after create url', page.url());
  const api = await page.evaluate(async () => { const me = await (await fetch('/api/v1/me')).json(); const ws = me.data.workspaces[0].id; const b = await (await fetch('/api/v1/workspaces/' + ws + '/brands')).json(); return b.data.map(x => x.name); });
  log('brands via API', JSON.stringify(api));
  // 5) team page + roles tab
  await page.goto(BASE + '/team?tab=roles');
  await page.waitForLoadState('networkidle');
  log('roles visible', (await page.locator('main').getByText(/AI Agent/).count()) > 0);
  await page.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-team.png', fullPage: true });
  // 6) activity log
  await page.goto(BASE + '/activity');
  await page.waitForLoadState('networkidle');
  log('activity has brand.create', (await page.locator('[title="brand.create"]').count()) > 0);
  // 6b) publishing flow on a throw-away mock account: create → submit → approve → schedule → cancel
  const apiGet = (path) => page.evaluate(async (p) => (await (await fetch('/api/v1' + p)).json()).data, path);
  const wsId = (await apiGet('/me')).workspaces[0].id;
  const account = 'E2E Mock ' + SUFFIX, title = 'E2E โพสต์ ' + SUFFIX;
  const brandName = (await apiGet('/workspaces/' + wsId + '/brands')).find((b) => b.name.includes(SUFFIX)).name;
  await page.goto(BASE + '/social-accounts');
  const mock = page.locator('section[aria-labelledby=connect-mock]');
  await mock.locator('select').selectOption({ label: brandName });
  await mock.locator('input[name=display_name]').fill(account);
  await mock.locator('button[type=submit]').click();
  await page.locator('main li', { hasText: account }).waitFor({ timeout: 15000 });
  log('mock account', account);
  await page.goto(BASE + '/posts/new');
  await page.locator('main select').first().selectOption({ label: brandName });
  // The page is filled in from top to bottom, and a refused submit leads to the accounts.
  const y = async (locator) => (await locator.first().boundingBox()).y;
  const caption = page.getByRole('textbox', { name: 'แคปชันหลัก' });
  await page.getByRole('checkbox', { name: new RegExp(account) }).waitFor();
  const order = [page.locator('main select'), page.locator('main input[type=file]').locator('xpath=ancestor::section'), page.getByRole('checkbox', { name: new RegExp(account) }), caption, page.locator('main input[type=url]'), page.getByLabel(/^ชื่อโพสต์/)];
  const tops = []; for (const field of order) tops.push(await y(field));
  if (tops.some((top, i) => i > 0 && top <= tops[i - 1])) throw new Error('composer order: ' + tops.map(Math.round));
  // Start from the last field, so that the accounts are out of sight before the button is pressed.
  await page.getByLabel(/^ชื่อโพสต์/).evaluate((field) => field.scrollIntoView({ block: 'start', behavior: 'instant' }));
  const box = await page.getByRole('checkbox', { name: new RegExp(account) }).boundingBox();
  if (box.y + box.height > 0) throw new Error('the accounts are still on the screen, the scroll check would prove nothing');
  await page.getByRole('button', { name: 'ส่งอนุมัติ' }).click();
  const refusal = page.locator('main section', { has: page.getByRole('checkbox', { name: new RegExp(account) }) }).getByRole('alert');
  await refusal.waitFor({ timeout: 5000 });
  await page.waitForTimeout(1000); // smooth scrolling
  const refusalTop = await y(refusal);
  if (refusalTop < 0 || refusalTop > page.viewportSize().height) throw new Error('the refused submit did not scroll to the accounts');
  log('composer order', true);
  await page.locator('main label', { hasText: account }).click();
  await caption.fill('ทดสอบอัตโนมัติ ' + SUFFIX);
  await page.getByLabel(/^ชื่อโพสต์/).fill(title);
  await page.waitForURL(/\?post=/, { timeout: 20000 }); // autosave created the draft
  const postId = new URL(page.url()).searchParams.get('post');
  await page.getByRole('button', { name: 'ส่งอนุมัติ' }).click();
  const postStatus = async () => (await apiGet('/workspaces/' + wsId + '/posts/' + postId)).post.status;
  const waitStatus = async (wanted) => {
    for (let i = 0; i < 40; i++) { const s = await postStatus(); if (wanted.includes(s)) return s; await page.waitForTimeout(500); }
    throw new Error('post did not reach ' + wanted.join('/') + ', is ' + await postStatus());
  };
  if (await waitStatus(['PENDING_REVIEW', 'APPROVED']) === 'PENDING_REVIEW') {
    // A brand may forbid self-approval: pass E2E_APPROVER_EMAIL (same password unless E2E_APPROVER_PASSWORD).
    let reviewer = page, reviewerCtx = null;
    if (process.env.E2E_APPROVER_EMAIL) {
      reviewerCtx = await browser.newContext({ locale: 'th-TH', timezoneId: 'Asia/Bangkok' });
      reviewer = await reviewerCtx.newPage();
      await reviewer.goto(BASE + '/login');
      await reviewer.locator('input[type=email]').fill(process.env.E2E_APPROVER_EMAIL);
      await reviewer.locator('input[type=password]').fill(process.env.E2E_APPROVER_PASSWORD || PASSWORD);
      await Promise.all([reviewer.waitForURL((u) => !u.pathname.startsWith('/login'), { timeout: 15000 }), reviewer.locator('button[type=submit]').click()]);
    }
    await reviewer.goto(BASE + '/approvals');
    await reviewer.getByRole('button', { name: new RegExp('ตรวจ.*' + SUFFIX) }).click();
    await reviewer.getByRole('dialog').getByRole('button', { name: 'อนุมัติ', exact: true }).click();
    await waitStatus(['APPROVED']);
    if (reviewerCtx) await reviewerCtx.close();
  }
  log('approved', true);
  await page.goto(BASE + '/posts/new?post=' + postId);
  await page.getByRole('button', { name: /^ตั้งเวลา/ }).click();
  const dialog = page.getByRole('dialog');
  const tomorrow = new Date(Date.now() + 86400000).toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok' });
  // The app's own date and time fields: a day is picked in the calendar that opens, the time in two lists.
  await dialog.locator('[data-slot=date-field]').click();
  const day = page.locator(`[data-day="${tomorrow}"]`);
  if (!(await day.count())) await page.locator('table[role=grid]').locator('xpath=preceding-sibling::div').locator('button').last().click();
  await day.click();
  const time = dialog.locator('[data-slot=time-field] select');
  await time.nth(0).selectOption('09');
  await time.nth(1).selectOption('00');
  await dialog.locator('button[type=submit]').click();
  log('scheduled status', await waitStatus(['SCHEDULED']));
  await page.goto(BASE + '/queue');
  await page.locator('main').getByText(title).first().waitFor({ timeout: 15000 });
  log('visible in queue', true);
  // Leave nothing waiting to publish.
  const cancelled = await page.evaluate(async (p) => { const c = document.cookie.split('; ').find((x) => x.startsWith('ds_csrf=')); const r = await fetch(p, { method: 'POST', headers: { 'X-CSRF-Token': c ? c.split('=')[1] : '', 'Content-Type': 'application/json' }, body: '{}' }); return r.status; }, '/api/v1/workspaces/' + wsId + '/posts/' + postId + '/cancel');
  log('cancelled', cancelled);
  // 7) security settings: sessions
  await page.goto(BASE + '/settings?tab=security');
  await page.waitForLoadState('networkidle');
  await page.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-security.png', fullPage: true });
  // 8) dark mode + mobile
  const m = await browser.newContext({ locale: 'th-TH', viewport: { width: 390, height: 844 }, colorScheme: 'dark', storageState: await ctx.storageState() });
  const mp = await m.newPage();
  await mp.goto(BASE + '/dashboard');
  await mp.waitForLoadState('networkidle');
  await mp.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-mobile-dark.png' });
  await cleanup();
  // 9) logout
  const status = await page.evaluate(async () => { const c = document.cookie.split('; ').find(x => x.startsWith('ds_csrf=')); const r = await fetch('/api/v1/auth/logout', { method: 'POST', headers: { 'X-CSRF-Token': c ? c.split('=')[1] : '' } }); return r.status; });
  log('logout', status);
  await page.goto(BASE + '/dashboard');
  await page.waitForURL(/\/login/);
  log('after logout', page.url());
  log('js errors', JSON.stringify(errors.filter(e => !/401/.test(e)).slice(0, 5)));
  await browser.close();
  console.log(out.join('\n'));
})().catch(async (e) => {
  try { await cleanup(); } catch (cleanupError) { log('cleanup failed', cleanupError.message.split('\n')[0]); }
  console.log(out.join('\n'));
  console.log('FAILED: ' + e.message.split('\n')[0]);
  process.exit(1);
});
// Browser E2E against a RUNNING stack (web + api + worker + scheduler + Postgres). Never point it at production.
// Usage: cd <dir with playwright installed> && BASE_URL=http://127.0.0.1:3000 E2E_PASSWORD=... node scripts/smoke/web-e2e.js
// The API's APP_URL must equal BASE_URL's origin (Origin check), and the web build's API_ORIGIN must reach the API.

const { chromium } = require('playwright');
const BASE = process.env.BASE_URL || 'http://127.0.0.1:3000';
const EMAIL = process.env.E2E_EMAIL || 'owner@sunnybooks.com';
const PASSWORD = process.env.E2E_PASSWORD;
if (!PASSWORD) { console.error('E2E_PASSWORD is required'); process.exit(2); }
const SUFFIX = Date.now().toString(36);
const out = [];
const log = (k, v) => { out.push(k + ': ' + v); };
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
  await page.locator('main').getByText('SunnyBooks', { exact: true }).first().waitFor({ timeout: 10000 });
  log('brands visible', (await page.locator('main').getByText('Green4Living', { exact: true }).count()) > 0);
  await page.screenshot({ path: (process.env.SHOT_DIR || '/tmp') + '/e2e-brands.png', fullPage: true });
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
  log('activity has brand.create', (await page.getByText(/brand\.create/).count()) > 0);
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
  // 9) logout
  const status = await page.evaluate(async () => { const c = document.cookie.split('; ').find(x => x.startsWith('ds_csrf=')); const r = await fetch('/api/v1/auth/logout', { method: 'POST', headers: { 'X-CSRF-Token': c ? c.split('=')[1] : '' } }); return r.status; });
  log('logout', status);
  await page.goto(BASE + '/dashboard');
  await page.waitForURL(/\/login/);
  log('after logout', page.url());
  log('js errors', JSON.stringify(errors.filter(e => !/401/.test(e)).slice(0, 5)));
  await browser.close();
  console.log(out.join('\n'));
})().catch(e => { console.log(out.join('\n')); console.log('FAILED: ' + e.message.split('\n')[0]); process.exit(1); });
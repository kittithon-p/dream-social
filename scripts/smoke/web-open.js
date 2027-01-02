// Browser check that every page opens complete, against a RUNNING stack (web + api). Never point it at production.
// Usage: cd <dir with playwright installed> && BASE_URL=http://127.0.0.1:3000 E2E_PASSWORD=... node scripts/smoke/web-open.js
// Every read the browser's code asks the API for is held back (pictures are not), so what a page shows can only have
// come with the page itself.
// A page fails when a spinner, a grey block or a loading state is drawn, when its picture (text and places of
// elements) changes after the document was read, or when the console reports an error. Every page is opened on a
// desktop and a phone, in the light and the dark theme. Of a closed select only the chosen entry counts.
// On phones, also a narrow one, a page fails too when it can be pushed sideways or when a control lies under another one.
// One thing is left out: in the month view of /calendar the posts appear only when the calendar library has measured
// its cells (it places them by those sizes). The grid around them may not move.
// A web font that arrives after the first frame changes widths by a pixel or two (the fonts use `swap`, and a routed
// page has no cache): places are compared only while no font is being loaded, the text in every frame.
// It only reads. OAUTH_API_URL (the API's own origin) additionally checks the consent page: it registers one client.
// CHROME_PATH should stay unset: a full Chrome takes the keyboard focus on macOS.

const { chromium } = require('playwright');
const BASE = process.env.BASE_URL || 'http://127.0.0.1:3000';
const EMAIL = process.env.E2E_EMAIL || 'owner@example.com';
const PASSWORD = process.env.E2E_PASSWORD;
const ONLY = process.env.ONLY ? new RegExp(process.env.ONLY) : null;
if (!PASSWORD) { console.error('E2E_PASSWORD is required'); process.exit(2); }

const PAGES = [
  '/dashboard', '/calendar', '/posts/new', '/posts/:post', '/drafts', '/approvals', '/queue', '/published', '/failed',
  '/campaigns', '/media', '/automation', '/automation?tab=webhooks', '/analytics', '/ai', '/activity', '/brands',
  '/brands/new', '/brands/:brand', '/social-accounts', '/team', '/team?tab=invitations', '/team?tab=roles', '/api-mcp',
  '/integrations', '/notifications', '/settings', '/settings?tab=security', '/settings?tab=notifications',
  '/settings?tab=workspace', '/settings?tab=plan', '/settings?tab=setup', '/settings?tab=operator',
];
const VIEWS = [
  { name: 'desktop, all brands', viewport: { width: 1366, height: 900 } },
  { name: 'desktop, one brand, folded menu', viewport: { width: 1366, height: 900 }, brand: true, folded: true },
  { name: 'phone, one brand', viewport: { width: 390, height: 844 }, brand: true },
  { name: 'narrow phone', viewport: { width: 360, height: 740 }, brand: true },
  { name: 'desktop, dark theme', viewport: { width: 1366, height: 900 }, brand: true, dark: true },
  { name: 'phone, dark theme, all brands', viewport: { width: 390, height: 844 }, dark: true },
];

// Runs in the page before anything else: notes every picture that a frame shows once the document has been read.
function watch() {
  // A fraction of a pixel of difference in how a size is worked out is not a picture anyone can tell apart.
  const same = (a, b) => b && a.text === b.text && (!a.places || !b.places || (a.places.length === b.places.length &&
    a.places.every((place, i) => place.every((value, k) => (k ? Math.abs(value - b.places[i][k]) < 1 : value === b.places[i][k])))));
  window.__pictures = [];
  window.__busy = null;
  const late = '@media (min-width: 768px) { main .ds-calendar [role="row"] [class*="ds-ev-"] { visibility: hidden !important } }';
  const read = () => {
    if (document.head && !document.getElementById('web-open-late')) document.head.append(Object.assign(document.createElement('style'), { id: 'web-open-late', textContent: late, nonce: document.querySelector('script[nonce]')?.nonce ?? '' }));
    const main = document.querySelector('main');
    if (main) {
      const busy = main.parentElement.querySelector('[aria-busy="true"], .animate-spin, .animate-pulse');
      if (busy && !window.__busy) window.__busy = busy.outerHTML.slice(0, 200);
      if (document.readyState !== 'loading') {
        // Without what cannot be seen: the hidden form field behind a switch gets its size only in the browser.
        const places = [];
        for (const e of main.querySelectorAll('h1,h2,h3,p,li,tr,button,a,input,select,textarea,img,svg')) {
          const style = getComputedStyle(e), r = e.getBoundingClientRect();
          if (style.opacity === '0' || style.visibility === 'hidden' || (!r.width && !r.height)) continue;
          places.push([e.tagName, r.x, r.y, r.width, r.height]);
        }
        // Of a closed list only the chosen entry can be seen; which others it offers may differ with the width.
        let text = main.innerText;
        for (const list of main.querySelectorAll('select')) text = text.replace(list.innerText, list.selectedOptions[0]?.text ?? '');
        // Asked for after the places were measured: measuring is what makes the browser start on a font.
        const picture = { text, places: document.fonts.status === 'loading' ? null : places };
        const last = window.__pictures.at(-1);
        if (!same(picture, last)) window.__pictures.push(picture);
        else if (!last.places) last.places = picture.places;
      }
    }
    requestAnimationFrame(read);
  };
  requestAnimationFrame(read);
}

// Runs in the page: what does not fit on the part of it that can be seen now.
function misfits() {
  const out = [];
  const name = (e) => (e.getAttribute('aria-label') || e.innerText || e.id || e.tagName).trim().split('\n')[0].slice(0, 50);
  const wide = document.documentElement.scrollWidth - document.documentElement.clientWidth;
  if (wide > 1) out.push(`the page is ${wide} px too wide`);
  const bar = (e) => e.closest('header, .sticky, .fixed');
  for (const e of document.querySelectorAll('button, a[href], select, input:not([type=hidden]), textarea, [role=button], [role=tab], [role=switch]')) {
    const r = e.getBoundingClientRect(), style = getComputedStyle(e);
    const y = r.top + r.height / 2;
    if (r.width < 4 || r.height < 4 || y < 0 || y > innerHeight || style.visibility === 'hidden' || style.opacity === '0' || e.closest('[inert], [aria-hidden=true], .sr-only')) continue;
    for (const x of [r.left + 3, r.left + r.width / 2, r.right - 3]) {
      if (x < 0 || x > innerWidth) continue;
      const top = document.elementFromPoint(x, y);
      // Its own button at the end of a field is fine, and so is content that passes below a bar which stays in place.
      if (!top || top.contains(e) || e.parentElement.contains(top) || top.closest('label')?.control === e || (bar(top) && bar(top) !== bar(e))) continue;
      out.push(`"${name(e)}" lies under "${name(top.closest('button, a, select, input') ?? top)}"`);
      break;
    }
  }
  return out;
}

const difference = (a, b) => {
  const lines = (picture) => picture.text.split('\n').concat((picture.places ?? []).map((place) => place.map((value) => (typeof value === 'number' ? Math.round(value) : value)).join(',')));
  const [before, after] = [lines(a), lines(b)];
  const gone = before.filter((line) => !after.includes(line)).slice(0, 4);
  const came = after.filter((line) => !before.includes(line)).slice(0, 4);
  return `gone ${JSON.stringify(gone)} came ${JSON.stringify(came)}`;
};

async function open(context, path, narrow) {
  const page = await context.newPage();
  const errors = [], held = [];
  page.on('pageerror', (e) => errors.push('pageerror ' + e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push('console ' + m.text()); });
  await page.route(/\/(api|\.well-known)\//, (route) => {
    const request = route.request();
    if (request.method() !== 'GET' || !['fetch', 'xhr', 'eventsource'].includes(request.resourceType())) return route.continue();
    held.push(new URL(route.request().url()).pathname);
  });
  await page.goto(BASE + path, { waitUntil: 'load' });
  // The frame is inert until it has been taken over by the browser.
  await page.waitForFunction(() => !document.querySelector('[inert]'), null, { timeout: 15000 }).catch(() => errors.push('never became usable'));
  await page.waitForTimeout(1200);
  const seen = await page.evaluate(() => ({ pictures: window.__pictures, busy: window.__busy, url: location.pathname + location.search }));
  const unfit = new Set();
  if (narrow) {
    const { height, screen } = await page.evaluate(() => ({ height: document.documentElement.scrollHeight, screen: innerHeight }));
    for (let y = 0; y < Math.min(height, 12 * screen); y += screen - 100) {
      await page.evaluate((to) => scrollTo(0, to), y);
      await page.waitForTimeout(50);
      for (const problem of await page.evaluate(misfits)) unfit.add(problem);
    }
  }
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.close();
  const problems = [...errors, ...unfit];
  if (seen.busy) problems.push('loading state drawn: ' + seen.busy);
  if (!seen.pictures.length) problems.push('nothing drawn');
  if (seen.pictures.length > 1) problems.push(`${seen.pictures.length} pictures: ${difference(seen.pictures[0], seen.pictures.at(-1))}`);
  if (seen.url.startsWith('/login')) problems.push('sent to sign-in');
  return { problems, held };
}

(async () => {
  const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {});
  const signIn = await browser.newContext();
  const page = await signIn.newPage();
  await page.goto(BASE + '/login');
  await page.locator('input[type=email]').fill(EMAIL);
  await page.locator('input[type=password]').fill(PASSWORD);
  await Promise.all([page.waitForURL((url) => !url.pathname.startsWith('/login'), { timeout: 15000 }), page.locator('button[type=submit]').click()]);
  const ids = await page.evaluate(async () => {
    const get = async (path) => (await (await fetch('/api/v1' + path)).json()).data || [];
    const ws = (await get('/me')).workspaces[0].id;
    const brand = (await get(`/workspaces/${ws}/brands`)).find((b) => b.status === 'active');
    const post = (await get(`/workspaces/${ws}/posts?limit=1${brand ? '&brand_id=' + brand.id : ''}`))[0];
    return { ws, brand: brand && brand.id, post: post && post.id };
  });
  const state = await signIn.storageState();
  await signIn.close();
  const paths = PAGES.filter((path) => (ids.brand || !path.includes(':brand')) && (ids.post || !path.includes(':post')))
    .map((path) => path.replace(':brand', ids.brand).replace(':post', ids.post));
  if (process.env.OAUTH_API_URL) {
    const redirect = 'http://127.0.0.1:9/callback';
    const client = await (await fetch(process.env.OAUTH_API_URL + '/oauth/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ client_name: 'web-open check', redirect_uris: [redirect], token_endpoint_auth_method: 'none' }),
    })).json();
    if (client.client_id) paths.push('/oauth/consent?' + new URLSearchParams({ client_id: client.client_id, redirect_uri: redirect, response_type: 'code', code_challenge: 'a'.repeat(43), code_challenge_method: 'S256', scope: 'social:read social:draft', state: 'x' }));
    else console.log('consent page skipped: ' + JSON.stringify(client));
  }
  let failed = 0;
  for (const view of VIEWS) {
    const context = await browser.newContext({ viewport: view.viewport, storageState: state, colorScheme: view.dark ? 'dark' : 'light' });
    await context.addInitScript(watch);
    const choice = (name, value) => ({ name, value, url: BASE });
    const cookies = [];
    if (view.brand && ids.brand) cookies.push(choice('ds_workspace', `${ids.ws}:${ids.brand}`));
    if (view.folded) cookies.push(choice('ds_sidebar', '1'));
    if (cookies.length) await context.addCookies(cookies);
    console.log(`\n== ${view.name}`);
    for (const path of paths) {
      if (ONLY && !ONLY.test(path)) continue;
      const { problems, held } = await open(context, path, view.viewport.width < 640);
      if (problems.length) failed += 1;
      console.log(`${problems.length ? 'FAIL' : 'ok  '} ${path.split('?client_id')[0]}${held.length ? '  (held back: ' + [...new Set(held)].join(' ').replaceAll(ids.ws, ':ws') + ')' : ''}`);
      for (const problem of problems) console.log('       ' + problem.slice(0, 600));
    }
    await context.close();
  }
  await browser.close();
  console.log(failed ? `\n${failed} page opens failed` : '\nevery page opened complete and fits');
  process.exit(failed ? 1 : 0);
})().catch((error) => { console.error(error); process.exit(1); });

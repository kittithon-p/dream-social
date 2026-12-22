// MCP + OAuth smoke test against a RUNNING LOCAL stack (api + mcp-server + Postgres). It refuses any non-localhost URL
// and never prints a token, code or password. It leaves one DRAFT post behind.
//
// Usage: node scripts/smoke/mcp.mjs
//   BASE_URL       the api's APP_URL (OAuth issuer), default http://localhost:3000
//   API_URL        where /api/v1 and /oauth/* answer, default BASE_URL (http://localhost:8080 in dev)
//   MCP_URL        default BASE_URL + /mcp (http://localhost:8083/mcp in dev)
//   SMOKE_EMAIL    default editor@dreamsocial.test (see scripts/dev/seed-test-users.mjs)
//   SMOKE_PASSWORD default TEST_PASSWORD, else the seed script's default
import { createHash, randomBytes, randomUUID } from 'node:crypto'

const BASE = (process.env.BASE_URL ?? 'http://localhost:3000').replace(/\/+$/, '')
// The dev web server does not proxy /oauth or /mcp: talk to the api and the mcp-server directly.
const DEV = BASE === 'http://localhost:3000'
const API = (process.env.API_URL ?? (DEV ? 'http://localhost:8080' : BASE)).replace(/\/+$/, '')
const MCP = process.env.MCP_URL ?? (DEV ? 'http://localhost:8083/mcp' : `${BASE}/mcp`)
const EMAIL = process.env.SMOKE_EMAIL ?? 'editor@dreamsocial.test'
const PASSWORD = process.env.SMOKE_PASSWORD ?? process.env.TEST_PASSWORD ?? 'Test-Password-2026'
const REDIRECT = 'http://127.0.0.1:9/callback' // never opened: the code is read from the JSON answer
const SCOPES = 'social:read social:draft social:schedule'
const PROTOCOL = '2025-11-25'

for (const url of [BASE, API, MCP]) {
  if (!['localhost', '127.0.0.1', '[::1]'].includes(new URL(url).hostname)) {
    console.error(`refusing to run: ${new URL(url).host} is not localhost`)
    process.exit(2)
  }
}

let step = 0
function check(ok, what) {
  if (!ok) throw new Error(what)
  console.log(`ok ${++step} - ${what}`)
}

const http = (url, init = {}) => fetch(url, { redirect: 'manual', signal: AbortSignal.timeout(20000), ...init })

async function json(res, what, status = 200) {
  const text = await res.text()
  if (res.status !== status) {
    // Error bodies carry codes and messages, never credentials.
    throw new Error(`${what}: HTTP ${res.status} ${res.ok ? '' : text.slice(0, 300)}`)
  }
  return text ? JSON.parse(text) : null
}

const form = (values) => ({ method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams(values) })

async function signIn() {
  const res = await http(`${API}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Origin: new URL(BASE).origin },
    body: JSON.stringify({ email: EMAIL, password: PASSWORD }),
  })
  const body = await json(res, 'sign in')
  if (body.data?.mfa_required) throw new Error(`${EMAIL} has 2FA enabled: use an account without it`)
  const cookies = Object.fromEntries(res.headers.getSetCookie().map((c) => c.split(';')[0].split(/=(.*)/s)))
  const csrf = Object.entries(cookies).find(([name]) => /csrf/i.test(name))?.[1] ?? ''
  return {
    Cookie: Object.entries(cookies).map(([k, v]) => `${k}=${v}`).join('; '),
    'X-CSRF-Token': csrf,
    'Content-Type': 'application/json',
    Origin: new URL(BASE).origin,
  }
}

let rpcID = 0
function rpc(token, method, params) {
  return http(MCP, {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', 'MCP-Protocol-Version': PROTOCOL },
    body: JSON.stringify({ jsonrpc: '2.0', id: ++rpcID, method, params }),
  })
}

async function call(token, name, args) {
  const body = await json(await rpc(token, 'tools/call', { name, arguments: args }), name)
  if (body.error) throw new Error(`${name}: ${body.error.message}`)
  const r = body.result
  return { error: r.isError ? r.content[0].text : null, data: r.structuredContent?.data, meta: r.structuredContent?.meta ?? {} }
}

async function main() {
  const unauthorized = await http(MCP, { method: 'POST', body: '{}' })
  check(unauthorized.status === 401 && unauthorized.headers.get('www-authenticate')?.includes('resource_metadata='), 'no token: 401 with resource_metadata')

  const client = await json(await http(`${API}/oauth/register`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ client_name: 'Dream Social smoke test', redirect_uris: [REDIRECT], token_endpoint_auth_method: 'none' }),
  }), 'register', 201)
  check(Boolean(client.client_id), 'dynamic client registration')

  const verifier = randomBytes(48).toString('base64url')
  const state = randomUUID()
  const resource = `${BASE}/mcp`
  const request = {
    response_type: 'code', client_id: client.client_id, redirect_uri: REDIRECT, scope: SCOPES, state, resource,
    code_challenge: createHash('sha256').update(verifier).digest('base64url'), code_challenge_method: 'S256',
  }
  const authorize = await http(`${API}/oauth/authorize?${new URLSearchParams(request)}`)
  check(authorize.status === 302 && authorize.headers.get('location')?.includes('/oauth/consent'), 'authorize redirects to the consent page')

  const session = await signIn()
  const consent = (await json(await http(`${API}/api/v1/oauth/authorize?${new URLSearchParams(request)}`, { headers: session }), 'consent data')).data
  const ws = consent.workspaces[0]
  check(Boolean(ws), `signed in as ${EMAIL}, consent page data loaded`)
  const scopes = ws.scopes.filter((s) => s.requested && s.allowed).map((s) => s.scope)
  const decision = (await json(await http(`${API}/api/v1/oauth/authorize/decision`, {
    method: 'POST', headers: session, body: JSON.stringify({ ...request, approve: true, workspace_id: ws.id, brand_ids: null, scopes }),
  }), 'consent decision')).data
  const back = new URL(decision.redirect_to)
  check(back.searchParams.get('state') === state && back.searchParams.get('iss') === BASE, 'consent approved; redirect carries state and iss')

  let tokens = await json(await http(`${API}/oauth/token`, form({
    grant_type: 'authorization_code', client_id: client.client_id, code: back.searchParams.get('code'), redirect_uri: REDIRECT, code_verifier: verifier, resource,
  })), 'code exchange')
  check(tokens.token_type === 'Bearer' && !tokens.scope.includes('social:publish'), 'code exchanged for tokens without social:publish')
  let access = tokens.access_token

  const init = await json(await rpc(access, 'initialize', { protocolVersion: PROTOCOL, capabilities: {}, clientInfo: { name: 'smoke', version: '1' } }), 'initialize')
  check(init.result?.serverInfo?.name === 'dream-social', 'initialize')
  const list = await json(await rpc(access, 'tools/list', {}), 'tools/list')
  check(list.result?.tools?.length === 45, 'tools/list returns 45 tools')

  const brands = await call(access, 'list_brands', { workspace_id: ws.id })
  check(!brands.error && brands.data.length > 0, 'list_brands')

  const title = `MCP smoke ${randomUUID().slice(0, 8)}`
  const draft = { workspace_id: ws.id, brand_id: brands.data[0].id, title, caption: 'smoke test draft', idempotency_key: `smoke-${randomUUID()}` }
  const first = await call(access, 'create_draft', draft)
  const second = await call(access, 'create_draft', draft)
  check(!first.error && !second.error && second.meta.idempotent_replay === true, 'create_draft sent twice with one idempotency key is replayed')
  const posts = await call(access, 'list_posts', { workspace_id: ws.id, q: title })
  check(!posts.error && posts.data.length === 1, 'only one post exists')

  const post = posts.data[0].id
  const unconfirmed = await call(access, 'schedule_post', { workspace_id: ws.id, post_id: post, mode: 'next_slot', idempotency_key: `smoke-${randomUUID()}` })
  check(unconfirmed.error?.startsWith('confirmation_required'), 'a near-publish without a confirmation token is refused')

  const publish = await rpc(access, 'tools/call', { name: 'publish_post', arguments: { workspace_id: ws.id, post_id: post, idempotency_key: `smoke-${randomUUID()}` } })
  check(publish.status === 403 && publish.headers.get('www-authenticate')?.includes('insufficient_scope'), 'publish_post without social:publish is refused (403)')

  const rules = await call(access, 'list_automations', { workspace_id: ws.id })
  check(!rules.error && Array.isArray(rules.data), 'list_automations')
  // An editor may not write rules; an account that may gets a PAUSED one (it is left behind).
  const rule = await call(access, 'create_automation', {
    workspace_id: ws.id, brand_id: brands.data[0].id, name: `${title} rule`, trigger_type: 'article_published',
    actions: [{ type: 'create_draft', template: '{{title}} {{url}}' }], idempotency_key: `smoke-${randomUUID()}`,
  })
  check(rule.error ? rule.error.startsWith('forbidden') : rule.data.status === 'paused', 'create_automation is refused for the role or creates a paused rule')

  // Refused before anything is fetched: this script makes no request to the outside world.
  const blocked = await call(access, 'import_article', { workspace_id: ws.id, brand_id: brands.data[0].id, url: 'http://127.0.0.1:9/', idempotency_key: `smoke-${randomUUID()}` })
  check(blocked.error?.startsWith('ssrf_blocked'), 'import_article refuses a private address')

  // Captions cost money. Only the refusal without a confirmation token and the dry run are tried: neither calls a provider.
  const accounts = await call(access, 'list_social_accounts', { workspace_id: ws.id, brand_id: brands.data[0].id })
  const generate = { workspace_id: ws.id, brand_id: brands.data[0].id, social_account_ids: accounts.data?.slice(0, 1).map((a) => a.id) ?? [], text: 'smoke test' }
  const unpaid = await call(access, 'generate_social_posts', { ...generate, idempotency_key: `smoke-${randomUUID()}` })
  check(unpaid.error?.startsWith('confirmation_required'), 'generate_social_posts without a confirmation token is refused')
  if (generate.social_account_ids.length) {
    const estimate = await call(access, 'generate_social_posts', { ...generate, dry_run: true })
    check(estimate.error ? estimate.error.startsWith('ai_not_configured') : typeof estimate.data.remaining_budget_usd === 'number',
      'generate_social_posts dry run shows the budget, or says that AI is not configured')
  }

  const old = access
  tokens = await json(await http(`${API}/oauth/token`, form({ grant_type: 'refresh_token', client_id: client.client_id, refresh_token: tokens.refresh_token })), 'refresh')
  access = tokens.access_token
  check((await rpc(access, 'tools/list', {})).status === 200 && (await rpc(old, 'tools/list', {})).status === 401, 'refresh rotates the tokens')

  const revoked = await http(`${API}/oauth/revoke`, form({ client_id: client.client_id, token: tokens.refresh_token }))
  check(revoked.status === 200 && (await rpc(access, 'tools/list', {})).status === 401, 'revoke ends the grant')
  console.log('PASS')
}

main().catch((err) => {
  console.error(`FAIL - ${err.message}`)
  process.exit(1)
})

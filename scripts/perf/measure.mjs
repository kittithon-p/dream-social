// Times the API and the MCP list tools of a LOCAL stack that uses the performance data set (scripts/perf/seed).
// It only reads. Usage: node scripts/perf/measure.mjs [--only=substring]
//   API_URL   default http://127.0.0.1:18080 (also the api's APP_URL)
//   MCP_URL   default http://127.0.0.1:18083/mcp
//   PERF_RUNS requests per endpoint, default 30
import { createHash, randomBytes, randomUUID } from 'node:crypto'
import { loadavg } from 'node:os'

const API = (process.env.API_URL ?? 'http://127.0.0.1:18080').replace(/\/+$/, '')
const MCP = process.env.MCP_URL ?? 'http://127.0.0.1:18083/mcp'
const RUNS = Number(process.env.PERF_RUNS ?? 30)
const ONLY = process.argv.find((a) => a.startsWith('--only='))?.slice(7)
const PASSWORD = 'Perf-Password-2026'
const REDIRECT = 'http://127.0.0.1:9/callback'

for (const url of [API, MCP]) {
  if (!['localhost', '127.0.0.1', '[::1]'].includes(new URL(url).hostname)) {
    console.error(`refusing to run: ${new URL(url).host} is not localhost`)
    process.exit(2)
  }
}

const http = (url, init = {}) => fetch(url, { redirect: 'manual', signal: AbortSignal.timeout(120000), ...init })

async function json(res, what, status = 200) {
  const text = await res.text()
  if (res.status !== status) throw new Error(`${what}: HTTP ${res.status} ${text.slice(0, 300)}`)
  return JSON.parse(text)
}

async function signIn(email) {
  const res = await http(`${API}/api/v1/auth/login`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', Origin: API }, body: JSON.stringify({ email, password: PASSWORD }),
  })
  await json(res, 'sign in')
  const cookies = Object.fromEntries(res.headers.getSetCookie().map((c) => c.split(';')[0].split(/=(.*)/s)))
  return {
    Cookie: Object.entries(cookies).map(([k, v]) => `${k}=${v}`).join('; '),
    'X-CSRF-Token': Object.entries(cookies).find(([n]) => /csrf/i.test(n))?.[1] ?? '',
    'Content-Type': 'application/json',
    Origin: API,
  }
}

function percentile(sorted, p) {
  return sorted[Math.min(sorted.length - 1, Math.ceil((p / 100) * sorted.length) - 1)]
}

async function time(name, runs, once) {
  if (ONLY && !name.includes(ONLY)) return
  await once()
  const ms = []
  let size = 0
  for (let i = 0; i < runs; i++) {
    const start = performance.now()
    size = await once()
    ms.push(performance.now() - start)
  }
  ms.sort((a, b) => a - b)
  console.log(`| ${name} | ${percentile(ms, 50).toFixed(0)} | ${percentile(ms, 95).toFixed(0)} | ${(size / 1024).toFixed(0)} |`)
}

async function mcpToken(session, resourceBase) {
  const client = await json(await http(`${API}/oauth/register`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ client_name: 'Performance check', redirect_uris: [REDIRECT], token_endpoint_auth_method: 'none' }),
  }), 'register', 201)
  const verifier = randomBytes(48).toString('base64url')
  const resource = `${resourceBase}/mcp`
  const request = {
    response_type: 'code', client_id: client.client_id, redirect_uri: REDIRECT, scope: 'social:read', state: randomUUID(), resource,
    code_challenge: createHash('sha256').update(verifier).digest('base64url'), code_challenge_method: 'S256',
  }
  const consent = (await json(await http(`${API}/api/v1/oauth/authorize?${new URLSearchParams(request)}`, { headers: session }), 'consent')).data
  const decision = (await json(await http(`${API}/api/v1/oauth/authorize/decision`, {
    method: 'POST', headers: session,
    body: JSON.stringify({ ...request, approve: true, workspace_id: consent.workspaces[0].id, brand_ids: null, scopes: ['social:read'] }),
  }), 'decision')).data
  const tokens = await json(await http(`${API}/oauth/token`, {
    method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ grant_type: 'authorization_code', client_id: client.client_id, code: new URL(decision.redirect_to).searchParams.get('code'),
      redirect_uri: REDIRECT, code_verifier: verifier, resource }),
  }), 'token')
  return tokens.access_token
}

let rpcID = 0
async function rpc(token, method, params) {
  const res = await http(MCP, {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', 'MCP-Protocol-Version': '2025-11-25' },
    body: JSON.stringify({ jsonrpc: '2.0', id: ++rpcID, method, params }),
  })
  const text = await res.text()
  if (res.status !== 200) throw new Error(`${method}: HTTP ${res.status} ${text.slice(0, 200)}`)
  return { body: JSON.parse(text), size: text.length }
}

const iso = (d) => d.toISOString().slice(0, 10)
const day = (offset) => iso(new Date(Date.now() + offset * 86400000))

async function main() {
  console.log(`load average at start: ${loadavg().map((l) => l.toFixed(1)).join(' ')}; ${RUNS} requests per line`)
  for (const email of ['manager@example.com', 'limited@example.com']) {
    const session = await signIn(email)
    const ws = (await json(await http(`${API}/api/v1/workspaces`, { headers: session }), 'workspaces')).data[0]
    const W = ws.id ?? ws.workspace?.id
    const get = async (path) => {
      const res = await http(`${API}/api/v1/workspaces/${W}${path}`, { headers: session })
      const text = await res.text()
      if (res.status !== 200) throw new Error(`${path}: HTTP ${res.status} ${text.slice(0, 300)}`)
      return text.length
    }
    const brand = (await json(await http(`${API}/api/v1/workspaces/${W}/brands`, { headers: session }), 'brands')).data[0].id
    const month = `from=${day(-14)}&to=${day(28)}&timezone=Asia/Bangkok`
    const week = `from=${day(-3)}&to=${day(4)}&timezone=Asia/Bangkok`
    const period = `from=${day(-30)}&to=${day(0)}&simulated=true`
    const year = `from=${day(-365)}&to=${day(0)}&simulated=true`
    const all = [
      ['calendar month', `/calendar?${month}`], ['calendar month, one brand', `/calendar?${month}&brand_id=${brand}`], ['calendar week', `/calendar?${week}`],
      ['queue', '/queue'], ['queue, one brand', `/queue?brand_id=${brand}`],
      ['posts, first page', '/posts'], ['posts, published', '/posts?status=PUBLISHED'], ['posts, failed or unknown', '/posts?status=FAILED,UNKNOWN'],
      ['posts, drafts of one brand', `/posts?status=DRAFT&brand_id=${brand}`], ['posts, search', '/posts?q=weekend'], ['posts, search without a match', '/posts?q=zzzzqqq'],
      ['approvals', '/approvals'],
      ['dashboard: brands', '/brands'], ['dashboard: members', '/members'], ['dashboard: activity', '/audit-logs?limit=8'],
      ['dashboard: social accounts', '/social-accounts'], ['templates', '/templates'], ['posting schedule', `/brands/${brand}/posting-schedule`], ['plan', '/plan'], ['activity log, filtered', '/audit-logs?action=post.'],
      ['analytics overview, 30 days', `/analytics/overview?${period}`], ['analytics overview, 1 year', `/analytics/overview?${year}`],
      ['analytics top posts, 30 days', `/analytics/top-posts?${period}`], ['analytics top posts, 1 year', `/analytics/top-posts?${year}`],
      ['analytics compare by brand, 30 days', `/analytics/compare?by=brand&${period}`], ['analytics best times', `/analytics/best-times?simulated=true`],
      ['analytics accounts, 30 days', `/analytics/accounts?${period}`], ['analytics export CSV, 30 days', `/analytics/export?format=csv&${period}`],
      ['media library', '/media'], ['media library, search', '/media?q=picture'], ['media library, tag', '/media?tag=tag3'],
      ['notifications', '/notifications'], ['notifications, unread', '/notifications?unread=true'],
    ]
    const rows = email.startsWith('manager') ? all : all.filter(([n]) => /^(calendar month|queue|posts, first|posts, search|analytics overview, 30|notifications)/.test(n))
    console.log(`\n${email.split('@')[0]} (${email.startsWith('manager') ? 'all 50 brands' : '5 of 50 brands'})\n\n| request | p50 ms | p95 ms | KB |\n|---|---:|---:|---:|`)
    for (const [name, path] of rows) {
      try {
        await time(name, RUNS, () => get(path))
      } catch (error) {
        console.log(`| ${name} | error | ${error.message.slice(0, 150)} | |`)
      }
    }
    if (!email.startsWith('manager') || (ONLY && !ONLY.startsWith('mcp'))) continue
    const token = await mcpToken(session, API)
    const tools = (await rpc(token, 'tools/list', {})).body.result.tools.filter((t) => /^(list|get)_/.test(t.name))
    console.log('\n| MCP tool | p50 ms | p95 ms | KB |\n|---|---:|---:|---:|')
    for (const tool of tools) {
      const required = tool.inputSchema.required ?? []
      const known = { workspace_id: W, brand_id: brand, from: day(-14), to: day(28) }
      if (required.some((r) => !(r in known))) continue
      const args = Object.fromEntries(Object.entries(known).filter(([k]) => required.includes(k) || (k === 'workspace_id' && tool.name !== 'list_workspaces')))
      try {
        // A token may call 120 tools a minute, so each tool gets fewer runs.
        await time(`mcp ${tool.name}`, 6, async () => {
          let r = await rpc(token, 'tools/call', { name: tool.name, arguments: args })
          if (r.body.result?.isError && r.body.result.content[0].text.startsWith('rate_limited')) {
            await new Promise((done) => setTimeout(done, 61000))
            r = await rpc(token, 'tools/call', { name: tool.name, arguments: args })
          }
          if (r.body.error || r.body.result.isError) throw new Error(r.body.error?.message ?? r.body.result.content[0].text)
          return r.size
        })
      } catch (error) {
        console.log(`| mcp ${tool.name} | error | ${error.message.slice(0, 150)} | |`)
      }
    }
  }
  console.log(`\nload average at end: ${loadavg().map((l) => l.toFixed(1)).join(' ')}`)
}

main().catch((error) => {
  console.error(error.message)
  process.exit(1)
})

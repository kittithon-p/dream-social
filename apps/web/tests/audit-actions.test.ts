import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

import en from '@/i18n/messages/en.json'

// Every action the server can write to the activity log has a sentence. The Go sources are the list.
const ROOT = join(__dirname, '../../..')
const DOMAINS = 'ai_provider|api_key|apikey|article|auth|automation|brand|campaign|integration|invitation|media|media_folder|member|oauth|post|queue|role|social_account|tcas|template|user|webhook|website|workspace'
const ACTION = new RegExp(`"((?:${DOMAINS})\\.[a-z0-9_]+(?:\\.[a-z0-9_]+)?)"`, 'g')
/** Literals of the same shape that are queue jobs or outbox topics, not activity entries. */
const NOT_ACTIONS = new Set(['automation.fire', 'automation.retry', 'post.changed', 'post.deleted', 'post.source_sync', 'article.deleted'])
/** Built by concatenation in Go, so no literal to find. */
const COMPOSED = [
  'automation.active', 'automation.paused',
  'post.approval.approved', 'post.approval.rejected', 'post.approval.changes_requested',
  'article.published', 'article.updated', 'article.unpublished', 'article.deleted',
  'tcas.created', 'tcas.updated', 'tcas.cancelled', 'tcas.invalid',
]

function goFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) return goFiles(path)
    return name.endsWith('.go') && !name.endsWith('_test.go') ? [path] : []
  })
}

describe('activity log actions', () => {
  it('has a text for every action in the server code', () => {
    const found = new Set<string>(COMPOSED)
    for (const file of goFiles(join(ROOT, 'internal'))) {
      const source = readFileSync(file, 'utf8')
      if (!/audit\.(Record|Entry)|recordIntg|recordGrantEvent|s\.record\(/.test(source)) continue
      for (const match of source.matchAll(ACTION)) if (!NOT_ACTIONS.has(match[1]!)) found.add(match[1]!)
    }
    expect(found.size).toBeGreaterThan(60)
    const labels = en.audit as Record<string, string>
    expect([...found].filter((action) => !labels[action]).sort()).toEqual([])
  })
})

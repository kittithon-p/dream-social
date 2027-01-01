import { readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'

import { describe, expect, it } from 'vitest'

import { goSources } from './go-sources'

const APP = join(__dirname, '../app')

/** Every page of the web app as a pattern: route groups are not part of the address, [name] stands for any one segment. */
function pages(dir: string, path: string[] = []): RegExp[] {
  return readdirSync(dir).flatMap((name) => {
    const child = join(dir, name)
    if (statSync(child).isDirectory()) return pages(child, name.startsWith('(') ? path : [...path, name.startsWith('[') ? '[^/]+' : name])
    return name === 'page.tsx' ? [new RegExp(`^/${path.join('/')}$`)] : []
  })
}

// How the server writes the link of a notice: the field itself, a variable called link, the argument after the
// notice's parameters, and the helper for posts. A "+" after the text means an id follows.
const FORMS = [
  /LinkPath:\s*"(\/[^"]*)"(\s*\+)?/g,
  /\blink\s*:?=\s*"(\/[^"]*)"(\s*\+)?/g,
  /\},\s*"(\/[^"]*)"(\s*\+)?/g,
  /func postLink\([^)]*\) string \{ return "(\/[^"]*)"(\s*\+)?/g,
]

describe('links of notices', () => {
  const links = [...new Set(goSources().flatMap((source) => FORMS.flatMap((form) => [...source.matchAll(form)].map((found) => (found[2] ? `${found[1]}an-id` : found[1])))))]

  it('finds the links the server sends', () => {
    for (const known of ['/posts/an-id', '/queue', '/automations/an-id', '/social-accounts/an-id', '/integrations', '/drafts']) expect(links).toContain(known)
  })

  it('all lead to a page of the web app', () => {
    const routes = pages(APP)
    expect(links.filter((link) => !routes.some((route) => route.test(link)))).toEqual([])
  })
})

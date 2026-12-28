import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'

const ROOT = join(__dirname, '../../..')

function goFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) return goFiles(path)
    return name.endsWith('.go') && !name.endsWith('_test.go') ? [path] : []
  })
}

export const goSource = (path: string): string => readFileSync(join(ROOT, path), 'utf8')

/** The text of every Go source under internal, without the tests. */
export function goSources(): string[] {
  return goFiles(join(ROOT, 'internal')).map((path) => readFileSync(path, 'utf8'))
}

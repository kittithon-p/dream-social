/**
 * A small ICU MessageFormat subset, so translation files stay plain JSON:
 * `{name}`, `{n, number}`, `{d, date}`, `{at, datetime}`, `{from, time}` (HH:MM), `{n, plural, =0 {…} one {…} other
 * {…}}` (`#` is the number) and `{x, select, a {…} other {…}}`. Apostrophes are ordinary characters. The server
 * implements the same subset.
 */
import { DATE_TIME_STYLES } from './date-styles'

export type MessageNode =
  | string
  | { arg: string; type: 'value' | 'number' | 'date' | 'datetime' | 'time' }
  | { arg: string; type: 'plural' | 'select'; cases: Record<string, MessageNode[]> }
  | { type: 'pound' }

export class MessageSyntaxError extends Error {}

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/

export function parseMessage(source: string): MessageNode[] {
  let index = 0
  const readUntil = (stops: string) => {
    const start = index
    while (index < source.length && !stops.includes(source[index] as string)) index += 1
    return source.slice(start, index).trim()
  }
  const expect = (char: string) => {
    if (source[index] !== char) throw new MessageSyntaxError(`expected "${char}" at ${index} in "${source}"`)
    index += 1
  }
  const parseNodes = (depth: number, inPlural: boolean): MessageNode[] => {
    const nodes: MessageNode[] = []
    let text = ''
    const flush = () => {
      if (text) nodes.push(text)
      text = ''
    }
    while (index < source.length) {
      const char = source[index] as string
      if (char === '}') {
        if (depth === 0) throw new MessageSyntaxError(`unbalanced "}" in "${source}"`)
        break
      }
      if (char === '{') {
        flush()
        nodes.push(parseArgument(depth, inPlural))
      } else if (char === '#' && inPlural) {
        flush()
        nodes.push({ type: 'pound' })
        index += 1
      } else {
        text += char
        index += 1
      }
    }
    flush()
    return nodes
  }
  const parseArgument = (depth: number, inPlural: boolean): MessageNode => {
    expect('{')
    const arg = readUntil(',}{')
    if (!NAME.test(arg)) throw new MessageSyntaxError(`bad argument name "${arg}" in "${source}"`)
    if (source[index] === '}') {
      index += 1
      return { arg, type: 'value' }
    }
    expect(',')
    const type = readUntil(',}{')
    if (type === 'number' || type === 'date' || type === 'datetime' || type === 'time') {
      expect('}')
      return { arg, type }
    }
    if (type !== 'plural' && type !== 'select') throw new MessageSyntaxError(`unknown format "${type}" in "${source}"`)
    expect(',')
    const cases: Record<string, MessageNode[]> = {}
    for (;;) {
      const key = readUntil('{}')
      if (source[index] === '}') break
      if (!key) throw new MessageSyntaxError(`missing case name in "${source}"`)
      expect('{')
      cases[key] = parseNodes(depth + 1, type === 'plural' || inPlural)
      expect('}')
    }
    index += 1
    if (!cases.other) throw new MessageSyntaxError(`"${arg}" needs an "other" case in "${source}"`)
    return { arg, type, cases }
  }
  return parseNodes(0, false)
}

/** Server parameters may be anything; non-scalars are shown with String(). */
export type MessageValues = Record<string, unknown>

const cache = new Map<string, MessageNode[]>()

function parsed(source: string): MessageNode[] {
  let nodes = cache.get(source)
  if (!nodes) {
    try {
      nodes = parseMessage(source)
    } catch {
      nodes = [source] // A broken translation is shown as written rather than crashing the page.
    }
    cache.set(source, nodes)
  }
  return nodes
}

/** Formats `source` for the Intl locale `intl`. Unknown arguments are left as `{name}`. */
export function formatMessage(source: string, values: MessageValues, intl: string, timeZone?: string): string {
  const number = (value: number) => new Intl.NumberFormat(intl).format(value)
  const render = (nodes: MessageNode[], pound: number | null): string =>
    nodes
      .map((node) => {
        if (typeof node === 'string') return node
        if (node.type === 'pound') return pound === null ? '#' : number(pound)
        const value = values[node.arg]
        if (value === undefined || value === null) return `{${node.arg}}`
        if (node.type === 'value') return String(value)
        if (node.type === 'number') return number(Number(value))
        if (node.type === 'date' || node.type === 'datetime' || node.type === 'time') {
          const clock = node.type === 'time' && /^\d{2}:\d{2}$/.test(String(value))
          const date = new Date(clock ? `2026-01-01T${String(value)}:00Z` : String(value))
          if (Number.isNaN(date.getTime())) return String(value)
          // A plain date is a calendar day and HH:MM a wall-clock time, not instants: never shift them into another zone.
          const zone = clock || /^\d{4}-\d{2}-\d{2}$/.test(String(value)) ? 'UTC' : timeZone
          return new Intl.DateTimeFormat(intl, { ...DATE_TIME_STYLES[node.type], timeZone: zone }).format(date)
        }
        if (!('cases' in node)) return String(value)
        if (node.type === 'select') return render(node.cases[String(value)] ?? node.cases.other ?? [], pound)
        const count = Number(value)
        const chosen = node.cases[`=${count}`] ?? node.cases[new Intl.PluralRules(intl).select(count)] ?? node.cases.other ?? []
        return render(chosen, count)
      })
      .join('')
  return render(parsed(source), null)
}

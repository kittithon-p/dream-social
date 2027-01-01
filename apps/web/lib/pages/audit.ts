import type { Dictionary } from '@/lib/i18n'

/** Human label of an action code, or null when this build does not know it (show the code). */
export function actionLabel(action: string, labels: Dictionary['audit']): string | null {
  const table = labels as Record<string, string>
  if (Object.hasOwn(table, action)) return table[action] ?? null
  // One entry per MCP tool would have to follow the server; the tool's name says enough.
  const tool = /^mcp\.([a-z0-9_]+)(\.dry_run)?$/.exec(action)
  const template = tool ? table[tool[2] ? 'mcp.tool_dry_run' : 'mcp.tool'] : undefined
  return tool && template ? template.replace('{tool}', tool[1]!) : null
}

const NAME_KEYS = ['name', 'title', 'filename', 'client_name', 'email'] as const

/** The object's name as recorded with the event, when the API gives one. */
export function targetName(metadata: Record<string, unknown>): string | null {
  for (const key of NAME_KEYS) {
    const value = metadata[key]
    if (typeof value === 'string' && value.trim()) return value
  }
  return null
}

/** The action filter of the activity page as it is asked of the API. */
export function sanitizePrefix(value: string): string {
  return value.trim().slice(0, 64)
}

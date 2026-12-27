/** The address an assistant connects to, from the public metadata document of the MCP server. */
export function mcpAddress(document: unknown): string | null {
  const resource = typeof document === 'object' && document !== null ? (document as { resource?: unknown }).resource : undefined
  if (typeof resource !== 'string') return null
  try {
    return ['https:', 'http:'].includes(new URL(resource).protocol) ? resource : null
  } catch {
    return null
  }
}

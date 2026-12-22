/** Notification links are only followed inside the app: a single leading slash, no scheme or host. */
export function internalPath(value: string | null | undefined): string | null {
  if (!value || !value.startsWith('/') || value.startsWith('//') || value.includes('\\')) return null
  return value
}

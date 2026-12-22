import { AUTHORIZE_PARAM_KEYS, type AuthorizeParams, type ConsentWorkspace } from '@/lib/api/oauth'
import { hasForbiddenCharacters } from '@/lib/safe-path'

export function authorizeParams(search: { get: (key: string) => string | null }): AuthorizeParams {
  const params: AuthorizeParams = {}
  for (const key of AUTHORIZE_PARAM_KEYS) {
    const value = search.get(key)
    if (value !== null) params[key] = value
  }
  return params
}

/** Only what the server pre-selects; high-impact scopes are never ticked for the user. */
export function initialScopes(workspace: ConsentWorkspace): string[] {
  return workspace.scopes.filter((option) => option.allowed && option.default_selected && !option.high_impact).map((option) => option.scope)
}

const BLOCKED_SCHEMES = new Set(['javascript:', 'data:', 'vbscript:', 'file:', 'blob:'])

/** The API only returns registered redirect URIs (native apps use custom schemes); still refuse script-like ones. */
export function isSafeRedirect(value: string): boolean {
  if (hasForbiddenCharacters(value)) return false
  try {
    return !BLOCKED_SCHEMES.has(new URL(value).protocol)
  } catch {
    return false
  }
}

/** Where the browser is going after the decision, for the user to check. */
export function redirectDestination(uri: string): string {
  try {
    const url = new URL(uri)
    return url.host ? `${url.protocol}//${url.host}` : url.protocol
  } catch {
    return uri
  }
}

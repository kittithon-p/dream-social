import { z } from 'zod'

/**
 * What the person chose and expects to find again when a page opens: the workspace, the brand filter and the width of the
 * menu. They are cookies so that the server draws the page with them; nothing here is secret or trusted.
 */
export const ALL_BRANDS = 'all' as const
export type BrandSelection = typeof ALL_BRANDS | string

export const WORKSPACE_COOKIE = 'ds_workspace'
export const SIDEBAR_COOKIE = 'ds_sidebar'

export interface Choices {
  workspaceId: string | null
  brandId: BrandSelection
  sidebarCollapsed: boolean
}

export const NO_CHOICES: Choices = { workspaceId: null, brandId: ALL_BRANDS, sidebarCollapsed: false }

// A cookie is whatever the browser sends: anything that is not shaped like an id is ignored.
const id = z.string().regex(/^[A-Za-z0-9_-]{1,64}$/)

/** Without a workspace the brand stands alone: somebody who never chose a workspace is in the first one. */
export function encodeWorkspaceChoice(workspaceId: string | null, brandId: BrandSelection): string {
  return `${workspaceId ?? ''}:${brandId}`
}

export function parseWorkspaceChoice(value: string | undefined): Pick<Choices, 'workspaceId' | 'brandId'> {
  const [workspaceId, brandId] = (value ?? '').split(':')
  if (workspaceId && !id.safeParse(workspaceId).success) return { workspaceId: null, brandId: ALL_BRANDS }
  return { workspaceId: workspaceId || null, brandId: id.safeParse(brandId).data ?? ALL_BRANDS }
}

export function parseChoices(read: (name: string) => string | undefined): Choices {
  return { ...parseWorkspaceChoice(read(WORKSPACE_COOKIE)), sidebarCollapsed: read(SIDEBAR_COOKIE) === '1' }
}

/** Picks a valid workspace id: the stored one if the user still belongs to it, else the first. */
export function resolveWorkspaceId(stored: string | null, available: readonly { id: string }[]): string | null {
  if (stored && available.some((workspace) => workspace.id === stored)) return stored
  return available[0]?.id ?? null
}

/** Picks a valid brand selection: falls back to 'all' when the stored brand is not visible. */
export function resolveBrandSelection(stored: BrandSelection, available: readonly { id: string }[]): BrandSelection {
  if (stored === ALL_BRANDS) return ALL_BRANDS
  return available.some((brand) => brand.id === stored) ? stored : ALL_BRANDS
}

export function readCookie(name: string): string | undefined {
  if (typeof document === 'undefined') return undefined
  const pair = document.cookie.split('; ').find((part) => part.startsWith(`${name}=`))
  return pair?.slice(name.length + 1)
}

export function writeCookie(name: string, value: string): void {
  if (typeof document === 'undefined') return
  const secure = window.location.protocol === 'https:' ? '; Secure' : ''
  document.cookie = `${name}=${value}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`
}

export function removeCookie(name: string): void {
  if (typeof document === 'undefined') return
  document.cookie = `${name}=; Path=/; Max-Age=0; SameSite=Lax`
}

/** What an earlier version kept in the browser's own storage; read once and moved into the cookie. */
export function takeOverStored<T extends object>(key: string): Partial<T> | null {
  try {
    const text = window.localStorage.getItem(key)
    if (text === null) return null
    window.localStorage.removeItem(key)
    const stored = JSON.parse(text) as { state?: Partial<T> }
    return stored.state ?? null
  } catch {
    return null
  }
}

/**
 * Hands text to a new composer without putting it in the URL: a crafted link must not be able to create a draft
 * (autosave saves whatever the composer holds).
 */
const KEY = 'ds_composer_prefill'

export interface ComposerPrefill {
  caption: string
  linkUrl: string
  brandId: string
  /** Must belong to the brand. */
  campaignId?: string
}

export function storePrefill(value: ComposerPrefill): void {
  sessionStorage.setItem(KEY, JSON.stringify(value))
}

export function readPrefill(): ComposerPrefill | null {
  if (typeof sessionStorage === 'undefined') return null
  try {
    const value = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as Partial<ComposerPrefill> | null
    if (!value || typeof value.caption !== 'string' || typeof value.linkUrl !== 'string' || typeof value.brandId !== 'string') return null
    return { caption: value.caption, linkUrl: value.linkUrl, brandId: value.brandId, campaignId: typeof value.campaignId === 'string' ? value.campaignId : '' }
  } catch {
    return null
  }
}

export function clearPrefill(): void {
  sessionStorage.removeItem(KEY)
}

/** The name and look of this installation (white label). The API is the source; an unreachable API means "as shipped". */
export interface Branding {
  name: string
  color?: string
  color_foreground?: string
  logo_url?: string
  icon_url?: string
  terms_url?: string
  privacy_url?: string
  /** Decorative pictures; the operator can switch them off. */
  illustrations: boolean
  license_name: string
  license_url: string
  source_url: string
}

export const DEFAULT_BRANDING: Branding = {
  name: 'Dream Social',
  illustrations: true,
  license_name: 'PolyForm Shield 1.0.0',
  license_url: 'https://polyformproject.org/licenses/shield/1.0.0',
  source_url: 'https://github.com/kittithon-p/dream-social',
}

const HEX = /^#[0-9A-F]{6}$/

/** Style rules that put the operator's colour in place of the theme's; only checked #RRGGBB values are written. */
export function brandStyle(branding: Branding): string {
  const { color, color_foreground: foreground } = branding
  if (!color || !foreground || !HEX.test(color) || !HEX.test(foreground)) return ''
  // On the dark background the colour is mixed with white, as the default theme lightens its own, with dark text on it.
  const light = `color-mix(in oklab, ${color} 65%, white)`
  return `:root { --primary: ${color}; --primary-foreground: ${foreground}; --ring: ${color}; } .dark { --primary: ${light}; --primary-foreground: #13172A; --ring: ${light}; }`
}

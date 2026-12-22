/** Brands can share a colour; these helpers give views a second, textual way to tell them apart. */
interface ColoredBrand {
  id: string
  name: string
  color: string
}

/** "SunnyBooks" → "SNB", "Green4Living" → "G4L", "สุขภาพดี" → its first three characters. */
export function brandShortName(name: string): string {
  const marks = name.match(/\p{Lu}|\p{N}|(?<=^|[\s_-])\p{Ll}/gu) ?? []
  if (marks.length >= 2) return marks.slice(0, 4).join('').toUpperCase()
  return Array.from(new Intl.Segmenter('th', { granularity: 'grapheme' }).segment(name.trim()), (part) => part.segment)
    .slice(0, 3)
    .join('')
}

const sameColor = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

/** Short names of the brands whose colour another brand in the same list also uses. */
export function ambiguousBrandNames(brands: readonly ColoredBrand[]): Map<string, string> {
  return new Map(
    brands
      .filter((brand) => brands.some((other) => other.id !== brand.id && sameColor(other.color, brand.color)))
      .map((brand) => [brand.id, brandShortName(brand.name)]),
  )
}

/** Other brands already using `color`. */
export function brandsUsingColor<T extends ColoredBrand>(brands: readonly T[], color: string, ownId?: string): T[] {
  return brands.filter((brand) => brand.id !== ownId && sameColor(brand.color, color))
}

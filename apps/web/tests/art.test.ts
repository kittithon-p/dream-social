import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { describe, expect, it } from 'vitest'

import { ART_NAMES } from '@/components/common/illustration'

const folder = join(process.cwd(), 'public/art')
/** Width and height from the header of a PNG file; null when the file is something else. */
const size = (file: string) => {
  const bytes = readFileSync(file)
  return bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])) ? [bytes.readUInt32BE(16), bytes.readUInt32BE(20)] : null
}

describe('pictures', () => {
  it('has a real PNG file of the reserved size for every name, and no other file', () => {
    expect(readdirSync(folder).sort()).toEqual([...ART_NAMES, 'auth', 'logo'].map((name) => `${name}.png`).sort())
    for (const name of ART_NAMES) expect(size(join(folder, `${name}.png`)), name).toEqual([1200, 675])
    expect(size(join(folder, 'auth.png'))).toEqual([1024, 1536])
    expect(size(join(folder, 'logo.png'))).toEqual([256, 256])
    expect(size(join(process.cwd(), 'app/icon.png'))).toEqual([192, 192])
  })
})

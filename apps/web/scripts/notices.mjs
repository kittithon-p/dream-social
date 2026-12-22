// Writes THIRD_PARTY_NOTICES for what the web image ships: the production npm packages (they end up in the server or in
// the browser bundles), the fonts next/font downloads and serves, and sharp's libvips. Fails on a licence that is not
// allowed. Run by the image build; "make notices" runs it locally.
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

// Permissive licences, plus CC-BY for data (attribution is what these notices give).
const ALLOWED = new Set(['MIT', 'Apache-2.0', 'BSD-2-Clause', 'BSD-3-Clause', 'ISC', '0BSD', 'CC-BY-4.0'])
// The one exception: libvips is LGPL and stays a separate shared library that can be replaced (see below).
const LGPL_PACKAGES = /^@img\/sharp(-|$)/

function allowedExpression(name, expression) {
  const ok = (id) => ALLOWED.has(id) || (id.startsWith('LGPL-') && LGPL_PACKAGES.test(name))
  // "A OR B" lets us choose; "A AND B" needs both.
  return expression.replace(/[()]/g, '').split(' OR ').some((choice) => choice.split(' AND ').every((id) => ok(id.trim())))
}

export function productionPackages(lock) {
  return Object.entries(lock.packages)
    .filter(([path, p]) => path && !p.dev && !p.link)
    .map(([path, p]) => ({ path, name: path.split('node_modules/').pop(), version: p.version, licence: p.license ?? '' }))
    .sort((a, b) => a.name.localeCompare(b.name) || a.path.localeCompare(b.path))
}

export function problems(packages) {
  return packages
    .filter((p) => !p.licence || !allowedExpression(p.name, p.licence))
    .map((p) => `${p.name}@${p.version}: ${p.licence || 'no licence stated'}`)
}

function texts(dir) {
  if (!existsSync(dir)) return []
  return readdirSync(dir)
    .filter((f) => /^(licen[sc]e|copying|notice)/i.test(f))
    .sort()
    .map((f) => `--- ${f} ---\n\n${readFileSync(join(dir, f), 'utf8').trim()}\n`)
}

function packageDirs(base) {
  return readdirSync(base, { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .flatMap((e) => (e.name.startsWith('@') ? packageDirs(join(base, e.name)) : [join(base, e.name)]))
    .sort()
}

const LIBVIPS = `libvips (LGPL-3.0-or-later)

Image resizing in the web server uses libvips through the npm package sharp. The library is shipped unmodified as a
separate shared object in node_modules/@img/sharp-libvips-<platform>/lib. You may replace it: build or obtain a
compatible libvips (https://github.com/libvips/libvips) and put it in that place, for example by building an image
FROM this one that copies your library over it, or build the image with another version of the @img/sharp-libvips-*
package. Its source and build scripts: https://github.com/lovell/sharp-libvips (the version is that of the package).
The LGPL text: https://www.gnu.org/licenses/lgpl-3.0.html and https://www.gnu.org/licenses/gpl-3.0.html
`

export function notices(lock) {
  const rule = '='.repeat(78)
  const out = [
    'Third-party notices for the web application of Dream Social.\nEach component below is under its own licence; none of it is under the licence of Dream Social.\n',
    `${rule}\n${LIBVIPS}`,
  ]
  for (const p of productionPackages(lock)) {
    const found = texts(join(root, p.path))
    out.push(`${rule}\n${p.name} ${p.version} (${p.licence})\n${rule}\n${found.join('\n')}`)
  }
  // Next.js carries copies of other packages inside its own; their licence files travel with it.
  const vendored = join(root, 'node_modules/next/dist/compiled')
  if (existsSync(vendored)) {
    for (const dir of packageDirs(vendored)) {
      const found = texts(dir)
      if (found.length > 0) out.push(`${rule}\nvendored in next: ${relative(vendored, dir)}\n${rule}\n${found.join('\n')}`)
    }
  }
  const fonts = join(root, 'licenses/fonts')
  for (const f of readdirSync(fonts).sort()) {
    out.push(`${rule}\nFont: ${f.replace('-OFL.txt', '')} (SIL Open Font License 1.1)\n${rule}\n${readFileSync(join(fonts, f), 'utf8')}`)
  }
  return out.join('\n')
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const lock = JSON.parse(readFileSync(join(root, 'package-lock.json'), 'utf8'))
  const bad = problems(productionPackages(lock))
  if (bad.length > 0) {
    console.error('licences: these dependencies may not be shipped as they are:\n  ' + bad.join('\n  '))
    process.exit(1)
  }
  writeFileSync(process.argv[2] ?? join(root, 'THIRD_PARTY_NOTICES'), notices(lock))
}

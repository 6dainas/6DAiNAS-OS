import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const uiRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const repoRoot = path.resolve(uiRoot, '../..')
const publicDir = path.join(uiRoot, 'public')
const version = '0c12629b85f9'

const read = file => readFile(path.join(publicDir, file))

const sourceSvg = await readFile(path.join(repoRoot, 'docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'))
const faviconSvg = await read('favicon.svg')
assert.deepEqual(faviconSvg, sourceSvg, 'favicon.svg must exactly match the approved square 6DAiNAS logo')

const svgText = faviconSvg.toString('utf8', 0, 512)
const viewBox = svgText.match(/viewBox="([^"]+)"/)?.[1]?.split(/\s+/).map(Number)
assert.equal(viewBox?.length, 4, 'favicon.svg must declare a four-value viewBox')
const [, , svgWidth, svgHeight] = viewBox
assert.ok(Math.abs(svgWidth / svgHeight - 1) < 0.02, `favicon.svg must be square, got ${svgWidth}x${svgHeight}`)

const pngSizes = new Map([
  ['img/icon/favicon-16x16.png', [16, 16]],
  ['img/icon/favicon-32x32.png', [32, 32]],
  ['img/icon/apple-touch-icon.png', [180, 180]],
  ['img/icon/android-chrome-192x192.png', [192, 192]],
  ['img/icon/android-chrome-512x512.png', [512, 512]],
  ['img/icon/mstile-150x150.png', [150, 150]],
])

for (const [file, expected] of pngSizes) {
  const png = await read(file)
  assert.equal(png.toString('hex', 0, 8), '89504e470d0a1a0a', `${file} must be a PNG`)
  assert.deepEqual([png.readUInt32BE(16), png.readUInt32BE(20)], expected, `${file} dimensions are incorrect`)
  assert.equal(png[25], 6, `${file} must be RGBA so circular corners remain transparent`)
}

const ico = await read('favicon.ico')
assert.equal(ico.readUInt16LE(0), 0, 'favicon.ico has an invalid reserved field')
assert.equal(ico.readUInt16LE(2), 1, 'favicon.ico is not an icon resource')
assert.ok(ico.readUInt16LE(4) >= 6, 'favicon.ico must contain at least six resolutions')

const html = (await read('index.html')).toString()
for (const asset of ['favicon.svg', 'favicon-32x32.png', 'favicon-16x16.png', 'favicon.ico', 'apple-touch-icon.png', 'site.webmanifest']) {
  assert.match(html, new RegExp(`${asset.replace('.', '\\.')}(?:\\?v=)${version}`), `${asset} must use the current cache-busting version`)
}

const manifest = JSON.parse((await read('site.webmanifest')).toString())
assert.equal(manifest.theme_color, '#0878c9')
assert.deepEqual(manifest.icons.map(icon => icon.sizes), ['192x192', '512x512'])

console.log(`Favicon assets valid (version ${version})`)

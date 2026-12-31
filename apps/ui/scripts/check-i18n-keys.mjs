// Fails when the UI asks for a translation key that en_US.json lacks (#48).
// en_US is the fallback for every other language, so a key missing there is
// untranslated for everyone and nobody is told that it needs translating.
// Only literal keys are checked: $t('...'), $t("...") and $t(`...`) without ${}.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const KEY = /\$t\(\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"|`((?:[^`\\$]|\\.)*)`)\s*[,)]/g

export function keysIn(source) {
  return [...source.matchAll(KEY)].map(m => (m[1] ?? m[2] ?? m[3]).replace(/\\(.)/g, '$1'))
}

function sourceFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory())
      return sourceFiles(path)
    return /\.(?:vue|js)$/.test(entry.name) && !/\.spec\.js$/.test(entry.name) ? [path] : []
  })
}

// vue-i18n reads "a.b" as a path into nested messages, and falls back to the
// flat key, so a flat entry is enough.
export function missingKeys(messages) {
  const missing = new Map()
  for (const file of sourceFiles(join(root, 'src'))) {
    for (const key of keysIn(readFileSync(file, 'utf8'))) {
      if (!(key in messages) && !missing.has(key))
        missing.set(key, relative(root, file))
    }
  }
  return missing
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const missing = missingKeys(JSON.parse(readFileSync(join(root, 'src/assets/lang/en_US.json'), 'utf8')))
  for (const [key, file] of missing)
    console.error(`missing from en_US.json: ${JSON.stringify(key)} (${file})`)
  if (missing.size)
    process.exit(1)
  console.log('Every translation key used in the UI is in en_US.json.')
}

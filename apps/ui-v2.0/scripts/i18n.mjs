// The texts of UI 2.0. English is the key (src/i18n/index.ts), and en_us.json
// lists every text there is, so a translator knows what to translate.
//   node scripts/i18n.mjs          reports what is wrong; the unit tests run the same check
//   node scripts/i18n.mjs --write  adds new texts to en_us.json and drops the unused from every language
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'vue/compiler-sfc'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const messagesDir = join(root, 'src/i18n/messages')
const CALL = /(?<![\w.$])t\(\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"|`((?:[^`\\$]|\\.)*)`)/g
const SHOWN = new Set(['aria-label', 'aria-description', 'placeholder', 'title', 'alt', 'label', 'data-label', 'about'])
// Names, units and commands read the same in every language.
const SAME = new Set([
  '6DAiNAS', '6DAiNAS-OS', '6D AI', '6D AI Copilot', 'UI 2.0', 'GeoIP', 'Suricata', 'Suricata IDS', 'Fail2Ban', 'SMB', 'USB', 'CPU', 'RAM', 'NAS',
  'GB', 'KB', 'MB', 'px', 'SSH', 'Docker', 'RAID', 'DNS', 'TCP', 'UDP', 'Haiku', 'Sonnet', 'Opus',
])

const unescape = (text) => text.replace(/\\(.)/gs, (_, char) => (char === 'n' ? '\n' : char))
const entities = (text) => text.replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&')

function sourceFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return entry.name === 'i18n' ? [] : sourceFiles(path)
    return /\.(?:vue|ts)$/.test(entry.name) && !/\.(?:spec|fixture)\.ts$/.test(entry.name) ? [path] : []
  })
}

/** Text written in a template without t(): it could not be translated. */
function bareText(source) {
  const found = []
  const visible = (text) => /[A-Za-z]{2,}/.test(text) && !SAME.has(text) ? found.push(text) : 0
  const visit = (node) => {
    if (node.type === 2) visible(node.content.trim())
    if (node.type !== 1 && node.type !== 0) return
    for (const prop of node.props ?? []) {
      // A sample of a file, such as the Compose placeholder, has more than one line.
      if (prop.type === 6 && SHOWN.has(prop.name) && prop.value && !prop.value.content.includes('\n')) visible(prop.value.content)
    }
    if (!['code', 'pre', 'kbd'].includes(node.tag)) node.children.forEach(visit)
  }
  const template = parse(source).descriptor.template
  if (template?.ast) visit(template.ast)
  return found
}

function collect() {
  const used = new Map()
  const bare = []
  for (const file of sourceFiles(join(root, 'src'))) {
    const source = readFileSync(file, 'utf8')
    const name = relative(root, file)
    for (const match of source.matchAll(CALL)) {
      const text = match[3] !== undefined ? entities(unescape(match[3])) : unescape(match[1] ?? match[2])
      if (!used.has(text)) used.set(text, name)
    }
    if (file.endsWith('.vue')) bare.push(...bareText(source).map((text) => `${name}: ${JSON.stringify(text)}`))
  }
  return { used, bare }
}

const readMessages = (file) => JSON.parse(readFileSync(join(messagesDir, file), 'utf8'))
const placeholders = (text) => [...new Set(text.match(/\{\w+\}/g) ?? [])].sort().join(' ')

export function problems() {
  const { used, bare } = collect()
  const english = readMessages('en_us.json')
  const list = bare.map((entry) => `not translatable, wrap it in t(): ${entry}`)
  for (const [text, file] of used) if (!(text in english)) list.push(`missing from en_us.json: ${JSON.stringify(text)} (${file})`)
  for (const text of Object.keys(english)) if (!used.has(text)) list.push(`no longer used: ${JSON.stringify(text)} (en_us.json)`)
  for (const file of readdirSync(messagesDir)) {
    for (const [text, translation] of Object.entries(readMessages(file))) {
      if (!(text in english)) list.push(`not in en_us.json: ${JSON.stringify(text)} (${file})`)
      else if (placeholders(text) !== placeholders(translation)) list.push(`other placeholders than the English text: ${JSON.stringify(translation)} (${file})`)
    }
  }
  return list
}

function write() {
  const texts = [...collect().used.keys()].sort()
  const save = (file, messages) => writeFileSync(join(messagesDir, file), `${JSON.stringify(messages, null, 2)}\n`)
  for (const file of readdirSync(messagesDir)) {
    if (file === 'en_us.json') continue
    const old = readMessages(file)
    save(file, Object.fromEntries(texts.filter((text) => old[text]).map((text) => [text, old[text]])))
  }
  save('en_us.json', Object.fromEntries(texts.map((text) => [text, text])))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  if (process.argv.includes('--write')) write()
  const list = problems()
  list.forEach((problem) => console.error(problem))
  if (list.length) {
    console.error(`${list.length} problems. New or removed texts: node scripts/i18n.mjs --write`)
    process.exit(1)
  }
  console.log('Every text is translatable and listed in en_us.json.')
}

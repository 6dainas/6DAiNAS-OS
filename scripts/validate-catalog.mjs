#!/usr/bin/env node

import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { accessProblems, imageProblems } from './lib/catalog-policy.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
// The UI workspace owns js-yaml; resolving from its package works both with
// pnpm's isolated linker and when this script is run from the repository root.
const require = createRequire(path.join(root, 'apps/ui/package.json'))
const yaml = require('js-yaml')
const dataCatalog = path.join(root, 'data/app-store-catalog')
const embeddedCatalog = path.join(root, 'services/app-store-api')
const composeNames = new Set(['docker-compose.yml', 'docker-compose.yaml'])
const failures = []
// Apps that may ask for more access than a normal container, each with a reason (#38).
const approvals = JSON.parse(fs.readFileSync(path.join(root, 'scripts/catalog-approvals.json'), 'utf8'))

function listComposeFiles(directory) {
  const appsDirectory = path.join(directory, 'Apps')
  return fs.readdirSync(appsDirectory, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .flatMap((entry) => {
      const appDirectory = path.join(appsDirectory, entry.name)
      return fs.readdirSync(appDirectory)
        .filter((name) => composeNames.has(name))
        .map((name) => path.join(appDirectory, name))
    })
    .sort()
}

function relativeCatalogPath(file, catalog) {
  return path.relative(catalog, file)
}

function readYaml(file) {
  try {
    return yaml.load(fs.readFileSync(file, 'utf8'))
  } catch (error) {
    failures.push(`${file}: invalid YAML (${error.message.split('\n')[0]})`)
    return null
  }
}

// Literal credentials (#15). A catalog value that is a password, secret,
// token or key is the same on every install that uses the app, so it is a
// known credential. Such values must come from ${AppSecret_<name>}, which
// app-management fills with a value generated for each NAS, or from another
// variable the user sets. Names are matched on the environment key; keys that
// only configure how a secret is handled (file paths, lengths, flags, user
// names) are not secrets themselves.
const secretKey = /(PASS(WORD|WD)?|PASSPHRASE|SECRET|TOKEN|API_?KEY|ACCESS_?KEY|PRIVATE_?KEY|MASTER_?KEY|AES_?KEY|ENCRYPTION_?KEY|SIGNING_?KEY|CREDS_?(KEY|IV)|SALT|PEPPER|CREDENTIAL)/i
const notSecretKey = /(_FILE|_PATH|_DIR|_URL|_URI|_HOST|_PORT|_LENGTH|_ENABLED|_ENABLE|_EXPIRE[DS]?|_EXPIRY|_TTL|_USERS?|_USERNAME|_NAME|_ID|_TYPE|_MODE|_HASH)$/i
const safeLiteral = /^(|true|false|yes|no|on|off|none|null|disabled|enabled|[0-9]+|""|'')$/i
// The only accepted spellings of a generated secret (app-management derives
// nothing for anything else, which would leave the value empty).
const appSecretReference = /\$\{?AppSecret[A-Za-z0-9_]*\}?/g
const appSecretValid = /^\$\{AppSecret(Hex32|Hex64)?_[A-Za-z0-9_]{1,64}\}$/
// Reviewed literals that are not credentials of the NAS, keyed by
// "<App>/<service>.environment.<KEY>".
const credentialExceptions = new Map([
  // Placeholders for the user's own third-party account keys.
  ['DuckDNS/duckdns.environment.TOKEN', 'placeholder for the user\'s DuckDNS account token'],
  ['LibreChat/librechat-api.environment.ASSISTANTS_API_KEY', '"user_provided": LibreChat asks each user for their key'],
  ['LibreChat/librechat-api.environment.OPENAI_API_KEY', '"user_provided": LibreChat asks each user for their key'],
  ['LibreChat/librechat-api.environment.ANTHROPIC_API_KEY', '"user_provided": LibreChat asks each user for their key'],
])
// Apps whose backend passwords are compiled into the app image's defaults, so
// the compose file cannot change them without an image change. Their backend
// ports are published on 127.0.0.1 only. Keep this list short.
const credentialExceptionApps = new Map([
  ['RagFlow', 'icewhaletech/ragflow reads its MySQL/Redis/MinIO/Elasticsearch/OpenSearch passwords from built-in defaults'],
])

function environmentEntries(service) {
  const env = service?.environment
  if (!env) return []
  if (Array.isArray(env)) {
    return env.map((item) => {
      const text = String(item)
      const eq = text.indexOf('=')
      return eq === -1 ? [text, null] : [text.slice(0, eq), text.slice(eq + 1)]
    })
  }
  return Object.entries(env).map(([key, value]) => [key, value === null || value === undefined ? null : String(value)])
}

function literalSecrets(app, manifest) {
  const found = []
  if (credentialExceptionApps.has(app)) return found
  for (const [serviceName, service] of Object.entries(manifest.services ?? {})) {
    for (const [key, value] of environmentEntries(service)) {
      if (value === null || !secretKey.test(key) || notSecretKey.test(key)) continue
      if (value.includes('$') || safeLiteral.test(value.trim())) continue
      const where = `${serviceName}.environment.${key}`
      if (credentialExceptions.has(`${app}/${where}`)) continue
      found.push(where)
    }
  }
  return found
}

function credentialProblems(app, text, manifest) {
  const problems = literalSecrets(app, manifest).map(
    (where) => `literal credential in ${where}; use \${AppSecret_<name>} (generated per install) instead`)
  if (/\$\{?DefaultPassword\b/.test(text)) {
    problems.push('uses $DefaultPassword, which is "casaos" everywhere; use ${AppSecret_<name>} instead')
  }
  for (const reference of text.match(appSecretReference) ?? []) {
    if (!appSecretValid.test(reference)) {
      problems.push(`malformed app secret ${reference}; write \${AppSecret_<name>}, \${AppSecretHex32_<name>} or \${AppSecretHex64_<name>}`)
    }
  }
  return problems
}

function validateCatalog(catalog, categories) {
  const names = new Map()
  const files = listComposeFiles(catalog)

  for (const file of files) {
    const manifest = readYaml(file)
    if (!manifest) continue

    const label = relativeCatalogPath(file, catalog)
    if (!manifest.name) failures.push(`${label}: missing top-level name`)
    if (!manifest.services || typeof manifest.services !== 'object' || Object.keys(manifest.services).length === 0) {
      failures.push(`${label}: missing services`)
    }

    const metadata = manifest['x-casaos']
    if (!metadata || typeof metadata !== 'object') {
      failures.push(`${label}: missing x-casaos metadata`)
      continue
    }
    if (!metadata.main) failures.push(`${label}: missing x-casaos.main`)
    if (!metadata.category || !categories.has(metadata.category)) {
      failures.push(`${label}: unknown x-casaos.category ${JSON.stringify(metadata.category)}`)
    }
    if (metadata.main && manifest.services && !Object.hasOwn(manifest.services, metadata.main)) {
      failures.push(`${label}: x-casaos.main ${metadata.main} is not a service`)
    }

    const app = path.basename(path.dirname(file))
    for (const problem of credentialProblems(app, fs.readFileSync(file, 'utf8'), manifest)) {
      failures.push(`${label}: ${problem}`)
    }
    for (const problem of [...accessProblems(app, manifest, approvals), ...imageProblems(manifest)]) {
      failures.push(`${label}: ${problem}`)
    }

    if (manifest.name) {
      const duplicates = names.get(manifest.name) ?? []
      duplicates.push(label)
      names.set(manifest.name, duplicates)
    }
  }

  for (const [name, occurrences] of names) {
    if (occurrences.length > 1) failures.push(`duplicate app name ${name}: ${occurrences.join(', ')}`)
  }

  return files
}

const categories = new Set(JSON.parse(fs.readFileSync(path.join(dataCatalog, 'category-list.json'), 'utf8')).map(({ name }) => name))
const dataFiles = validateCatalog(dataCatalog, categories)
const embeddedFiles = validateCatalog(embeddedCatalog, categories)
const dataByRelativePath = new Map(dataFiles.map((file) => [relativeCatalogPath(file, dataCatalog), file]))
const embeddedByRelativePath = new Map(embeddedFiles.map((file) => [relativeCatalogPath(file, embeddedCatalog), file]))

for (const [relativePath, dataFile] of dataByRelativePath) {
  const embeddedFile = embeddedByRelativePath.get(relativePath)
  if (!embeddedFile) {
    failures.push(`embedded catalog missing ${relativePath}`)
  } else if (!fs.readFileSync(dataFile).equals(fs.readFileSync(embeddedFile))) {
    failures.push(`catalog copies differ: ${relativePath}`)
  }
}
const catalogApps = new Set(dataFiles.map((file) => path.basename(path.dirname(file))))
for (const app of Object.keys(approvals)) {
  if (!catalogApps.has(app)) failures.push(`scripts/catalog-approvals.json: ${app} is not in the catalog`)
}
for (const relativePath of embeddedByRelativePath.keys()) {
  if (!dataByRelativePath.has(relativePath)) failures.push(`data catalog missing ${relativePath}`)
}

if (failures.length > 0) {
  console.error(failures.join('\n'))
  process.exit(1)
}

console.log(`Catalog valid: ${dataFiles.length} synchronized app manifests and ${categories.size} categories.`)

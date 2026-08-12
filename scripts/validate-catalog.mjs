#!/usr/bin/env node

import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
// The UI workspace owns js-yaml; resolving from its package works both with
// pnpm's isolated linker and when this script is run from the repository root.
const require = createRequire(path.join(root, 'apps/ui/package.json'))
const yaml = require('js-yaml')
const dataCatalog = path.join(root, 'data/app-store-catalog')
const embeddedCatalog = path.join(root, 'services/app-store-api')
const composeNames = new Set(['docker-compose.yml', 'docker-compose.yaml'])
const failures = []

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
for (const relativePath of embeddedByRelativePath.keys()) {
  if (!dataByRelativePath.has(relativePath)) failures.push(`data catalog missing ${relativePath}`)
}

if (failures.length > 0) {
  console.error(failures.join('\n'))
  process.exit(1)
}

console.log(`Catalog valid: ${dataFiles.length} synchronized app manifests and ${categories.size} categories.`)

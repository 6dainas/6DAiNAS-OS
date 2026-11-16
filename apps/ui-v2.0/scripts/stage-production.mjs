import { cpSync, mkdirSync, rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const source = fileURLToPath(new URL('../dist', import.meta.url))
const destination = fileURLToPath(new URL('../build/sysroot/var/lib/6dainas-os/www/ui-v2', import.meta.url))

rmSync(destination, { recursive: true, force: true })
mkdirSync(destination, { recursive: true })
cpSync(source, destination, { recursive: true })

process.stdout.write(`Staged UI 2.0 at ${destination}\n`)

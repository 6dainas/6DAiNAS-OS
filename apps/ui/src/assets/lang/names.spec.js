import { readdirSync, readFileSync } from 'node:fs'
import { expect, test } from 'vitest'
import names from './names'

test('the language menu lists every language file under its own name', () => {
	const dir = new URL('.', import.meta.url)
	const files = readdirSync(dir).filter(file => file.endsWith('.json'))
	const expected = Object.fromEntries(files.map(file => [
		file.replace('.json', '').toLowerCase(),
		JSON.parse(readFileSync(new URL(file, dir), 'utf8')).lang_name,
	]))
	expect(names).toEqual(expected)
})

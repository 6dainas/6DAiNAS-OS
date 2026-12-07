#!/usr/bin/env node
// Fails if the value of any build-machine environment variable appears in the
// built UI bundle. Only NODE_ENV, BASE_URL and VUE_APP_* may reach the client.
//
// Usage: node scripts/check-bundle-env.mjs <build-output-dir>
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve, sep } from "node:path";

const outDir = resolve(process.argv[2] || "build/sysroot/var/lib/6dainas-os/www");
const MIN_VALUE_LENGTH = 8;
const allowed = (name) => name === "NODE_ENV" || name === "BASE_URL" || name.startsWith("VUE_APP_");
// Working-directory paths can legitimately appear as module ids in non-minified builds.
const ignoredNames = new Set(["PWD", "OLDPWD", "INIT_CWD", "HOME", "SHLVL", "_"]);
const cwd = process.cwd();
const isAncestorPath = (value) => value.startsWith(sep) && (cwd === value || cwd.startsWith(value + sep));

function* jsFiles(dir) {
	for (const entry of readdirSync(dir)) {
		const p = join(dir, entry);
		if (statSync(p).isDirectory()) yield* jsFiles(p);
		else if (p.endsWith(".js") || p.endsWith(".html")) yield p;
	}
}

const candidates = Object.entries(process.env).filter(
	([name, value]) => !allowed(name) && !ignoredNames.has(name) && value && value.length >= MIN_VALUE_LENGTH && !isAncestorPath(value),
);

// A leak looks like the variable serialised with its value, e.g.
// {"AWS_SECRET_ACCESS_KEY":"..."} or {AWS_SECRET_ACCESS_KEY:"..."} after
// minification. Matching name and value together avoids false alarms for
// values that legitimately appear on their own (e.g. "https://github.com").
function leaked(text, name, value) {
	const escaped = JSON.stringify(value).slice(1, -1);
	const forms = [escaped, escaped.replace(/"/g, '\\"')];
	for (const v of forms) {
		for (const sep of ['":"', ':"', "':'", '\\":\\"']) {
			const open = sep.startsWith("\\") ? '\\"' : sep.startsWith('"') ? '"' : sep.startsWith("'") ? "'" : "";
			if (text.includes(open + name + sep + v)) return true;
		}
	}
	return false;
}

const leaks = [];
let scanned = 0;
for (const file of jsFiles(outDir)) {
	scanned++;
	const text = readFileSync(file, "utf8");
	for (const [name, value] of candidates) {
		if (leaked(text, name, value)) leaks.push(`${name} -> ${file.slice(outDir.length + 1)}`);
	}
}

if (scanned === 0) {
	console.error(`check-bundle-env: no .js/.html files found in ${outDir}`);
	process.exit(2);
}
if (leaks.length) {
	console.error(`check-bundle-env: build environment values found in the bundle (names only):\n  ${leaks.join("\n  ")}`);
	process.exit(1);
}
console.log(`check-bundle-env: OK (${scanned} files scanned, ${candidates.length} environment values checked)`);

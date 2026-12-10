import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// Completes every shipped locale dictionary with the missing keys, using the
// source text as the value. Run after adding UI strings; translations can
// improve the copied value later without changing coverage.
const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const localeDir = join(root, "src/i18n/locales");
const dictionaries = readdirSync(localeDir)
  .filter((name) => name.endsWith(".json"))
  .sort()
  .map((name) => [name, JSON.parse(readFileSync(join(localeDir, name), "utf8"))]);

const files = [];
function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p);
    else if (/\.(ts|tsx)$/.test(name)) files.push(p);
  }
}
walk(join(root, "src"));

const calls = new Set();
const literalCall = /(?:^|[^\w$.])t\(\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')/gm;
for (const file of files) {
  const src = readFileSync(file, "utf8");
  for (const m of src.matchAll(literalCall)) {
    calls.add(m[1] !== undefined ? JSON.parse(`"${m[1]}"`) : m[2].replace(/\\(['\\])/g, "$1"));
  }
}

const allKeys = new Set(dictionaries.flatMap(([, dict]) => Object.keys(dict)));
for (const key of calls) allKeys.add(key);

for (const [name, dict] of dictionaries) {
  let added = 0;
  for (const key of allKeys) {
    if (Object.hasOwn(dict, key)) continue;
    dict[key] = key;
    added++;
  }
  if (added > 0) {
    const sorted = Object.fromEntries(Object.entries(dict).sort(([a], [b]) => a.localeCompare(b)));
    writeFileSync(join(localeDir, name), `${JSON.stringify(sorted, null, 2)}\n`);
    console.log(`${name}: added ${added} keys`);
  }
}

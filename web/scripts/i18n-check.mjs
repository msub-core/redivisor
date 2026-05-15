import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const localesDir = join(here, '..', 'src', 'locales');
const namespaces = ['common.json'];

function collectKeys(obj, prefix = '') {
  const keys = new Set();
  for (const [k, v] of Object.entries(obj)) {
    const path = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      for (const sub of collectKeys(v, path)) keys.add(sub);
    } else {
      keys.add(path);
    }
  }
  return keys;
}

const locales = readdirSync(localesDir, { withFileTypes: true })
  .filter((d) => d.isDirectory())
  .map((d) => d.name)
  .sort();

let failed = false;

for (const ns of namespaces) {
  const keysByLocale = new Map();
  for (const locale of locales) {
    const path = join(localesDir, locale, ns);
    const content = JSON.parse(readFileSync(path, 'utf8'));
    keysByLocale.set(locale, collectKeys(content));
  }

  const allKeys = new Set();
  for (const set of keysByLocale.values()) {
    for (const k of set) allKeys.add(k);
  }

  for (const [locale, keys] of keysByLocale) {
    const missing = [...allKeys].filter((k) => !keys.has(k)).sort();
    if (missing.length > 0) {
      failed = true;
      console.error(`[i18n-check] ${ns} :: ${locale} missing ${missing.length} key(s):`);
      for (const k of missing) console.error(`  - ${k}`);
    }
  }
}

if (failed) {
  process.exit(1);
}

console.log(`[i18n-check] OK — ${locales.join(', ')} all share the same key set`);

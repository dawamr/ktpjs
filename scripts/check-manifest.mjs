#!/usr/bin/env node
// Check models/manifest.json against the schema rules. Exit 0 iff valid.

import { readFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import process from 'node:process';
import { validateManifest } from './lib/manifest.mjs';

const ROOT = resolve(import.meta.dirname, '..');

async function main() {
  const raw = await readFile(join(ROOT, 'models', 'manifest.json'), 'utf8');
  let obj;
  try {
    obj = JSON.parse(raw);
  } catch (err) {
    console.error(`check-manifest: manifest is not valid JSON: ${err.message}`);
    process.exit(1);
  }
  const { ok, errors } = validateManifest(obj);
  if (!ok) {
    console.error(`check-manifest: invalid manifest:\n  ${errors.join('\n  ')}`);
    process.exit(1);
  }
  console.log(`check-manifest: ok (${obj.models.length} models)`);
}

await main();

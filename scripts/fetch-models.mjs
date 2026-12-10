#!/usr/bin/env node
// Fetch model binaries listed in models/manifest.json into models/<kind>/<file>.
// Verifies SHA-256; on mismatch the file is deleted and the exit code is non-zero.
// Node built-ins only. Nothing is downloaded in Phase 1 (spec §9) except on explicit use.

import { createHash } from 'node:crypto';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import process from 'node:process';
import { validateManifest } from './lib/manifest.mjs';

const ROOT = resolve(import.meta.dirname, '..');
const MANIFEST_PATH = join(ROOT, 'models', 'manifest.json');

async function readManifest() {
  const raw = await readFile(MANIFEST_PATH, 'utf8');
  let obj;
  try {
    obj = JSON.parse(raw);
  } catch (err) {
    throw new Error(`manifest is not valid JSON: ${err.message}`);
  }
  const { ok, errors } = validateManifest(obj);
  if (!ok) throw new Error(`invalid manifest:\n  ${errors.join('\n  ')}`);
  return obj;
}

async function fetchOne(entry) {
  const dest = join(ROOT, 'models', entry.kind, entry.file);
  await mkdir(dirname(dest), { recursive: true });

  const res = await fetch(entry.url);
  if (!res.ok) throw new Error(`download failed for ${entry.id}: HTTP ${res.status}`);
  const body = Buffer.from(await res.arrayBuffer());

  const actual = createHash('sha256').update(body).digest('hex');
  if (actual !== entry.sha256.toLowerCase()) {
    await rm(dest, { force: true });
    throw new Error(
      `sha256 mismatch for ${entry.id}: expected ${entry.sha256}, got ${actual} (file deleted)`,
    );
  }

  await writeFile(dest, body);
  console.log(`fetched ${entry.id} -> ${dest} (${body.length} bytes)`);
}

async function main() {
  const dryRun = process.argv.includes('--dry-run');
  const manifest = await readManifest();
  const entries = manifest.models;

  if (dryRun) {
    console.log(`dry run: ${entries.length} models`);
    for (const e of entries) {
      console.log(`  would fetch ${e.id} (${e.kind}) from ${e.url} -> models/${e.kind}/${e.file}`);
    }
    return;
  }

  for (const entry of entries) {
    await fetchOne(entry);
  }
  console.log(`done: ${entries.length} models`);
}

main().catch((err) => {
  console.error(`fetch-models: ${err.message}`);
  process.exit(1);
});

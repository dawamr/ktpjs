#!/usr/bin/env node
// Fetch model binaries listed in models/manifest.json into models/<kind>/<file>.
// Verifies size and SHA-256; on any mismatch nothing is written and the exit
// code is non-zero. Node built-ins only. Nothing is downloaded in Phase 1
// (spec §9) except on explicit use.

import { createHash } from 'node:crypto';
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import process from 'node:process';
import { validateManifest } from './lib/manifest.mjs';

const ROOT = resolve(import.meta.dirname, '..');
const MANIFEST_PATH = join(ROOT, 'models', 'manifest.json');
const MODELS_DIR = join(ROOT, 'models');
const MAX_REDIRECTS = 5;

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

/**
 * Fetch `url` following redirects manually. ModelScope `resolve/` URLs 302
 * to a CDN, so redirects must be followed; they are followed only under
 * strict rules:
 *  - https only: any redirect to a non-https scheme is refused (no downgrade);
 *  - at most MAX_REDIRECTS hops, then fail closed;
 *  - no headers are forwarded (redirect targets are re-requested bare; the
 *    CDN auth query param comes from the fresh Location, never cached).
 * The final response is returned to the caller, which still enforces
 * HTTP 200 + size + SHA-256 before anything is written.
 */
async function fetchWithRedirects(url, fetchImpl, id) {
  let current = url;
  for (let hop = 0; hop <= MAX_REDIRECTS; hop++) {
    const res = await fetchImpl(current, { redirect: 'manual' });
    if (![301, 302, 303, 307, 308].includes(res.status)) return res;
    if (hop === MAX_REDIRECTS) {
      throw new Error(`too many redirects for ${id} (max ${MAX_REDIRECTS} hops)`);
    }
    const location = res.headers?.get?.('location');
    if (!location) throw new Error(`redirect ${res.status} for ${id} without a Location header`);
    let next;
    try {
      next = new URL(location, current);
    } catch {
      throw new Error(`invalid redirect Location for ${id}: ${location}`);
    }
    if (next.protocol !== 'https:') {
      throw new Error(`refusing non-https redirect for ${id}: ${next.href}`);
    }
    current = next.href;
  }
  /* c8 unreachable: loop returns or throws */
}

/**
 * Download one manifest entry into destDir and verify size + SHA-256.
 * Nothing is written unless both checks pass: the body goes to a temp file
 * in the same directory and is renamed into place only after verification.
 * An existing verified file is never touched on failure.
 * @param {object} entry
 * @param {{ fetchImpl?: typeof fetch, destDir?: string, log?: (msg: string) => void }} [deps]
 */
export async function fetchOne(
  entry,
  { fetchImpl = globalThis.fetch, destDir = MODELS_DIR, log = (msg) => console.log(msg) } = {},
) {
  const dest = join(destDir, entry.kind, entry.file);
  await mkdir(dirname(dest), { recursive: true });

  const res = await fetchWithRedirects(entry.url, fetchImpl, entry.id);
  if (!res.ok) throw new Error(`download failed for ${entry.id}: HTTP ${res.status}`);
  const body = Buffer.from(await res.arrayBuffer());

  if (body.length !== entry.sizeBytes) {
    throw new Error(
      `size mismatch for ${entry.id}: expected ${entry.sizeBytes} bytes, got ${body.length}`,
    );
  }

  const actual = createHash('sha256').update(body).digest('hex');
  if (actual !== entry.sha256.toLowerCase()) {
    throw new Error(
      `sha256 mismatch for ${entry.id}: expected ${entry.sha256}, got ${actual} (nothing written)`,
    );
  }

  // Write to a temp name in the same directory, then rename only after all
  // checks passed, so a failure never deletes or overwrites an existing file.
  const tmp = `${dest}.tmp-${process.pid}-${Date.now()}`;
  await writeFile(tmp, body);
  try {
    await rename(tmp, dest);
  } catch (err) {
    await writeFile(tmp, '').catch(() => {}); // best effort cleanup of the temp file
    throw new Error(`failed to move downloaded file into place for ${entry.id}: ${err.message}`);
  }

  log(`fetched ${entry.id} -> ${dest} (${body.length} bytes)`);
}

async function main() {
  const dryRun = process.argv.includes('--dry-run');
  const destIdx = process.argv.indexOf('--dest');
  const destDir = destIdx !== -1 ? resolve(process.argv[destIdx + 1] ?? '') : MODELS_DIR;
  if (destDir === '' || destDir === undefined) {
    throw new Error('--dest requires a directory argument');
  }
  const manifest = await readManifest();
  const entries = manifest.models;

  if (dryRun) {
    console.log(`dry run: ${entries.length} models`);
    for (const e of entries) {
      console.log(
        `  would fetch ${e.id} (${e.kind}) from ${e.url} -> ${join(destDir, e.kind, e.file)}`,
      );
    }
    return;
  }

  for (const entry of entries) {
    await fetchOne(entry, { destDir });
  }
  console.log(`done: ${entries.length} models`);
}

main().catch((err) => {
  console.error(`fetch-models: ${err.message}`);
  if (err.cause) console.error(`  cause: ${err.cause.message ?? err.cause}`);
  process.exit(1);
});

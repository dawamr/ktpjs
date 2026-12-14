// Task 6: unattended headless-Chrome driver for the ORT worker smoke.
// Zero-config mode (default): builds the served asset tree with the Task 4
// CLI (`node packages/js/cli.mjs assets <dist>/ktp-go-assets`), verifies the
// tree against the manifest BEFORE starting the browser, serves it at
// `/ktp-go/`, and the page calls `createKtpOCR()` with no options plus a
// wrong-`base` probe asserting the `npx ktp-go assets` hint. Explicit mode
// (KTP_ORT_MODE=explicit) keeps the pre-zero-config evidence shape.
// Reuses the browser-core launch pattern (already-installed
// chrome-headless-shell; KTP_BROWSER_BIN overrides). Evidence label:
// HeadlessChrome only (Safari/Firefox untested).
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from './ort-server.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../../..');
const DIST = path.join(ROOT, 'dist', 'browser-ort');
const GLOBAL_TIMEOUT_MS = 12 * 60 * 1000;
const MODE = process.env.KTP_ORT_MODE ?? 'zero-config';
const ASSETS_DIR = path.join(DIST, 'ktp-go-assets');
/** Build the /ktp-go/ tree with the Task 4 CLI (the exact copy path a
 * consumer app runs: `npx ktp-go assets <dir>`). */
function buildAssetTree() {
  fs.rmSync(ASSETS_DIR, { recursive: true, force: true });
  execFileSync(process.execPath, [
    path.join(ROOT, 'packages', 'js', 'cli.mjs'),
    'assets',
    ASSETS_DIR,
  ]);
}
/** Assert the CLI tree matches the manifest before the browser starts:
 * every manifest-declared file exists, hashes match, nothing extra. */
function verifyAssetTree() {
  const manifest = JSON.parse(fs.readFileSync(path.join(ASSETS_DIR, 'manifest.json'), 'utf8'));
  const expected = [
    'ktp-core.wasm',
    'wasm_exec.js',
    'manifest.json',
    ...manifest.models.map((m) => `${m.kind}/${m.file}`),
    ...manifest.ort.files.map((f) => `ort/${f}`),
  ];
  const problems = [];
  for (const rel of expected) {
    const file = path.join(ASSETS_DIR, rel);
    if (!fs.existsSync(file)) {
      problems.push(`missing: ${rel}`);
      continue;
    }
    if (rel === 'manifest.json') continue; // no self-hash
    const asset =
      manifest.models.find((m) => `${m.kind}/${m.file}` === rel) ??
      manifest.ort.files.find((f) => `ort/${f}` === rel);
    if (asset?.sha256) {
      const actual = createHash('sha256').update(fs.readFileSync(file)).digest('hex');
      if (actual !== asset.sha256) problems.push(`hash mismatch: ${rel}`);
    }
  }
  // Nothing extra: the tree is exactly the CLI output.
  const actualFiles = fs
    .readdirSync(ASSETS_DIR, { recursive: true })
    .filter((f) => fs.statSync(path.join(ASSETS_DIR, f)).isFile())
    .map(String)
    .sort();
  const expectedSorted = [...expected].sort();
  if (JSON.stringify(actualFiles) !== JSON.stringify(expectedSorted)) {
    problems.push(`tree mismatch: ${JSON.stringify(actualFiles)}`);
  }
  if (problems.length > 0) {
    throw new Error(`asset tree does not match the manifest: ${problems.join('; ')}`);
  }
  return { manifest, files: expectedSorted };
}
function findBrowser() {
  if (process.env.KTP_BROWSER_BIN && fs.existsSync(process.env.KTP_BROWSER_BIN)) {
    return { bin: process.env.KTP_BROWSER_BIN, source: 'KTP_BROWSER_BIN' };
  }
  const cache = path.join(os.homedir(), 'Library', 'Caches', 'ms-playwright');
  const candidates = [];
  if (fs.existsSync(cache)) {
    for (const dir of fs.readdirSync(cache).sort()) {
      if (!dir.startsWith('chromium_headless_shell-')) continue;
      candidates.push(
        path.join(cache, dir, 'chrome-headless-shell-mac-arm64', 'chrome-headless-shell'),
      );
      candidates.push(path.join(cache, dir, 'chrome-linux', 'headless_shell'));
    }
  }
  const found = candidates.find((p) => fs.existsSync(p));
  return found ? { bin: found, source: 'ms-playwright cache' } : null;
}
const browser = findBrowser();
if (!browser) {
  console.error('ort-smoke: no Chrome/Chromium headless shell found; set KTP_BROWSER_BIN');
  process.exit(3);
}
fs.mkdirSync(DIST, { recursive: true });
// Zero-config mode: build the served tree with the CLI and verify it against
// the manifest BEFORE the browser starts (plan Task 6 Step 1).
if (MODE === 'zero-config') {
  buildAssetTree();
  const verified = verifyAssetTree();
  console.log(`zero-config: asset tree verified against manifest (${verified.files.length} files)`);
}
process.env.KTP_ORT_MODE = MODE;
const s = createServer({ assetsDir: MODE === 'zero-config' ? ASSETS_DIR : null });
const port = await s.listen();
const url = `http://127.0.0.1:${port}/index.html`;
console.log(`server: ${url}`);
console.log(`browser: ${browser.bin} (${browser.source})`);
const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'ktp-ort-browser-'));
const consoleLogPath = path.join(DIST, 'ort-console.log');
const consoleLog = fs.openSync(consoleLogPath, 'w');
const proc = spawn(
  browser.bin,
  [
    '--headless',
    '--disable-gpu',
    '--no-first-run',
    `--user-data-dir=${userDataDir}`,
    '--enable-logging=stderr',
    '--v=0',
    url,
  ],
  { stdio: ['ignore', consoleLog, consoleLog] },
);
const timer = setTimeout(() => {
  console.error('ort-smoke: global timeout');
  proc.kill('SIGKILL');
  process.exit(1);
}, GLOBAL_TIMEOUT_MS);
try {
  const done = await s.waitForDone(GLOBAL_TIMEOUT_MS - 5000);
  clearTimeout(timer);
  const failures = s.results.filter((r) => r.status !== 'PASS');
  console.log('ort requests:', JSON.stringify(s.ortRequests));
  for (const r of s.results) {
    console.log(
      `${r.status} ${r.scenario} (${r.elapsedMs ?? '?'}ms) ${JSON.stringify(r.report ?? r.error ?? '')}`,
    );
  }
  console.log(`done: ${JSON.stringify(done)}`);
  await s.close();
  process.exit(failures.length === 0 ? 0 : 1);
} catch (e) {
  clearTimeout(timer);
  console.error(`ort-smoke: ${e?.message ?? e}`);
  proc.kill('SIGKILL');
  await s.close();
  process.exit(1);
}

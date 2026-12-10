// Task 6 (plan 2026-12-10-phase3-integration): unattended browser driver for
// the production-SDK browser/Worker integration test. Starts the static
// server, launches an already-installed Chrome/Chromium headless shell (no
// new dependency: the binary is located on disk or via KTP_BROWSER_BIN),
// waits for the page to POST its results, prints the summary and exits
// nonzero on any non-passing probe.
//
// Manual alternative: node packages/js/test/browser/browser-server.mjs and
// open the printed URL; results land in dist/browser-core/browser-results.jsonl.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from './browser-server.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../..');
const DIST = path.join(ROOT, 'dist', 'browser-core');
const GLOBAL_TIMEOUT_MS = 12 * 60 * 1000;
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
  console.error(
    'browser-core: no Chrome/Chromium headless shell found; set KTP_BROWSER_BIN or run manually:',
  );
  console.error('  node packages/js/test/browser/browser-server.mjs  # then open the printed URL');
  process.exit(3);
}
fs.mkdirSync(DIST, { recursive: true });
const s = createServer();
const port = await s.listen();
const url = `http://127.0.0.1:${port}/index.html?auto=1`;
console.log(`server: ${url}`);
console.log(`browser: ${browser.bin} (${browser.source})`);
const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'ktp-browser-'));
const consoleLogPath = path.join(DIST, 'browser-console.log');
const consoleLog = fs.openSync(consoleLogPath, 'w');
const proc = spawn(
  browser.bin,
  [
    '--headless',
    '--disable-gpu',
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-extensions',
    '--disable-background-networking',
    '--disable-sync',
    `--user-data-dir=${userDataDir}`,
    '--window-size=1650,962',
    url,
  ],
  { stdio: ['ignore', consoleLog, consoleLog] },
);
let exitCode = 0;
try {
  const done = await s.waitForDone(GLOBAL_TIMEOUT_MS);
  const failed = done.failed ?? [];
  console.log(`browser: ${done.userAgent}`);
  console.log(`browser run finished: ${done.pass}/${done.total} OK, ${failed.length} failed`);
  for (const r of done.results ?? []) {
    console.log(`${r.status.padEnd(14)} ${r.scenario} (${r.elapsedMs ?? '?'} ms)`);
  }
  if (failed.length) {
    console.log('failed probes:');
    for (const f of failed) console.log(JSON.stringify(f));
    exitCode = 1;
  }
} catch (err) {
  console.error(`browser-core: ${err.message}`);
  exitCode = 1;
} finally {
  proc.kill('SIGKILL');
  s.server.close();
  try {
    fs.rmSync(userDataDir, { recursive: true, force: true });
  } catch {
    /* best effort */
  }
}
process.exit(exitCode);

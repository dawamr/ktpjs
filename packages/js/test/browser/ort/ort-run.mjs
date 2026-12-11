// Task 5 critical check: unattended headless-Chrome driver for the ORT
// worker smoke. Reuses the browser-core launch pattern (already-installed
// chrome-headless-shell; KTP_BROWSER_BIN overrides).
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from './ort-server.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../../..');
const DIST = path.join(ROOT, 'dist', 'browser-ort');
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
  console.error('ort-smoke: no Chrome/Chromium headless shell found; set KTP_BROWSER_BIN');
  process.exit(3);
}
fs.mkdirSync(DIST, { recursive: true });
const s = createServer();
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

// Task 7: unattended headless-Chrome driver for the ORT measurement page.
// Serves the built SDK, wasm, synthetic fixture, models, and ORT assets on
// 127.0.0.1 (Node built-ins, no network egress), drives an
// already-installed chrome-headless-shell (KTP_BROWSER_BIN overrides), and
// merges the browser measurements into dist/measure/report.json next to the
// Node report. Evidence label: HeadlessChrome only (Safari/Firefox untested).
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { validateReport } from './report-schema.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../..');
const DIST = path.join(ROOT, 'dist', 'measure');
const OUT = path.join(DIST, 'report.json');
const NODE_REPORT = path.join(DIST, 'report-node.json');
const GLOBAL_TIMEOUT_MS = 12 * 60 * 1000;
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.wasm': 'application/wasm',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
};
const jsRequire = createRequire(path.join(ROOT, 'packages', 'js', 'package.json'));
const ortEntry = jsRequire.resolve('onnxruntime-web');
let ortRoot = path.dirname(ortEntry);
while (ortRoot !== path.dirname(ortRoot)) {
  const pkg = path.join(ortRoot, 'package.json');
  if (fs.existsSync(pkg) && JSON.parse(fs.readFileSync(pkg, 'utf8')).name === 'onnxruntime-web') {
    break;
  }
  ortRoot = path.dirname(ortRoot);
}
const ORT_DIST = path.join(ortRoot, 'dist');

function resolvePath(urlPath) {
  if (urlPath === '/index.html') return path.join(HERE, 'measure-browser.html');
  if (urlPath.startsWith('/sdk/')) {
    return path.join(ROOT, 'packages', 'js', 'dist', path.basename(urlPath));
  }
  if (urlPath.startsWith('/synthetic/')) {
    return path.join(ROOT, 'dist', 'synthetic', path.basename(urlPath));
  }
  if (urlPath.startsWith('/wasm/ort/')) return path.join(ORT_DIST, path.basename(urlPath));
  if (urlPath.startsWith('/wasm/')) {
    return path.join(ROOT, 'dist', 'wasm', path.basename(urlPath));
  }
  if (urlPath.startsWith('/models/')) {
    const rel = urlPath.slice('/models/'.length);
    if (rel === 'manifest.json') return path.join(ROOT, 'models', 'manifest.json');
    if (!/^[\w.-]+\/[\w.-]+$/.test(rel)) return null;
    return path.join(ROOT, 'models', rel);
  }
  return null;
}

function wasmSha256() {
  return createHash('sha256')
    .update(fs.readFileSync(path.join(ROOT, 'dist', 'wasm', 'ktp-core.wasm')))
    .digest('hex');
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

function median(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 0 ? (sorted[mid - 1] + sorted[mid]) / 2 : sorted[mid];
}

async function main() {
  if (!fs.existsSync(NODE_REPORT)) {
    console.error('measure-browser: run the node measurement first (make measure-ort does)');
    process.exit(3);
  }
  const browser = findBrowser();
  if (!browser) {
    console.error('measure-browser: no chrome-headless-shell found; set KTP_BROWSER_BIN');
    process.exit(3);
  }
  fs.mkdirSync(DIST, { recursive: true });
  const waiters = [];
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://127.0.0.1');
    if (req.method === 'POST' && url.pathname === '/report') {
      let body = '';
      req.on('data', (c) => {
        body += c;
        if (body.length > 4 << 20) req.destroy();
      });
      req.on('end', () => {
        let payload;
        try {
          payload = JSON.parse(body);
        } catch {
          res.writeHead(400).end('bad json');
          return;
        }
        if (payload.type === 'done') {
          for (const w of waiters.splice(0)) w(payload);
        }
        res.writeHead(204).end();
      });
      return;
    }
    if (req.method === 'GET' && url.pathname === '/config.json') {
      res.writeHead(200, { 'content-type': MIME['.json'], 'cache-control': 'no-store' });
      res.end(JSON.stringify({ wasmSha256: wasmSha256() }));
      return;
    }
    const file = resolvePath(url.pathname);
    if (!file || !fs.existsSync(file)) {
      res.writeHead(404).end(`not found: ${url.pathname}`);
      return;
    }
    res.writeHead(200, {
      'content-type': MIME[path.extname(file)] ?? 'application/octet-stream',
      'cache-control': 'no-store',
    });
    fs.createReadStream(file).pipe(res);
  });
  const port = await new Promise((resolve) =>
    server.listen(0, '127.0.0.1', () => resolve(server.address().port)),
  );
  const url = `http://127.0.0.1:${port}/index.html`;
  console.log(`server: ${url}`);
  console.log(`browser: ${browser.bin} (${browser.source})`);
  const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'ktp-measure-browser-'));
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
    { stdio: ['ignore', 'inherit', 'inherit'] },
  );
  const timer = setTimeout(() => {
    console.error('measure-browser: global timeout');
    proc.kill('SIGKILL');
    process.exit(1);
  }, GLOBAL_TIMEOUT_MS);
  try {
    const report = await new Promise((resolve, reject) => {
      const t = setTimeout(
        () => reject(new Error('browser run did not finish in time')),
        GLOBAL_TIMEOUT_MS - 5000,
      );
      waiters.push((p) => {
        clearTimeout(t);
        resolve(p);
      });
    });
    clearTimeout(timer);
    if (report.status !== 'PASS') {
      console.error(`measure-browser: page failed: ${JSON.stringify(report.error ?? report)}`);
      process.exit(1);
    }
    const pageReport = report.report;
    const totals = pageReport.runs.map((r) => r.totalRecognizeMs);
    const nodeReport = JSON.parse(fs.readFileSync(NODE_REPORT, 'utf8'));
    nodeReport.environment.browser = browserVersion(browser.bin);
    nodeReport.browserLoad = { initMs: pageReport.initMs };
    nodeReport.browserLatency = {
      recognizeRuns: pageReport.runs.length,
      totalRecognize: {
        minMs: Math.min(...totals),
        medianMs: median(totals),
        maxMs: Math.max(...totals),
      },
      perRun: pageReport.runs,
    };
    nodeReport.browserMemory = {
      performanceMemoryAvailable: pageReport.performanceMemoryAvailable,
      before: { usedJSHeapSize: pageReport.heapBefore },
      after: { usedJSHeapSize: pageReport.heapAfter },
      growthBytes: pageReport.growthBytes,
    };
    nodeReport.caveats = [
      ...nodeReport.caveats,
      'Browser evidence is HeadlessChrome only; Safari/Firefox are untested.',
      'Browser JS heap sizes come from performance.memory (Chromium-only); Chromium quantizes usedJSHeapSize, so small deltas reflect quantization, not real growth.',
    ];
    const validation = validateReport(nodeReport);
    if (!validation.ok) {
      console.error(`measure-browser: merged report invalid: ${validation.errors.join('; ')}`);
      process.exit(1);
    }
    fs.writeFileSync(OUT, JSON.stringify(nodeReport, null, 2));
    console.log(`merged report written to ${OUT}`);
    // Kill the browser before exiting: a lingering child keeps any pipe
    // (and therefore `make measure-ort`) open forever.
    proc.kill('SIGKILL');
    await new Promise((r) => proc.once('exit', r));
    await new Promise((r) => server.close(r));
    process.exit(0);
  } catch (e) {
    clearTimeout(timer);
    console.error(`measure-browser: ${e?.message ?? e}`);
    proc.kill('SIGKILL');
    await new Promise((r) => server.close(r));
    process.exit(1);
  }
}

function browserVersion(bin) {
  try {
    return execFileSync(bin, ['--version'], { encoding: 'utf8' }).trim();
  } catch {
    return 'HeadlessChrome (version unavailable)';
  }
}

main();

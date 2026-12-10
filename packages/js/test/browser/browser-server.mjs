// Task 6 (plan 2026-12-10-phase3-integration): static server for the
// production-SDK browser/Worker integration test. Node built-ins only, binds
// 127.0.0.1, no network egress.
//
// Serves the built SDK (packages/js/dist), the built wasm core (dist/wasm),
// the synthetic PNG fixture, and this directory's page/driver with explicit
// MIME types (application/wasm included); collects JSON results POSTed by the
// page into dist/browser-core/browser-results.jsonl.
//
// Standalone (manual run): node packages/js/test/browser/browser-server.mjs
// then open the printed URL.
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../..'); // repo root
const DIST = path.join(ROOT, 'dist', 'browser-core');
const RESULTS = path.join(DIST, 'browser-results.jsonl');
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.wasm': 'application/wasm',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
  '.map': 'application/json; charset=utf-8',
};
// Resolve a request path to a file on disk, or null. Only the page, the
// driver, the built SDK, the built wasm artifacts and the fixture are
// reachable; no directory listing and no path escape.
function resolvePath(urlPath) {
  const routes = {
    '/index.html': path.join(HERE, 'index.html'),
    '/browser-worker.mjs': path.join(HERE, 'browser-worker.mjs'),
    '/fixture/tiny.png': path.join(ROOT, 'tests', 'fixtures', 'tiny.png'),
  };
  if (routes[urlPath]) return routes[urlPath];
  if (urlPath.startsWith('/sdk/')) {
    // Built production SDK; the worker URL resolves to /sdk/worker.js via
    // import.meta.url inside dist/index.js.
    const name = path.basename(urlPath);
    return path.join(ROOT, 'packages', 'js', 'dist', name);
  }
  if (urlPath.startsWith('/wasm/')) {
    const name = path.basename(urlPath);
    return path.join(ROOT, 'dist', 'wasm', name);
  }
  return null;
}
export function createServer() {
  fs.mkdirSync(DIST, { recursive: true });
  // One file per run: truncate at server creation (start of each run, including
  // manual mode) so multiple runs never mix in browser-results.jsonl.
  fs.writeFileSync(RESULTS, '');
  const state = { results: [], done: null, waiters: [] };
  function settleDone(payload) {
    state.done = payload;
    for (const w of state.waiters.splice(0)) w(payload);
  }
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
        fs.appendFileSync(RESULTS, JSON.stringify(payload) + '\n');
        if (payload.type === 'done') settleDone(payload);
        else state.results.push(payload);
        res.writeHead(204).end();
      });
      return;
    }
    if (req.method === 'GET' && url.pathname === '/results') {
      res.writeHead(200, { 'content-type': MIME['.json'] });
      res.end(JSON.stringify({ done: state.done, results: state.results }));
      return;
    }
    const file = resolvePath(url.pathname);
    if (!file || !fs.existsSync(file)) {
      res.writeHead(404).end('not found');
      return;
    }
    res.writeHead(200, {
      'content-type': MIME[path.extname(file)] ?? 'application/octet-stream',
      'cache-control': 'no-store',
    });
    fs.createReadStream(file).pipe(res);
  });
  return {
    server,
    results: state.results,
    waitForDone(timeoutMs) {
      if (state.done) return Promise.resolve(state.done);
      return new Promise((resolve, reject) => {
        const timer = setTimeout(
          () => reject(new Error(`browser run did not finish within ${timeoutMs}ms`)),
          timeoutMs,
        );
        state.waiters.push((p) => {
          clearTimeout(timer);
          resolve(p);
        });
      });
    },
    listen(port = 0) {
      return new Promise((resolve) => {
        server.listen(port, '127.0.0.1', () => resolve(server.address().port));
      });
    },
  };
}
const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  const s = createServer();
  const port = await s.listen(Number(process.env.KTP_BROWSER_PORT ?? 18778));
  console.log(`browser-core server: http://127.0.0.1:${port}/index.html?auto=1`);
  console.log(`results file: ${RESULTS}`);
  const done = await s.waitForDone(15 * 60 * 1000).catch((e) => {
    console.error(String(e));
    return null;
  });
  if (done) {
    console.log(
      JSON.stringify({ total: done.total, pass: done.pass, failed: done.failed }, null, 2),
    );
  }
  process.exit(done && done.failed === 0 ? 0 : 1);
}

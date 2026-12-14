// Task 6: static server for the ORT worker browser smoke. Two modes:
//   explicit (legacy): /wasm/, /models/, /wasm/ort/ + /config.json
//   zero-config: the CLI-built asset tree at /ktp-go/ (default when
//     ASSETS_DIR is set; built by `node packages/js/cli.mjs assets <dir>`
//     and verified against the manifest before the browser starts).
// Node built-ins only, binds 127.0.0.1, no network egress. Extends the
// browser-core server pattern with extra routes:
//   /wasm/ort/*  -> onnxruntime-web 1.26.0 dist (self-hosted ORT assets)
//   /models/*    -> repo models/detection + models/recognition ONNX files
//   /config.json -> the wasm SHA-256 (from the actual dist/wasm build) so the
//                  smoke can run with integrity: 'strict'
//   /ktp-go/*    -> the zero-config default-path asset tree
// Every /wasm/ort/ and /ktp-go/ort/ request is logged (which glue variant
// ORT actually requests is part of the evidence) and collected into the done
// report.

import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../../..');
// Resolve onnxruntime-web through packages/js's own dependency graph instead
// of hardcoding a .pnpm store path. The package does not export its
// package.json, so resolve its main entry and walk up to the package root.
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
const DIST = path.join(ROOT, 'dist', 'browser-ort');
const RESULTS = path.join(DIST, 'ort-results.jsonl');
// Zero-config mode: assetsDir points at the CLI-built asset tree
// (`node packages/js/cli.mjs assets <dir>`); when set, /ktp-go/* is served
// from it and the page drives the SDK with no options. The tree is verified
// against the manifest BEFORE the browser starts (see ort-run.mjs). Set at
// createServer() call time via SET_ASSETS_DIR (module-level so resolvePath,
// defined outside createServer, sees it).
let ASSETS_DIR = null;
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.wasm': 'application/wasm',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
};
function resolvePath(urlPath) {
  const routes = {
    '/index.html': path.join(HERE, 'ort.html'),
    '/ort-worker.mjs': path.join(HERE, 'ort-worker.mjs'),
  };
  if (routes[urlPath]) return routes[urlPath];
  if (urlPath.startsWith('/sdk/')) {
    return path.join(ROOT, 'packages', 'js', 'dist', path.basename(urlPath));
  }
  if (urlPath.startsWith('/synthetic/')) {
    return path.join(ROOT, 'dist', 'synthetic', path.basename(urlPath));
  }
  if (urlPath.startsWith('/wasm/ort/')) {
    return path.join(ORT_DIST, path.basename(urlPath));
  }
  if (urlPath.startsWith('/wasm/')) {
    return path.join(ROOT, 'dist', 'wasm', path.basename(urlPath));
  }
  if (urlPath.startsWith('/models/')) {
    const rel = urlPath.slice('/models/'.length);
    if (rel === 'manifest.json') return path.join(ROOT, 'models', 'manifest.json');
    if (!/^[\w.-]+\/[\w.-]+$/.test(rel)) return null; // kind/file only
    return path.join(ROOT, 'models', rel);
  }
  if (ASSETS_DIR && urlPath.startsWith('/ktp-go/')) {
    // The CLI tree: ktp-core.wasm, wasm_exec.js, manifest.json,
    // detection/<file>, recognition/<file>, ort/<file>. No traversal.
    const rel = urlPath.slice('/ktp-go/'.length);
    if (!rel || rel.includes('..')) return null;
    return path.join(ASSETS_DIR, rel);
  }
  return null;
}
/** Served at /config.json: the real SHA-256 of the built ktp-core.wasm so
 * the browser smoke can run with integrity: 'strict'. */
function wasmSha256() {
  return createHash('sha256')
    .update(fs.readFileSync(path.join(ROOT, 'dist', 'wasm', 'ktp-core.wasm')))
    .digest('hex');
}
export function createServer(options = {}) {
  // Zero-config mode is set by the caller (ort-run.mjs) AFTER it builds and
  // verifies the tree: the env is read at call time, not import time.
  ASSETS_DIR = options.assetsDir ?? (process.env.KTP_ORT_ASSETS_DIR || null);
  fs.mkdirSync(DIST, { recursive: true });
  fs.writeFileSync(RESULTS, '');
  const state = { results: [], done: null, waiters: [], ortRequests: [] };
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
        fs.appendFileSync(RESULTS, `${JSON.stringify(payload)}\n`);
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
    if (url.pathname.startsWith('/wasm/ort/') || url.pathname.startsWith('/ktp-go/ort/')) {
      state.ortRequests.push(url.pathname);
    }
    if (req.method === 'GET' && url.pathname === '/config.json') {
      res.writeHead(200, { 'content-type': MIME['.json'], 'cache-control': 'no-store' });
      res.end(JSON.stringify({ wasmSha256: wasmSha256() }));
      return;
    }
    if (req.method === 'GET' && url.pathname === '/boot.json') {
      res.writeHead(200, { 'content-type': MIME['.json'], 'cache-control': 'no-store' });
      res.end(JSON.stringify({ mode: ASSETS_DIR ? 'zero-config' : 'explicit' }));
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
  return {
    server,
    results: state.results,
    ortRequests: state.ortRequests,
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
    close() {
      return new Promise((resolve) => server.close(() => resolve()));
    },
  };
}

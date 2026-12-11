// Task 7: Node measurement harness for the Phase 4 ORT spike.
// Measures, over the REAL pipeline (built ktp-core.wasm + ONNX Runtime Web
// WASM EP + manifest-verified models + synthetic fixture):
//   - model load time: det session, rec session, total; cold and warm
//   - per-stage latency: JS detect/recognize neural calls, total recognize
//     from meta.durationMs; Go pre/post derived as total minus neural,
//     labeled approximate
//   - memory: process.memoryUsage() before/after and per recognize run
//   - transfer sizes: ktp-core.wasm, ORT .wasm assets, det/rec ONNX
//     (raw and gzip bytes, measured not estimated)
// Synthetic fixtures only; no accuracy claim; dummy-sample-ktp/ is never
// read. Writes dist/measure/report-node.json.
//
// Usage (via make measure-ort): node packages/js/test/ort/measure.mjs
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';
import {
  createOrtRunner,
  extractCharset,
  InferenceSession,
  loadModel,
} from '../wasm-integration/gen/ort-runner.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../..');
const OUT_DIR = path.join(ROOT, 'dist', 'measure');
const WASM = path.join(ROOT, 'dist/wasm/ktp-core.wasm');
const WASM_EXEC = path.join(ROOT, 'dist/wasm/wasm_exec.js');
const MODELS_DIR = path.join(ROOT, 'models');
const ORT_DIST = path.join(ROOT, 'packages/js/node_modules/onnxruntime-web/dist');
const SYNTH = path.join(ROOT, 'dist/synthetic');
const MODEL_VERSION = 'pp-ocrv6-small-spike';
const RUNS = 7; // plan: at least 5 recognize runs
const log = (s) => fs.writeSync(1, `${s}\n`);

function median(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 0 ? (sorted[mid - 1] + sorted[mid]) / 2 : sorted[mid];
}

function stats(values) {
  return {
    minMs: Math.min(...values),
    medianMs: median(values),
    maxMs: Math.max(...values),
  };
}

function ortPackageJson() {
  const jsRequire = createRequire(path.join(ROOT, 'packages', 'js', 'package.json'));
  let dir = path.dirname(jsRequire.resolve('onnxruntime-web'));
  while (dir !== path.dirname(dir)) {
    const pkg = path.join(dir, 'package.json');
    if (fs.existsSync(pkg) && JSON.parse(fs.readFileSync(pkg, 'utf8')).name === 'onnxruntime-web') {
      return JSON.parse(fs.readFileSync(pkg, 'utf8'));
    }
    dir = path.dirname(dir);
  }
  throw new Error('onnxruntime-web package.json not found');
}

function serve(roots) {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://localhost');
    const rel = decodeURIComponent(url.pathname).replace(/^\/+/, '');
    for (const [prefix, dir] of roots) {
      if (!rel.startsWith(prefix)) continue;
      const file = path.join(dir, rel.slice(prefix.length));
      if (!file.startsWith(dir) || !fs.existsSync(file) || !fs.statSync(file).isFile()) continue;
      const mime =
        {
          '.onnx': 'application/octet-stream',
          '.wasm': 'application/wasm',
          '.mjs': 'text/javascript',
        }[path.extname(file)] ?? 'application/octet-stream';
      res.writeHead(200, { 'content-type': mime, 'cache-control': 'no-store' });
      fs.createReadStream(file).pipe(res);
      return;
    }
    res.writeHead(404).end();
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve(server)));
}

async function loadGo() {
  const require = createRequire(import.meta.url);
  require(path.resolve(WASM_EXEC));
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(WASM), go.importObject);
  go.run(instance);
  for (let i = 0; !globalThis.__ktpGoReady && i < 200; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  if (!globalThis.__ktpGoReady) throw new Error('wasm entry never became ready');
}

/** Time one full runner creation (both models, both sessions). */
async function timeCreateRunner(options) {
  const t0 = performance.now();
  const runner = await createOrtRunner(options);
  return { runner, totalMs: performance.now() - t0 };
}

/** Time det and rec session creation separately (same ops as createOrtRunner). */
async function timeSessions(options, integrity) {
  const t0 = performance.now();
  const detBytes = await loadModel(options.modelPath, 'detection', options.det, integrity);
  const detLoadMs = performance.now() - t0;
  const t1 = performance.now();
  const detSession = await InferenceSession.create(detBytes, { executionProviders: ['wasm'] });
  const detSessionMs = performance.now() - t1;
  const t2 = performance.now();
  const recBytes = await loadModel(options.modelPath, 'recognition', options.rec, integrity);
  const recLoadMs = performance.now() - t2;
  const t3 = performance.now();
  const recSession = await InferenceSession.create(recBytes, { executionProviders: ['wasm'] });
  const recSessionMs = performance.now() - t3;
  await Promise.all([detSession.release(), recSession.release()]);
  return {
    detMs: detLoadMs + detSessionMs,
    recMs: recLoadMs + recSessionMs,
    totalMs: detLoadMs + detSessionMs + recLoadMs + recSessionMs,
  };
}

function transferSizes() {
  const files = [
    { name: 'dist/wasm/ktp-core.wasm', path: WASM },
    ...fs
      .readdirSync(ORT_DIST)
      .filter((f) => f.endsWith('.wasm'))
      .sort()
      .map((f) => ({ name: `onnxruntime-web/dist/${f}`, path: path.join(ORT_DIST, f) })),
    {
      name: 'models/detection/PP-OCRv6_det_small.onnx',
      path: path.join(MODELS_DIR, 'detection', 'PP-OCRv6_det_small.onnx'),
    },
    {
      name: 'models/recognition/PP-OCRv6_rec_small.onnx',
      path: path.join(MODELS_DIR, 'recognition', 'PP-OCRv6_rec_small.onnx'),
    },
  ];
  return files.map(({ name, path: p }) => {
    const bytes = fs.readFileSync(p);
    return { name, bytes: bytes.length, gzipBytes: gzipSync(bytes).length };
  });
}

async function main() {
  fs.mkdirSync(OUT_DIR, { recursive: true });
  const manifest = JSON.parse(fs.readFileSync(path.join(MODELS_DIR, 'manifest.json'), 'utf8'));
  const spec = (id) => {
    const m = manifest.models.find((x) => x.id === id);
    if (!m) throw new Error(`manifest entry ${id} missing`);
    return { file: m.file, sha256: m.sha256 };
  };
  const detSpec = spec('pp-ocrv6-det-small');
  const recSpec = spec('pp-ocrv6-rec-small');
  // verify files on disk before the loader re-verifies over HTTP
  for (const s of [detSpec, recSpec]) {
    const p = ['detection', 'recognition']
      .map((k) => path.join(MODELS_DIR, k, s.file))
      .find((p) => fs.existsSync(p));
    if (!p) throw new Error(`model file ${s.file} not found`);
    const digest = createHash('sha256').update(fs.readFileSync(p)).digest('hex');
    if (digest !== s.sha256) throw new Error(`sha256 mismatch for ${s.file}`);
  }

  const server = await serve([
    ['', MODELS_DIR],
    ['ort/', ORT_DIST],
  ]);
  const base = `http://127.0.0.1:${server.address().port}/`;
  const options = {
    det: detSpec,
    rec: recSpec,
    modelPath: base,
    ortWasmPath: '',
    integrity: 'strict',
    modelVersion: MODEL_VERSION,
  };

  // --- model load: cold (first in process) vs warm (OS file cache warm) ---
  const coldSplit = await timeSessions(options, 'strict');
  const cold = await timeCreateRunner(options);
  await cold.runner.dispose();
  const warmSplit = await timeSessions(options, 'strict');
  const warm = await timeCreateRunner(options);
  log(
    `load cold: total=${cold.totalMs.toFixed(1)}ms (det=${coldSplit.detMs.toFixed(1)} rec=${coldSplit.recMs.toFixed(1)})`,
  );
  log(
    `load warm: total=${warm.totalMs.toFixed(1)}ms (det=${warmSplit.detMs.toFixed(1)} rec=${warmSplit.recMs.toFixed(1)})`,
  );

  // --- Go pipeline init ---
  const recBytes = fs.readFileSync(path.join(MODELS_DIR, 'recognition', recSpec.file));
  const charsetValue = extractCharset(
    recBytes.buffer.slice(recBytes.byteOffset, recBytes.byteOffset + recBytes.byteLength),
  );
  const labels = charsetValue.split('\n').filter((s) => s !== '');
  if (!labels.includes(' ')) labels.push(' ');
  await loadGo();
  let neural = { detectMs: 0, recognizeMs: 0 };
  await globalThis.__ktpInit({
    detect: (payload) => {
      const t = performance.now();
      return warm.runner.detect(payload).finally(() => {
        neural.detectMs += performance.now() - t;
      });
    },
    recognize: (payload) => {
      const t = performance.now();
      return warm.runner.recognize(payload).finally(() => {
        neural.recognizeMs += performance.now() - t;
      });
    },
    charset: labels.join('\n'),
    modelVersion: MODEL_VERSION,
  });

  // --- recognize runs with per-run neural attribution and memory ---
  const fixture = path.join(SYNTH, 'ktp-clean.png');
  const png = new Uint8Array(fs.readFileSync(fixture));
  const memBefore = process.memoryUsage();
  const runs = [];
  const detectPerRun = [];
  const recognizePerRun = [];
  const totalPerRun = [];
  const goPrePostPerRun = [];
  for (let i = 1; i <= RUNS; i++) {
    neural = { detectMs: 0, recognizeMs: 0 };
    const t0 = performance.now();
    const result = JSON.parse(await globalThis.__ktpRecognize(png));
    const totalMs = performance.now() - t0;
    const mem = process.memoryUsage();
    const goPrePostMsApprox = totalMs - neural.detectMs - neural.recognizeMs;
    detectPerRun.push(neural.detectMs);
    recognizePerRun.push(neural.recognizeMs);
    totalPerRun.push(totalMs);
    goPrePostPerRun.push(goPrePostMsApprox);
    runs.push({
      run: i,
      rssBytes: mem.rss,
      heapUsedBytes: mem.heapUsed,
      totalRecognizeMs: totalMs,
      metaDurationMs: result.meta.durationMs,
      detectNeuralMs: neural.detectMs,
      recognizeNeuralMs: neural.recognizeMs,
      goPrePostMsApprox,
      status: result.meta.status,
    });
    log(
      `run ${i}: total=${totalMs.toFixed(1)}ms meta=${result.meta.durationMs}ms detect=${neural.detectMs.toFixed(1)}ms recognize=${neural.recognizeMs.toFixed(1)}ms goPrePost~=${goPrePostMsApprox.toFixed(1)}ms rss=${mem.rss} heap=${mem.heapUsed}`,
    );
  }
  const memAfter = process.memoryUsage();

  const report = {
    schemaVersion: 1,
    generatedAt: new Date().toISOString(),
    environment: {
      node: process.version,
      go: execFileSync('go', ['version'], { encoding: 'utf8' }).trim(),
      ort: ortPackageJson().version,
      browser: 'untested (node-only run)',
      machine: {
        platform: os.platform(),
        arch: os.arch(),
        cpuModel: os.cpus()[0]?.model ?? 'unknown',
        memoryTotalBytes: os.totalmem(),
      },
      date: new Date().toISOString().slice(0, 10),
    },
    models: {
      det: { file: detSpec.file, sha256: detSpec.sha256 },
      rec: { file: recSpec.file, sha256: recSpec.sha256 },
    },
    load: {
      note: 'detMs/recMs were measured with sequential loadModel+session.create; createOrtRunner loads both models concurrently (Promise.all), so its totalMs is lower than detMs+recMs.',
      cold: {
        detMs: coldSplit.detMs,
        recMs: coldSplit.recMs,
        totalMs: cold.totalMs,
      },
      warm: {
        detMs: warmSplit.detMs,
        recMs: warmSplit.recMs,
        totalMs: warm.totalMs,
      },
    },
    latency: {
      recognizeRuns: RUNS,
      detect: stats(detectPerRun),
      recognize: stats(recognizePerRun),
      totalRecognize: stats(totalPerRun),
      goPrePostMsApprox: stats(goPrePostPerRun),
      perRun: runs,
    },
    memory: {
      unit: 'bytes',
      before: { rssBytes: memBefore.rss, heapUsedBytes: memBefore.heapUsed },
      after: { rssBytes: memAfter.rss, heapUsedBytes: memAfter.heapUsed },
      runs: runs.map((r) => ({ run: r.run, rssBytes: r.rssBytes, heapUsedBytes: r.heapUsedBytes })),
      growthBytes: memAfter.heapUsed - memBefore.heapUsed,
      growthRssBytes: memAfter.rss - memBefore.rss,
      note: 'heapUsed growth across repeated recognizes on the same runner; single-threaded WASM EP',
    },
    transfer: { files: transferSizes() },
    caveats: [
      'Synthetic fixture only (dist/synthetic/ktp-clean.png, fictitious SINTETIS values); no accuracy claim is made or implied.',
      'Single-threaded WASM EP (numThreads=1), no COOP/COEP, no WebGPU; Node run.',
      'Go pre/post-processing time is derived as total recognize minus neural calls and is approximate.',
      'Memory is Node process.memoryUsage(); WASM heap inside the Go runtime is not directly observable here.',
      'Transfer sizes are measured from files on disk (raw and gzip), not estimated.',
    ],
  };

  const outPath = path.join(OUT_DIR, 'report-node.json');
  fs.writeFileSync(outPath, JSON.stringify(report, null, 2));
  log(`node report written to ${outPath}`);
  await warm.runner.dispose();
  await new Promise((r) => server.close(r));
}

main().catch((e) => {
  console.error(`measure: ${e?.stack ?? e}`);
  process.exit(1);
});

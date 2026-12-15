// Task 6: Node E2E over the REAL pipeline with REAL models. Loads the built
// dist/wasm/ktp-core.wasm, creates the ORT runner (single-threaded WASM EP)
// from the verified manifest models, extracts the rec charset from the ONNX
// metadata, calls __ktpInit with the real detect/recognize wrappers, then
// __ktpRecognize on a synthetic fixture PNG. Synthetic-only: the fixtures
// carry the SINTETIS marker and dummy-sample-ktp/ is never read.
//
// The 8-field assertion below is a REGRESSION GATE for pipeline WIRING on
// one synthetic fixture only: it proves the detect->rec->parse path still
// recognizes the fields this fixture is known to produce. It is NOT an
// accuracy measure and must never be quoted as one.
//
// Usage (via make test-ort-node):
//   KTP_WASM=... KTP_WASM_EXEC=... KTP_MODELS=models KTP_ORT_DIST=... \
//   KTP_SYNTH=dist/synthetic node --test ort.test.mjs
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createOrtRunner, extractCharset } from './gen/ort-runner.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../../../..');
const WASM = process.env.KTP_WASM ?? path.join(ROOT, 'dist/wasm/ktp-core.wasm');
const WASM_EXEC = process.env.KTP_WASM_EXEC ?? path.join(ROOT, 'dist/wasm/wasm_exec.js');
const MODELS_DIR = process.env.KTP_MODELS ?? path.join(ROOT, 'models');
const ORT_DIST =
  process.env.KTP_ORT_DIST ?? path.join(ROOT, 'packages/js/node_modules/onnxruntime-web/dist');
const SYNTH = process.env.KTP_SYNTH ?? path.join(ROOT, 'dist/synthetic');
const MODEL_VERSION = 'pp-ocrv6-small-spike';
const log = (s) => fs.writeSync(1, `${s}\n`);
const logErr = (s) => fs.writeSync(2, `${s}\n`);

const manifest = JSON.parse(fs.readFileSync(path.join(MODELS_DIR, 'manifest.json'), 'utf8'));
const spec = (id) => {
  const m = manifest.models.find((x) => x.id === id);
  assert.ok(m, `manifest entry ${id} missing`);
  return { file: m.file, sha256: m.sha256 };
};

// Tiny static server for the model loader (it fetches by URL, same as the
// browser) and the ORT wasm assets.
function serve(roots) {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://localhost');
    const rel = decodeURIComponent(url.pathname).replace(/^\/+/, '');
    for (const [prefix, dir] of roots) {
      if (!rel.startsWith(prefix)) continue;
      const file = path.join(dir, rel.slice(prefix.length));
      if (!file.startsWith(dir) || !fs.existsSync(file) || !fs.statSync(file).isFile()) continue;
      const ext = path.extname(file);
      const mime =
        {
          '.onnx': 'application/octet-stream',
          '.wasm': 'application/wasm',
          '.mjs': 'text/javascript',
        }[ext] ?? 'application/octet-stream';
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
  assert.ok(globalThis.__ktpGoReady, 'wasm entry never became ready');
}

// Task 7: real ORT forward pass of the DocAligner lcnet100 corner model.
// Wiring/contract check only: the model must load (strict integrity), run a
// [1,3,256,256] input, and return a finite [1,4,128,128] heatmap. This is NOT
// an accuracy measure: a blank synthetic image has no meaningful corners.
test('ORT E2E: corner model forward pass returns a finite [1,4,128,128] heatmap (wiring, not accuracy)', {
  timeout: 5 * 60_000,
}, async () => {
  const corner = spec('docaligner-lcnet100-corners');
  const p = path.join(MODELS_DIR, 'detection', corner.file);
  assert.ok(fs.existsSync(p), `corner model file ${corner.file} not found`);
  const digest = createHash('sha256').update(fs.readFileSync(p)).digest('hex');
  assert.equal(digest, corner.sha256, `sha256 mismatch for ${corner.file}`);
  const server = await serve([
    ['', MODELS_DIR],
    ['ort/', ORT_DIST],
  ]);
  const base = `http://127.0.0.1:${server.address().port}/`;
  const { createCornerRunner } = await import('./gen/ort-runner.mjs');
  const cornerRunner = await createCornerRunner({
    model: corner,
    modelPath: base,
    ortWasmPath: process.env.KTP_ORT_WASM_PATH ?? '',
    integrity: 'strict',
  });
  try {
    // Blank image: geometry is meaningless; only shape/finite/heatmap
    // contract is asserted.
    const data = new Float32Array(3 * 256 * 256);
    const out = await cornerRunner.corners({
      shape: [1, 3, 256, 256],
      data: new Uint8Array(data.buffer),
    });
    assert.deepEqual(out.shape, [1, 4, 128, 128]);
    const heat = new Float32Array(out.data.buffer, out.data.byteOffset, 4 * 128 * 128);
    let finite = true;
    for (let i = 0; i < heat.length; i++) {
      if (!Number.isFinite(heat[i])) {
        finite = false;
        break;
      }
    }
    assert.ok(finite, 'corner heatmap contains a non-finite value');
    log(`corner forward ok: heatmap shape [1,4,128,128], finite=${finite}`);
  } finally {
    await cornerRunner.dispose();
    await new Promise((r) => server.close(r));
  }
  process.exit(0);
});

test('ORT E2E: regression gate - known field set ok on the clean synthetic fixture (wiring, not accuracy)', {
  timeout: 10 * 60_000,
}, async () => {
  try {
    await runE2E();
  } catch (e) {
    logErr(`ORT E2E failed: ${e?.stack || JSON.stringify(e) || String(e)}`);
    process.exit(1);
  }
  // The Go wasm runtime keeps the Node event loop alive forever; exit
  // explicitly once the assertions have run.
  process.exit(0);
});

async function runE2E() {
  const detSpec = spec('pp-ocrv6-det-small');
  const recSpec = spec('pp-ocrv6-rec-small');
  // verify the files on disk before the loader re-verifies over HTTP
  for (const s of [detSpec, recSpec]) {
    const p = ['detection', 'recognition']
      .map((k) => path.join(MODELS_DIR, k, s.file))
      .find((p) => fs.existsSync(p));
    assert.ok(p, `model file ${s.file} not found`);
    const digest = createHash('sha256').update(fs.readFileSync(p)).digest('hex');
    assert.equal(digest, s.sha256, `sha256 mismatch for ${s.file}`);
  }
  const server = await serve([
    ['', MODELS_DIR],
    ['ort/', ORT_DIST],
  ]);
  const base = `http://127.0.0.1:${server.address().port}/`;
  const recBytes = fs.readFileSync(path.join(MODELS_DIR, 'recognition', recSpec.file));
  const charsetValue = extractCharset(
    recBytes.buffer.slice(recBytes.byteOffset, recBytes.byteOffset + recBytes.byteLength),
  );
  const labels = charsetValue.split('\n').filter((s) => s !== '');
  if (!labels.includes(' ')) labels.push(' ');
  const runner = await createOrtRunner({
    det: detSpec,
    rec: recSpec,
    modelPath: base,
    ortWasmPath: process.env.KTP_ORT_WASM_PATH ?? '',
    integrity: 'strict',
    modelVersion: MODEL_VERSION,
  });
  try {
    await loadGo();
    const recBatches = [];
    await globalThis.__ktpInit({
      detect: (payload) => runner.detect(payload),
      recognize: (payload) => {
        recBatches.push(payload.shape[0]);
        return runner.recognize(payload);
      },
      charset: labels.join('\n'),
      modelVersion: MODEL_VERSION,
    });
    const fixture = path.join(SYNTH, 'ktp-clean.png');
    assert.ok(fs.existsSync(fixture), `missing synthetic fixture ${fixture}`);
    const png = new Uint8Array(fs.readFileSync(fixture));
    const resultJson = await globalThis.__ktpRecognize(png);
    log(`recognize batches (crop counts): ${JSON.stringify(recBatches)}`);
    const result = JSON.parse(resultJson);

    // contract checks
    assert.equal(
      result.meta.verification,
      'unverified',
      `verification=${result.meta.verification}`,
    );
    assert.equal(
      Object.keys(result.fields).length,
      14,
      `fieldCount=${Object.keys(result.fields).length}`,
    );
    assert.ok(['partial', 'complete'].includes(result.meta.status), `status ${result.meta.status}`);
    assert.equal(
      result.meta.modelVersion,
      MODEL_VERSION,
      `modelVersion=${result.meta.modelVersion}`,
    );
    const okFields = Object.entries(result.fields).filter(([, f]) => f.status === 'ok');
    // Regression gate (wiring, not accuracy): the known 8-field set this
    // fixture reliably yields must all be ok. Floor assertion only: fields
    // outside the set may regress or improve freely; we never assert the six
    // currently-missing fields stay missing.
    const GATE_FIELDS = [
      'alamat',
      'berlakuHingga',
      'jenisKelamin',
      'kecamatan',
      'kelurahan',
      'pekerjaan',
      'statusPerkawinan',
      'tempatLahir',
    ];
    const notOk = GATE_FIELDS.filter((k) => result.fields[k]?.status !== 'ok');
    assert.deepEqual(
      notOk,
      [],
      `regression gate: expected all of ${GATE_FIELDS.join(', ')} ok on the clean fixture; got ${JSON.stringify(
        Object.fromEntries(okFields.map(([k]) => [k, result.fields[k].status])),
      )}`,
    );

    // full honesty report: what the pipeline really returned per field
    const report = {
      fixture: 'dist/synthetic/ktp-clean.png',
      modelVersion: result.meta.modelVersion,
      status: result.meta.status,
      durationMs: result.meta.durationMs,
      warnings: result.warnings,
      fields: Object.fromEntries(
        Object.entries(result.fields).map(([k, f]) => [
          k,
          { value: f.value, raw: f.raw, confidence: f.confidence, status: f.status },
        ]),
      ),
    };
    const outPath = path.join(ROOT, 'dist/ort-node/report.json');
    fs.mkdirSync(path.dirname(outPath), { recursive: true });
    fs.writeFileSync(outPath, JSON.stringify(report, null, 2));
    log(`per-field result: ${JSON.stringify(report.fields, null, 2)}`);
    log(
      `status=${result.meta.status} durationMs=${result.meta.durationMs} okFields=${okFields.map(([k]) => k).join(',')}`,
    );
    log(`report written to ${outPath}`);
  } finally {
    await runner.dispose();
    await new Promise((r) => server.close(r));
  }
}

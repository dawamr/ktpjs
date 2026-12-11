// LOCAL-ONLY parity harness (plan Phase 4 Task 8). Runs ONLY on the owner's
// machine, never in CI. Reads dummy-sample-ktp/ at run time, runs our
// production wasm pipeline and ktp-kit 0.4.2 on each image, and prints ONLY
// counts and per-field agreement categories. No value, name, number or text
// from the samples ever reaches stdout, the report, or the repo. Output is
// written only under dist/parity/ (gitignored).
//
// Privacy rules (enforced, not advisory):
// - The samples directory must exist AND be ignored by git (or hold no
//   tracked file). The driver refuses otherwise.
// - Sample filenames are reduced to indices before anything is reported.
//   Holdout samples are the last two by sorted filename (owner decision).
// - The report is validated by parity-report-schema.mjs before it is written;
//   a schema failure aborts with nonzero exit and no file write.
// - `--gate` (opt-in) makes the driver exit nonzero when our ok-count is
//   below ktp-kit's on any sample.
//
// Usage (via `make parity-local`, or node directly after `make build`):
//   KTP_MODELS=models node packages/js/test/parity/parity-local.mjs [--samples-dir DIR] [--gate]
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { validateReport } from './parity-report-schema.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..');
const GEN_RUNNER = path.join(ROOT, 'packages/js/test/wasm-integration/gen/ort-runner.mjs');
const WASM = path.join(ROOT, 'dist/wasm/ktp-core.wasm');
const WASM_EXEC = path.join(ROOT, 'dist/wasm/wasm_exec.js');
const MODELS_DIR = process.env.KTP_MODELS
  ? path.resolve(process.env.KTP_MODELS)
  : path.join(ROOT, 'models');
const OUT_DIR = path.join(ROOT, 'dist/parity');
const SHARED_FIELDS = [
  ['nik', 'nik'],
  ['nama', 'nama'],
  ['tempatLahir', 'tempat_lahir'],
  ['tanggalLahir', 'tanggal_lahir'],
  ['jenisKelamin', 'jenis_kelamin'],
  ['alamat', 'alamat'],
  ['rtRw', 'rt_rw'],
  ['kelurahan', 'kelurahan_desa'],
  ['kecamatan', 'kecamatan'],
  ['agama', 'agama'],
  ['statusPerkawinan', 'status_perkawinan'],
  ['pekerjaan', 'pekerjaan'],
  ['kewarganegaraan', 'kewarganegaraan'],
  ['berlakuHingga', 'berlaku_hingga'],
]; // [ours, ktp-kit] field names; the only cross-engine mapping in this file.

const args = process.argv.slice(2);
const flag = (name) => args.includes(name);
const opt = (name, fallback) => {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
};
const GATE = flag('--gate');
const SAMPLES_DIR = path.resolve(ROOT, opt('--samples-dir', 'dummy-sample-ktp'));
const log = (s) => fs.writeSync(1, `${s}\n`);
const fail = (s) => {
  fs.writeSync(2, `${s}\n`);
  process.exit(1);
};

// --- guards ------------------------------------------------------------------
function guardSamplesDir() {
  if (!fs.existsSync(SAMPLES_DIR) || !fs.statSync(SAMPLES_DIR).isDirectory()) {
    fail(`parity-local: samples directory not found: ${SAMPLES_DIR}`);
  }
  const tracked = spawnSync('git', ['ls-files', '--', SAMPLES_DIR], {
    cwd: ROOT,
    encoding: 'utf8',
  });
  if (tracked.status !== 0) fail('parity-local: git ls-files failed; refusing to run');
  if (tracked.stdout.trim() !== '') {
    fail('parity-local: samples directory contains git-tracked files; refusing to run');
  }
  const ignored = spawnSync('git', ['check-ignore', '-q', SAMPLES_DIR], { cwd: ROOT });
  if (ignored.status !== 0) {
    fail('parity-local: samples directory is not gitignored; refusing to run');
  }
  const files = fs
    .readdirSync(SAMPLES_DIR)
    .filter((f) => /\.jpe?g$/i.test(f))
    .sort();
  if (files.length === 0) fail('parity-local: no JPEG samples found');
  return files;
}

function guardDeps() {
  for (const [p, hint] of [
    [WASM, 'make build-wasm'],
    [WASM_EXEC, 'make build-wasm'],
    [GEN_RUNNER, 'make parity-local (it bundles the ORT runner first)'],
    [path.join(MODELS_DIR, 'manifest.json'), 'node scripts/fetch-models.mjs'],
  ]) {
    if (!fs.existsSync(p)) fail(`parity-local: missing ${path.relative(ROOT, p)}; run ${hint}`);
  }
  // ktp-kit side deps resolved from its pnpm context (not hoisted).
  const ktpkit = requireFromKtpKit();
  for (const name of ['onnxruntime-web', 'jpeg-js', '@ktp-kit/models/package.json']) {
    try {
      ktpkit.resolve(name);
    } catch {
      fail(`parity-local: ktp-kit dependency ${name} not resolvable`);
    }
  }
}

// --- our engine (production wasm pipeline, same path as make test-ort-node) --
function serve(roots) {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://localhost');
    const rel = decodeURIComponent(url.pathname).replace(/^\/+/, '');
    for (const [prefix, dir] of roots) {
      if (!rel.startsWith(prefix)) continue;
      const file = path.join(dir, rel.slice(prefix.length));
      if (!file.startsWith(dir) || !fs.existsSync(file) || !fs.statSync(file).isFile()) continue;
      const mime =
        { '.onnx': 'application/octet-stream', '.wasm': 'application/wasm' }[path.extname(file)] ??
        'application/octet-stream';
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
  require(WASM_EXEC);
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(WASM), go.importObject);
  go.run(instance);
  for (let i = 0; !globalThis.__ktpGoReady && i < 200; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  if (!globalThis.__ktpGoReady) fail('parity-local: wasm entry never became ready');
}

async function createOurs() {
  const { createOrtRunner, extractCharset } = await import(pathToFileURL(GEN_RUNNER).href);
  const manifest = JSON.parse(fs.readFileSync(path.join(MODELS_DIR, 'manifest.json'), 'utf8'));
  const spec = (id) => {
    const m = manifest.models.find((x) => x.id === id);
    if (!m) fail(`parity-local: manifest entry ${id} missing`);
    return { file: m.file, sha256: m.sha256 };
  };
  const detSpec = spec('pp-ocrv6-det-small');
  const recSpec = spec('pp-ocrv6-rec-small');
  const ORT_DIST = path.join(ROOT, 'packages/js/node_modules/onnxruntime-web/dist');
  const server = await serve([
    ['', MODELS_DIR],
    ['ort/', ORT_DIST],
  ]);
  const base = `http://127.0.0.1:${server.address().port}/`;
  const recBytes = fs.readFileSync(
    ['detection', 'recognition']
      .map((k) => path.join(MODELS_DIR, k, recSpec.file))
      .find((p) => fs.existsSync(p)),
  );
  const charsetValue = extractCharset(
    recBytes.buffer.slice(recBytes.byteOffset, recBytes.byteOffset + recBytes.byteLength),
  );
  const labels = charsetValue.split('\n').filter((s) => s !== '');
  if (!labels.includes(' ')) labels.push(' ');
  const runner = await createOrtRunner({
    det: detSpec,
    rec: recSpec,
    modelPath: base,
    ortWasmPath: '',
    integrity: 'strict',
    modelVersion: 'pp-ocrv6-small-spike',
  });
  await loadGo();
  await globalThis.__ktpInit({
    detect: (payload) => runner.detect(payload),
    recognize: (payload) => runner.recognize(payload),
    charset: labels.join('\n'),
    modelVersion: 'pp-ocrv6-small-spike',
  });
  return {
    recognize: async (png) => {
      const json = await globalThis.__ktpRecognize(new Uint8Array(png));
      return JSON.parse(json);
    },
    close: () => server.close(),
  };
}

// --- ktp-kit 0.4.2 (devDependency of examples/react) -------------------------
// ktp-kit's own CLI (bin/cli.js) runs in Node exactly this way: onnxruntime-web
// and jpeg-js resolved from ktp-kit's pnpm context, model files from
// @ktp-kit/models. Its deps are not hoisted to the workspace root.
function requireFromKtpKit() {
  const entry = createRequire(path.join(ROOT, 'examples/react/package.json')).resolve('ktp-kit');
  // entry is the package main (src/index.js); the package root holds package.json.
  let ktpKitRoot = path.dirname(entry);
  while (!fs.existsSync(path.join(ktpKitRoot, 'package.json'))) {
    const parent = path.dirname(ktpKitRoot);
    if (parent === ktpKitRoot) fail('parity-local: ktp-kit package root not found');
    ktpKitRoot = parent;
  }
  const req = createRequire(path.join(ktpKitRoot, 'bin/cli.js'));
  return {
    ktpKitRoot,
    resolve: (name) => req.resolve(name),
  };
}

async function createKtpkit() {
  const ktpkit = requireFromKtpKit();
  const engineUrl = pathToFileURL(path.join(ktpkit.ktpKitRoot, 'src/index.js')).href;
  const modelsDir = path.dirname(ktpkit.resolve('@ktp-kit/models/package.json'));
  const [{ createKtpReader }, ort, { default: jpeg }] = await Promise.all([
    import(engineUrl),
    import(pathToFileURL(ktpkit.resolve('onnxruntime-web')).href),
    import(pathToFileURL(ktpkit.resolve('jpeg-js')).href),
  ]);
  const engine = createKtpReader({
    ort,
    load: (name) => fs.promises.readFile(path.join(modelsDir, name)),
  });
  return {
    recognize: async (buf) => {
      const {
        width: w,
        height: h,
        data,
      } = jpeg.decode(buf, {
        useTArray: true,
        formatAsRGBA: true,
        maxMemoryUsageInMB: 1024,
      });
      const r = await engine.readImage({ w, h, data });
      return r; // null when no KTP found
    },
    close: () => {},
  };
}

// --- comparison (categories only; values never leave this process) -----------
const norm = (s) =>
  (s ?? '')
    .toUpperCase()
    .replace(/[^0-9A-Z]+/g, ' ')
    .trim();

// Structural NIK check shared by BOTH sides: applied identically to our digits
// and ktp-kit's digits so the comparison is fair. Rule: exactly 16 digits; a
// plausible encoded birth date (day 01-31 for male or 41-71 for female, month
// 01-12, last four digits not 0000); province prefix 11-96. This is the
// structural subset both engines' own validators agree on; it is not the
// region-dataset check (that is ours alone and would be unfair to ktp-kit).
function nikStructurallyValid(digits) {
  if (!/^\d{16}$/.test(digits)) return false;
  const day = Number(digits.slice(6, 8));
  const female = day >= 41 && day <= 71;
  const dayNum = female ? day - 40 : day;
  const month = Number(digits.slice(8, 10));
  return (
    dayNum >= 1 &&
    dayNum <= 31 &&
    month >= 1 &&
    month <= 12 &&
    Number(digits.slice(0, 2)) >= 11 &&
    Number(digits.slice(0, 2)) <= 96 &&
    digits.slice(12) !== '0000'
  );
}
const digitsOnly = (s) => (s ?? '').replace(/\D+/g, '');
function compare(ours, ktpkit) {
  // ours: contract result; ktpkit: reader result or null (no KTP found).
  const f = {};
  let oursOk = 0;
  let ktpkitOk = 0;
  let differCount = 0;
  for (const [oursName, kitName] of SHARED_FIELDS) {
    const oursFr = ours?.fields?.[oursName];
    const oursVal = oursFr?.status === 'ok' ? (oursFr.value ?? '') : null;
    const kitVal = ktpkit ? (ktpkit[kitName] ?? null) : null;
    if (oursVal !== null) oursOk++;
    if (kitVal !== null && kitVal !== '') ktpkitOk++;
    if (oursName === 'nik') continue; // NIK agreement is digit-level; handled below.
    if (oursVal === null && (kitVal === null || kitVal === '')) f[oursName] = 'missing';
    else if (oursVal === null) f[oursName] = 'theirs-only';
    else if (kitVal === null || kitVal === '') f[oursName] = 'ours-only';
    else {
      const same = norm(oursVal) === norm(kitVal);
      f[oursName] = same ? 'match' : 'differ';
      if (!same) differCount++;
    }
  }
  // NIK validity, judged with the same structural rule on both sides. Our
  // status 'invalid' still carries digits, so validity is computed from the
  // digits, never from the status (status is our stricter policy and is
  // reported through the ok counts, not silently equated with validity).
  // Our 'invalid' status still carries the digits it read; 'unreadable' has
  // no value (raw only), so a non-nil value alone marks a reading there.
  const oursNikDigits = digitsOnly(ours?.fields?.nik?.value);
  const kitNikDigits = digitsOnly(ktpkit?.fields?.nik ?? ktpkit?.nik);
  // Field agreement for NIK is about the digits both engines read, not about
  // whether those digits pass either engine's validity policy: an identical
  // structurally invalid reading is agreement on the reading.
  if (oursNikDigits === '' && kitNikDigits === '') f.nik = 'missing';
  else if (oursNikDigits === '') f.nik = 'theirs-only';
  else if (kitNikDigits === '') f.nik = 'ours-only';
  else {
    const same = oursNikDigits === kitNikDigits;
    f.nik = same ? 'match' : 'differ';
    if (!same) differCount++;
  }
  const oursNikOk = nikStructurallyValid(oursNikDigits);
  const kitNikOk = nikStructurallyValid(kitNikDigits);
  // Whether both engines read the same NIK digits (boolean; null when either
  // side has no NIK digits at all). Category-level only: the digits never
  // reach the report.
  const nikDigitsSame =
    oursNikDigits !== '' && kitNikDigits !== '' ? oursNikDigits === kitNikDigits : null;
  return {
    oursOk,
    ktpkitOk,
    differ: differCount,
    nik: { oursNikOk, kitNikOk, nikDigitsSame },
    fields: f,
  };
}

// --- main --------------------------------------------------------------------
async function main() {
  const files = guardSamplesDir();
  guardDeps();
  const holdoutFrom = files.length - 2; // last two samples by sorted filename

  log('parity-local: building engines (models + wasm)...');
  const t0 = Date.now();
  const [ours, ktpkit] = await Promise.all([createOurs(), createKtpkit()]);
  log(`parity-local: engines ready in ${((Date.now() - t0) / 1000).toFixed(1)}s`);

  const report = {
    schemaVersion: 2,
    generatedAt: new Date().toISOString(),
    samples: [],
    gate: { enabled: GATE, passed: true },
  };
  let gateFailed = false;
  for (let i = 0; i < files.length; i++) {
    const buf = fs.readFileSync(path.join(SAMPLES_DIR, files[i]));
    const t = Date.now();
    const oursRes = await ours.recognize(buf);
    const oursMs = Date.now() - t;
    const kitRes = await ktpkit.recognize(buf);
    const kitMs = Date.now() - t - oursMs;
    const { oursOk, ktpkitOk, differ, nik, fields } = compare(oursRes, kitRes);
    const holdout = i >= holdoutFrom;
    if (GATE && oursOk < ktpkitOk) gateFailed = true;
    report.samples.push({
      sample: i,
      holdout,
      ours: { ok: oursOk, nikOk: nik.oursNikOk ? 1 : 0 },
      ktpkit: { ok: ktpkitOk, nikOk: nik.kitNikOk ? 1 : 0 },
      nikDigitsSame: nik.nikDigitsSame,
      differ,
      fields,
    });
    const cats = SHARED_FIELDS.map(([n]) => `${n}=${fields[n]}`).join(' ');
    log(
      `sample ${i}${holdout ? ' [holdout]' : ''}: ours ok=${oursOk} ktp-kit ok=${ktpkitOk} nikOk ${nik.oursNikOk ? 1 : 0}/${nik.kitNikOk ? 1 : 0} nikDigitsSame=${nik.nikDigitsSame} differ=${differ} (${oursMs}ms/${kitMs}ms)`,
    );
    log(`  fields: ${cats}`);
  }
  report.gate.passed = !gateFailed;
  ours.close();
  ktpkit.close();

  const errors = validateReport(report);
  if (errors.length) {
    fail(`parity-local: report schema violation (refusing to write):\n  ${errors.join('\n  ')}`);
  }
  fs.mkdirSync(OUT_DIR, { recursive: true });
  const out = path.join(OUT_DIR, 'parity-report.json');
  fs.writeFileSync(out, `${JSON.stringify(report, null, 2)}\n`);
  log(`parity-local: report written to ${path.relative(ROOT, out)} (gitignored)`);
  if (GATE) {
    log(`parity-local: gate ${gateFailed ? 'FAILED (ours < ktp-kit on some sample)' : 'PASSED'}`);
    process.exit(gateFailed ? 1 : 0);
  }
  process.exit(0);
}

main().catch((e) => {
  fail(`parity-local: ${e?.stack || String(e)}`);
});

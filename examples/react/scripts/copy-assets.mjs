// Copies the self-hosted runtime assets into examples/react/public/ so the
// dev server (and vite build) run with integrity: 'strict', mirroring the
// wiring proven by packages/js/test/browser/ort/:
//   public/wasm/ktp-core.wasm + wasm_exec.js      (Go core, make build)
//   public/wasm/ort/ort-wasm-simd-threaded.jsep.* (ONNX Runtime Web assets)
//   public/models/{detection,recognition}/*.onnx + manifest.json (verified)
//   public/config.json  (SHA-256 of the built ktp-core.wasm)
// public/ is gitignored and fully generated: never edit it by hand.
// Node built-ins only.

import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const APP = path.resolve(HERE, '..');
const ROOT = path.resolve(APP, '../..');
const PUBLIC = path.join(APP, 'public');

const fail = (msg) => {
  console.error(`copy-assets: ${msg}`);
  console.error(
    'copy-assets: from the repo root run `node scripts/fetch-models.mjs` (verified models) and `make build` (wasm core + JS SDK), then retry.',
  );
  process.exit(1);
};

const mustExist = (file) => {
  if (!fs.existsSync(file)) fail(`missing asset: ${path.relative(ROOT, file)}`);
  return file;
};

const sha256 = (file) => createHash('sha256').update(fs.readFileSync(file)).digest('hex');

// onnxruntime-web is resolved through packages/js's dependency graph (same
// trick as packages/js/test/browser/ort/ort-server.mjs); the package does not
// export its package.json, so walk up from its main entry.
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
const ortDist = path.join(ortRoot, 'dist');

const ORT_ASSETS = ['ort-wasm-simd-threaded.jsep.mjs', 'ort-wasm-simd-threaded.jsep.wasm'];
const WASM_ASSETS = ['ktp-core.wasm', 'wasm_exec.js'];

const manifest = JSON.parse(
  fs.readFileSync(mustExist(path.join(ROOT, 'models', 'manifest.json')), 'utf8'),
);
const pick = (id) => {
  const m = manifest.models.find((x) => x.id === id);
  if (!m) fail(`models/manifest.json has no entry ${id}`);
  return m;
};
const det = pick('pp-ocrv6-det-small');
const rec = pick('pp-ocrv6-rec-small');
const models = [
  { spec: det, kind: 'detection', src: mustExist(path.join(ROOT, 'models', det.kind, det.file)) },
  { spec: rec, kind: 'recognition', src: mustExist(path.join(ROOT, 'models', rec.kind, rec.file)) },
];

// Verify every model hash before copying: the app runs integrity: 'strict',
// so a mismatch would fail at runtime anyway; fail here with a clear message.
for (const { spec, src } of models) {
  const actual = sha256(src);
  if (actual !== spec.sha256) {
    fail(
      `SHA-256 mismatch for ${path.relative(ROOT, src)}: manifest ${spec.sha256}, actual ${actual} (re-run \`node scripts/fetch-models.mjs\`)`,
    );
  }
}

fs.rmSync(PUBLIC, { recursive: true, force: true });
fs.mkdirSync(path.join(PUBLIC, 'wasm', 'ort'), { recursive: true });
fs.mkdirSync(path.join(PUBLIC, 'models'), { recursive: true });

for (const name of WASM_ASSETS) {
  fs.copyFileSync(
    mustExist(path.join(ROOT, 'dist', 'wasm', name)),
    path.join(PUBLIC, 'wasm', name),
  );
}
for (const name of ORT_ASSETS) {
  fs.copyFileSync(mustExist(path.join(ortDist, name)), path.join(PUBLIC, 'wasm', 'ort', name));
}
for (const { spec, kind, src } of models) {
  const dir = path.join(PUBLIC, 'models', kind);
  fs.mkdirSync(dir, { recursive: true });
  fs.copyFileSync(src, path.join(dir, spec.file));
}
fs.copyFileSync(
  path.join(ROOT, 'models', 'manifest.json'),
  path.join(PUBLIC, 'models', 'manifest.json'),
);
fs.writeFileSync(
  path.join(PUBLIC, 'config.json'),
  `${JSON.stringify({ wasmSha256: sha256(path.join(PUBLIC, 'wasm', 'ktp-core.wasm')) })}\n`,
);
// ktp-kit assets for the example's opt-in Compare mode. Copied locally from
// the installed npm package by ktp-kit's own CLI (models ship in the
// @ktp-kit/models package): no network at this step, and no network at
// runtime either (same-origin /ktp-kit/ only). Optional: without it the
// example works fine and Compare mode reports the missing assets.
try {
  const exampleRequire = createRequire(path.join(APP, 'package.json'));
  // ktp-kit's exports map does not expose bin/, so locate the package dir by
  // walking up from its resolved main entry (same trick as ORT above).
  let ktpKitRoot = path.dirname(exampleRequire.resolve('ktp-kit'));
  while (ktpKitRoot !== path.dirname(ktpKitRoot)) {
    const pkg = path.join(ktpKitRoot, 'package.json');
    if (fs.existsSync(pkg) && JSON.parse(fs.readFileSync(pkg, 'utf8')).name === 'ktp-kit') {
      break;
    }
    ktpKitRoot = path.dirname(ktpKitRoot);
  }
  const ktpKitCli = path.join(ktpKitRoot, 'bin', 'cli.js');
  execFileSync(process.execPath, [ktpKitCli, 'assets', path.join(PUBLIC, 'ktp-kit')], {
    stdio: 'inherit',
  });
} catch (err) {
  console.warn(
    `copy-assets: skipping ktp-kit assets (${err instanceof Error ? err.message : err}); Compare mode will be unavailable`,
  );
}

console.log('copy-assets: copied to examples/react/public/:');
console.log('  wasm/ktp-core.wasm, wasm/wasm_exec.js');
console.log(`  wasm/ort/${ORT_ASSETS.join(', wasm/ort/')}`);
console.log(
  `  models/${det.kind}/${det.file}, models/${rec.kind}/${rec.file}, models/manifest.json (SHA-256 verified)`,
);

// prepack for ktp-go-models: fetch + verify the model weights (via the repo's
// scripts/fetch-models.mjs as a child process, reusing its redirect/https
// rules instead of copying them) and copy the exact ORT Web assets the SDK's
// worker actually loads into packages/models/assets/ort/. Node built-ins only.
// Fails non-zero with a clear message when the fetch or hash verification fails.
import { spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, '..');
const REPO_ROOT = resolve(PKG_ROOT, '../..');
const FETCH_SCRIPT = join(REPO_ROOT, 'scripts', 'fetch-models.mjs');
const ASSETS_DIR = join(PKG_ROOT, 'assets');
const ORT_DIR = join(ASSETS_DIR, 'ort');
/** The exact ORT asset names the existing ORT browser E2E actually loads
 * (recorded from `make test-ort-browser` with onnxruntime-web 1.26.0: ORT
 * 1.26.0's wasm backend requests the jsep glue + wasm pair). */
const ORT_FILES = ['ort-wasm-simd-threaded.jsep.mjs', 'ort-wasm-simd-threaded.jsep.wasm'];

function fetchModels() {
  const dest = join(PKG_ROOT, 'assets');
  console.log(`prepare-assets: fetching model weights -> ${dest}`);
  const res = spawnSync(process.execPath, [FETCH_SCRIPT, '--dest', dest], {
    stdio: 'inherit',
    cwd: REPO_ROOT,
  });
  if (res.error) {
    throw new Error(`prepare-assets: failed to run scripts/fetch-models.mjs: ${res.error.message}`);
  }
  if (res.status !== 0) {
    throw new Error(
      `prepare-assets: scripts/fetch-models.mjs failed (exit ${res.status}); check the hash verification output above`,
    );
  }
}

function ortDistDir() {
  // Resolve onnxruntime-web through this package's own dependency graph (same
  // pattern as packages/js/test/browser/ort/ort-server.mjs): the package does
  // not export its package.json, so resolve its main entry and walk up to the
  // package root.
  const require = createRequire(join(PKG_ROOT, 'package.json'));
  const entry = require.resolve('onnxruntime-web');
  let root = dirname(entry);
  while (root !== dirname(root)) {
    const pkg = join(root, 'package.json');
    if (
      existsSync(pkg) &&
      JSON.parse(require('node:fs').readFileSync(pkg, 'utf8')).name === 'onnxruntime-web'
    ) {
      break;
    }
    root = dirname(root);
  }
  return join(root, 'dist');
}

function copyOrtAssets() {
  const dist = ortDistDir();
  mkdirSync(ORT_DIR, { recursive: true });
  for (const file of ORT_FILES) {
    const src = join(dist, file);
    if (!existsSync(src)) {
      throw new Error(
        `prepare-assets: ORT asset missing from onnxruntime-web dist: ${file} (looked in ${dist})`,
      );
    }
    copyFileSync(src, join(ORT_DIR, file));
    console.log(`prepare-assets: copied ${file} -> assets/ort/`);
  }
}

fetchModels();
copyOrtAssets();
console.log('prepare-assets: done');

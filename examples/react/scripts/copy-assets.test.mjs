// Task 5 (easy-integration): copy-assets.mjs must produce the exact layout
// the zero-config SDK expects (public/ktp-go/{detection,recognition,ort,
// manifest.json,ktp-core.wasm,wasm_exec.js}) by delegating to the
// `ktp-go assets` CLI, and keep the ktp-kit Compare assets logic.
// Node built-ins only.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, describe, expect, it } from 'vitest';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const APP = path.resolve(HERE, '..');
const SCRIPT = path.join(HERE, 'copy-assets.mjs');
const PUBLIC = path.join(APP, 'public');
const KTP_GO_DIR = path.join(PUBLIC, 'ktp-go');

const sha256 = (file) => createHash('sha256').update(fs.readFileSync(file)).digest('hex');

afterAll(() => {
  // public/ is generated and gitignored; leave the tree in place for the
  // dev server, but the test itself never mutates anything outside it.
});

// Needs the fetched model weights, the built ktp-go-models manifest and the
// built WASM; none exist on a clean checkout (they are gitignored), so the
// suite runs only after `node scripts/fetch-models.mjs`, `make build-wasm`
// and the ktp-go / ktp-go-models builds.
const ROOT = path.resolve(APP, '../..');
const prerequisites = [
  path.join(ROOT, 'packages/models/assets/detection'),
  path.join(ROOT, 'packages/models/dist/manifest.json'),
  path.join(ROOT, 'packages/js/wasm/ktp-core.wasm'),
];
const ready = prerequisites.every((p) => fs.existsSync(p));

describe.skipIf(!ready)('copy-assets.mjs (ktp-go zero-config layout)', () => {
  it('produces public/ktp-go/ with the CLI file set and manifest-verified hashes', () => {
    execFileSync(process.execPath, [SCRIPT], { cwd: APP, stdio: 'pipe' });
    const files = [
      'ktp-core.wasm',
      'wasm_exec.js',
      'manifest.json',
      'detection/PP-OCRv6_det_small.onnx',
      'recognition/PP-OCRv6_rec_small.onnx',
      'ort/ort-wasm-simd-threaded.jsep.mjs',
      'ort/ort-wasm-simd-threaded.jsep.wasm',
    ];
    for (const rel of files) {
      expect(fs.existsSync(path.join(KTP_GO_DIR, rel)), rel).toBe(true);
    }
    // No legacy layout and no config.json: the zero-config path reads only
    // the CLI's output tree.
    expect(fs.existsSync(path.join(PUBLIC, 'config.json'))).toBe(false);
    expect(fs.existsSync(path.join(PUBLIC, 'models'))).toBe(false);
    expect(fs.existsSync(path.join(PUBLIC, 'wasm'))).toBe(false);
    // Manifest hashes match the copied files (strict integrity relies on it).
    const manifest = JSON.parse(fs.readFileSync(path.join(KTP_GO_DIR, 'manifest.json'), 'utf8'));
    expect(manifest.base).toBe('/ktp-go/');
    for (const model of manifest.models) {
      expect(sha256(path.join(KTP_GO_DIR, model.kind, model.file))).toBe(model.sha256);
    }
    // The manifest records no WASM hash (the WASM belongs to ktp-go, which
    // pins it from its own build); CLI copies the packaged bytes exactly,
    // checked by the CLI's own idempotence tests.
  }, 120_000);

  it('is idempotent: the second run skips everything (no rewrites)', () => {
    const mtimes = new Map(
      fs.readdirSync(KTP_GO_DIR, { recursive: true }).map((rel) => {
        const file = path.join(KTP_GO_DIR, rel);
        return [rel, fs.statSync(file).isFile() ? fs.statSync(file).mtimeMs : null];
      }),
    );
    execFileSync(process.execPath, [SCRIPT], { cwd: APP, stdio: 'pipe' });
    for (const [rel, mtime] of mtimes) {
      if (mtime === null) continue;
      expect(fs.statSync(path.join(KTP_GO_DIR, rel)).mtimeMs, rel).toBe(mtime);
    }
  }, 120_000);

  it('keeps the ktp-kit Compare assets', () => {
    expect(fs.existsSync(path.join(PUBLIC, 'ktp-kit', 'sizes.json'))).toBe(true);
  }, 120_000);

  it('keeps unrelated files and skips unchanged ktp-go files', () => {
    // copy-assets must only manage ktp-go/ and ktp-kit/; other files in
    // public/ are app-owned and must survive every run.
    const favicon = path.join(PUBLIC, 'favicon.ico');
    const robots = path.join(PUBLIC, 'robots.txt');
    const wasm = path.join(KTP_GO_DIR, 'ktp-core.wasm');
    fs.writeFileSync(favicon, 'favicon-placeholder');
    fs.writeFileSync(robots, 'User-agent: *\nDisallow:\n');
    const wasmMtime = fs.statSync(wasm).mtimeMs;
    execFileSync(process.execPath, [SCRIPT], { cwd: APP, stdio: 'pipe' });
    expect(fs.readFileSync(favicon, 'utf8')).toBe('favicon-placeholder');
    expect(fs.readFileSync(robots, 'utf8')).toBe('User-agent: *\nDisallow:\n');
    expect(fs.statSync(wasm).mtimeMs).toBe(wasmMtime);
  }, 120_000);

  it('removes stale script-managed directories but not app files', () => {
    // ktp-kit/ is script-managed: the ktp-kit CLI replaces it wholesale, so
    // stale entries inside it must not survive.
    const ktpKitDir = path.join(PUBLIC, 'ktp-kit');
    fs.mkdirSync(path.join(ktpKitDir, 'stale'), { recursive: true });
    fs.writeFileSync(path.join(ktpKitDir, 'stale', 'old.txt'), 'stale');
    execFileSync(process.execPath, [SCRIPT], { cwd: APP, stdio: 'pipe' });
    expect(fs.existsSync(path.join(ktpKitDir, 'stale'))).toBe(false);
    expect(fs.existsSync(path.join(ktpKitDir, 'sizes.json'))).toBe(true);
    expect(fs.existsSync(path.join(PUBLIC, 'favicon.ico'))).toBe(true);
  }, 120_000);
});

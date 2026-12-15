import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync } from 'node:fs';
import { cp, mkdir, mkdtemp, readFile, rm, stat, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

const execFileAsync = promisify(execFile);
const cliPath = resolve(fileURLToPath(new URL('../cli.mjs', import.meta.url)));
const jsPackageDir = resolve(fileURLToPath(new URL('..', import.meta.url)));

/** sha256 of a file, hex. */
async function sha256(path) {
  return createHash('sha256')
    .update(await readFile(path))
    .digest('hex');
}

let workspace;
let modelsDir; // fake "installed ktp-go-models" root

beforeAll(async () => {
  workspace = await mkdtemp(join(tmpdir(), 'ktp-cli-test-'));
  // Build a fake installed ktp-go-models package with the real manifest values.
  const modelsSrc = resolve(jsPackageDir, '../models');
  modelsDir = join(workspace, 'fake-models', 'node_modules', 'ktp-go-models');
  await cp(modelsSrc, modelsDir, {
    recursive: true,
    filter: (src) => !src.includes(join(modelsSrc, 'test')) && !src.includes('node_modules'),
  });
  // Fake installed package: assets + manifest.json at root (like the shipped
  // tarball layout), plus the exports maps the CLI resolves.
  const fakePkg = {
    name: 'ktp-go-models',
    version: '0.1.1',
    type: 'module',
    exports: {
      '.': './dist/index.js',
      './package.json': './package.json',
      './manifest.json': './manifest.json',
    },
  };
  await writeFile(join(modelsDir, 'package.json'), JSON.stringify(fakePkg));
  await mkdir(join(modelsDir, 'dist'), { recursive: true });
  // Manifest at root and in dist (CLI prefers dist, falls back to root).
  const tracked = JSON.parse(
    await readFile(resolve(jsPackageDir, '../../models/manifest.json'), 'utf8'),
  );
  const manifest = {
    schemaVersion: 1,
    base: '/ktp-go/',
    ort: {
      dir: 'ort',
      files: ['ort-wasm-simd-threaded.jsep.mjs', 'ort-wasm-simd-threaded.jsep.wasm'],
    },
    models: (tracked.models ?? []).map((m) => ({
      id: m.id,
      kind: m.kind,
      file: m.file,
      sha256: m.sha256,
      sizeBytes: m.sizeBytes,
    })),
  };
  const manifestJson = JSON.stringify(manifest, null, 2);
  await writeFile(join(modelsDir, 'manifest.json'), manifestJson);
  await writeFile(join(modelsDir, 'dist/manifest.json'), manifestJson);
});

afterAll(async () => {
  await rm(workspace, { recursive: true, force: true });
});

/** Run the CLI with KTP_CLI_MODELS_DIR pointed at the fake package. */
async function runCli(args, env = {}) {
  try {
    const { stdout } = await execFileAsync(process.execPath, [cliPath, ...args], {
      cwd: workspace,
      env: { ...process.env, KTP_CLI_MODELS_DIR: modelsDir, ...env },
    });
    return { code: 0, stdout };
  } catch (error) {
    return { code: error.code ?? 1, stdout: `${error.stdout ?? ''}${error.stderr ?? ''}` };
  }
}

// The CLI copies the real WASM from packages/js/wasm; without a prior
// `make build-wasm` + `pnpm --filter ktp-go build` there is nothing to copy.
const hasWasm = existsSync(
  resolve(dirname(fileURLToPath(import.meta.url)), '../wasm/ktp-core.wasm'),
);

describe.skipIf(!hasWasm)('ktp-go assets CLI', () => {
  it('copies the full asset tree with correct hashes on first run', async () => {
    const out = join(workspace, 'out1');
    const { code, stdout } = await runCli(['assets', out]);
    expect(code).toBe(0);
    expect(stdout).toContain('copied');
    expect(stdout).toContain('ktp-go-models');

    const manifest = JSON.parse(await readFile(join(out, 'manifest.json'), 'utf8'));
    expect(manifest.models).toHaveLength(3);
    // Expected files per plan: wasm pair, detection/, recognition/, ort/, manifest.json.
    const expected = [
      'ktp-core.wasm',
      'wasm_exec.js',
      'detection/PP-OCRv6_det_small.onnx',
      'detection/lcnet100_h_e_bifpn_256_fp32.onnx',
      'recognition/PP-OCRv6_rec_small.onnx',
      'ort/ort-wasm-simd-threaded.jsep.mjs',
      'ort/ort-wasm-simd-threaded.jsep.wasm',
      'manifest.json',
    ];
    for (const rel of expected) {
      const target = join(out, rel);
      const s = await stat(target);
      expect(s.isFile()).toBe(true);
      expect(s.size).toBeGreaterThan(0);
    }
    // Hashes: wasm + models must match sources.
    expect(await sha256(join(out, 'ktp-core.wasm'))).toBe(
      await sha256(join(jsPackageDir, 'wasm/ktp-core.wasm')),
    );
    expect(await sha256(join(out, 'detection/PP-OCRv6_det_small.onnx'))).toBe(
      '090f04abcd9d9a7498bc4ebf677e4cb9bdce1fe4197ddb7e529f1ef44e1ff94f',
    );
    expect(await sha256(join(out, 'recognition/PP-OCRv6_rec_small.onnx'))).toBe(
      '6f327246b50388f3c176ae304bd95767ea6dc0c9ae92153ef8cbe210b3c14884',
    );
    // manifest.json is valid JSON with the three models.
    const manifestOut = JSON.parse(await readFile(join(out, 'manifest.json'), 'utf8'));
    expect(manifestOut.models).toHaveLength(3);
    expect(await sha256(join(out, 'detection/lcnet100_h_e_bifpn_256_fp32.onnx'))).toBe(
      'f4117b786e3a18470f3865c93f3c2bd69d9b998edd60f385574a5c665e79594e',
    );
  });

  it('is idempotent: second run skips everything (no rewrites)', async () => {
    const out = join(workspace, 'out2');
    await runCli(['assets', out]);
    const targets = [
      'ktp-core.wasm',
      'wasm_exec.js',
      'detection/PP-OCRv6_det_small.onnx',
      'detection/lcnet100_h_e_bifpn_256_fp32.onnx',
      'recognition/PP-OCRv6_rec_small.onnx',
      'ort/ort-wasm-simd-threaded.jsep.mjs',
      'ort/ort-wasm-simd-threaded.jsep.wasm',
      'manifest.json',
    ];
    const mtimesBefore = [];
    for (const rel of targets) mtimesBefore.push((await stat(join(out, rel))).mtimeMs);
    const { code, stdout } = await runCli(['assets', out]);
    expect(code).toBe(0);
    expect(stdout).toContain('skipped');
    for (let i = 0; i < targets.length; i++) {
      expect((await stat(join(out, targets[i]))).mtimeMs).toBe(mtimesBefore[i]);
    }
  });

  it('re-copies a corrupted target file', async () => {
    const out = join(workspace, 'out3');
    await runCli(['assets', out]);
    const target = join(out, 'detection/PP-OCRv6_det_small.onnx');
    await writeFile(target, Buffer.from('corrupted'));
    const { code, stdout } = await runCli(['assets', out]);
    expect(code).toBe(0);
    expect(stdout).toContain('copied');
    expect(await sha256(target)).toBe(
      '090f04abcd9d9a7498bc4ebf677e4cb9bdce1fe4197ddb7e529f1ef44e1ff94f',
    );
  });

  it('exits 1 with an actionable message when ktp-go-models is absent', async () => {
    const emptyModels = join(workspace, 'empty');
    const { code, stdout } = await runCli(['assets', join(workspace, 'out4')], {
      KTP_CLI_MODELS_DIR: emptyModels,
    });
    expect(code).toBe(1);
    expect(stdout).toContain('ktp-go-models is not installed');
    expect(stdout).toContain('npm i ktp-go');
    expect(stdout).toContain('--omit=optional');
  });

  it('rejects manifest entries with path separators, .. or absolute paths', async () => {
    // Craft a manifest (via a fake models dir) whose model.file and ort.files
    // contain traversal payloads; the CLI must refuse before any join/copy.
    const badModels = join(workspace, 'bad-models');
    await mkdir(join(badModels, 'dist'), { recursive: true });
    const payloads = [
      '../../etc/passwd',
      '/etc/passwd',
      'C:\\Windows\\system32\\config',
      '..\\..\\win.ini',
      'sub/dir/model.onnx',
      'a/../b.onnx',
    ];
    for (const payload of payloads) {
      const manifest = {
        schemaVersion: 1,
        base: '/ktp-go/',
        ort: { dir: 'ort', files: [payload] },
        models: [{ id: 'det', kind: 'detection', file: payload, sha256: '0'.repeat(64) }],
      };
      await writeFile(join(badModels, 'dist/manifest.json'), JSON.stringify(manifest));
      await writeFile(join(badModels, 'manifest.json'), JSON.stringify(manifest));
      const out = join(workspace, `out-bad-${payloads.indexOf(payload)}`);
      const { code, stdout } = await runCli(['assets', out], { KTP_CLI_MODELS_DIR: badModels });
      expect(code, payload).toBe(1);
      expect(stdout, payload).toContain('bare file name');
      // Nothing was written for the malicious entry.
      expect(existsSync(join(out, 'manifest.json'))).toBe(false);
    }
  });

  it('leaves unrelated files in the target directory untouched', async () => {
    const out = join(workspace, 'out-unrelated');
    await mkdir(out, { recursive: true });
    const sentinel = join(out, 'favicon.ico');
    const robots = join(out, 'robots.txt');
    await writeFile(sentinel, Buffer.from('favicon-bytes'));
    await writeFile(robots, Buffer.from('User-agent: *\nDisallow:\n'));
    const { code } = await runCli(['assets', out]);
    expect(code).toBe(0);
    expect(await readFile(sentinel, 'utf8')).toBe('favicon-bytes');
    expect(await readFile(robots, 'utf8')).toBe('User-agent: *\nDisallow:\n');
  });

  it('defaults the target dir to public/ktp-go relative to cwd', async () => {
    const { code } = await runCli(['assets']);
    expect(code).toBe(0);
    const target = join(workspace, 'public/ktp-go/detection/PP-OCRv6_det_small.onnx');
    expect((await stat(target)).isFile()).toBe(true);
  });
});

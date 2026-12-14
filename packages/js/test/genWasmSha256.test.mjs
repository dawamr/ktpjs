// gen-wasm-sha256.mjs contract: the release `build` (no --allow-missing)
// must fail when the WASM artifact is a placeholder (all-zero SHA-256),
// while `--allow-missing` (pretest/pretypecheck) may write the placeholder.
// The suite replaces packages/js/wasm/ktp-core.wasm temporarily, so it runs
// serially (single thread/fork) to avoid racing the CLI tests that read it.
// Node built-ins only.
import { execFile } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { afterAll, describe, expect, it } from 'vitest';

const execFileAsync = promisify(execFile);
const packageDir = resolve(fileURLToPath(new URL('..', import.meta.url)));
const script = join(packageDir, 'scripts', 'gen-wasm-sha256.mjs');
const wasmPath = join(packageDir, 'wasm', 'ktp-core.wasm');
const outPath = join(packageDir, 'src', 'generated', 'wasmSha256.ts');
const hadWasm = existsSync(wasmPath);

afterAll(async () => {
  // The generated module is gitignored; leave a valid state behind.
  if (!hadWasm) {
    await mkdir(dirname(outPath), { recursive: true });
    await writeFile(outPath, `export const WASM_SHA256 = '${'0'.repeat(64)}';\n`);
  }
});

describe('gen-wasm-sha256.mjs placeholder gate', { sequential: true }, () => {
  it('fails the normal build on an all-zero placeholder WASM', async () => {
    if (!hadWasm) return; // missing WASM already fails without --allow-missing
    // Back up the real artifact, plant an empty (placeholder) file, run the
    // non-allow-missing path, expect exit 1, then restore.
    const backup = await readFile(wasmPath);
    try {
      await writeFile(wasmPath, Buffer.alloc(0));
      let failed = false;
      let stderr = '';
      try {
        await execFileAsync(process.execPath, [script]);
      } catch (error) {
        failed = true;
        stderr = `${error.stderr ?? ''}${error.stdout ?? ''}`;
      }
      expect(failed, 'build must fail on placeholder hash').toBe(true);
      expect(stderr).toContain('placeholder');
      // Nothing was written on failure.
      if (existsSync(outPath)) {
        expect(await readFile(outPath, 'utf8')).not.toContain("'0'.repeat");
      }
    } finally {
      await writeFile(wasmPath, backup);
    }
  });

  it('allows the placeholder with --allow-missing (tests only)', async () => {
    if (!hadWasm) return;
    const backup = await readFile(wasmPath);
    try {
      await writeFile(wasmPath, Buffer.alloc(0));
      await execFileAsync(process.execPath, [script, '--allow-missing']);
      expect(await readFile(outPath, 'utf8')).toContain('0'.repeat(64));
    } finally {
      await writeFile(wasmPath, backup);
    }
  });
});

// Copies the built Go WASM artifacts (from `make build-wasm` output at
// dist/wasm/) into the publishable package so they ship in the tarball
// under wasm/. The copy is gitignored; the source of truth is always the
// freshly built dist/wasm/. Node built-ins only.
import { copyFile, mkdir, stat } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const packageDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const sourceDir = process.env.KTP_WASM_DIR ?? resolve(packageDir, '../../dist/wasm');
const targetDir = join(packageDir, 'wasm');
const files = ['ktp-core.wasm', 'wasm_exec.js'];

await mkdir(targetDir, { recursive: true });
for (const name of files) {
  const from = join(sourceDir, name);
  await copyFile(from, join(targetDir, name));
  const { size } = await stat(join(targetDir, name));
  console.log(`copy-wasm: ${name} ${size} bytes -> ${targetDir}`);
}

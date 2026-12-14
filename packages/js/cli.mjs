#!/usr/bin/env node
// `ktp-go assets [dir]`: copy the runtime assets of the installed packages
// into a web-servable directory (default `public/ktp-go`). Node built-ins
// only; no network: assets come from the installed `ktp-go` and
// `ktp-go-models` packages, never from downloads.
import { createHash } from 'node:crypto';
import { existsSync } from 'node:fs';
import { copyFile, mkdir, readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const packageDir = resolve(dirname(fileURLToPath(import.meta.url)));

function sha256(buffer) {
  return createHash('sha256').update(buffer).digest('hex');
}

/** Resolve the installed ktp-go-models package root, or null when absent. */
function resolveModelsDir() {
  // Test hook: point resolution at a controlled directory. When the
  // directory has no manifest it is treated as "package absent".
  if (process.env.KTP_CLI_MODELS_DIR) {
    const dir = process.env.KTP_CLI_MODELS_DIR;
    const manifestPath = join(dir, 'dist/manifest.json');
    if (!existsSync(manifestPath)) return null;
    return { dir, manifestPath };
  }
  const require = createRequire(import.meta.url);
  try {
    const manifestPath = require.resolve('ktp-go-models/manifest.json');
    // Strip a trailing dist/ so asset paths resolve from the package root.
    const dir = dirname(manifestPath).replace(/[/\\]dist$/, '') || dirname(manifestPath);
    return { dir, manifestPath };
  } catch {
    // The export map may not expose ./manifest.json (older installs): fall
    // back to resolving the package root via package.json and probing both
    // dist/manifest.json and a root manifest.json.
    let pkgJsonPath;
    try {
      pkgJsonPath = require.resolve('ktp-go-models/package.json');
    } catch {
      return null; // package absent: actionable error path
    }
    const root = dirname(pkgJsonPath);
    for (const candidate of [join(root, 'dist/manifest.json'), join(root, 'manifest.json')]) {
      if (existsSync(candidate)) {
        return { dir: root, manifestPath: candidate };
      }
    }
    console.error(
      `ktp-go: ktp-go-models is installed but its manifest is missing (looked in ${root}). Reinstall the package: npm i ktp-go`,
    );
    process.exit(1);
    return null;
  }
}

async function fileSha256(path) {
  return sha256(await readFile(path));
}

/**
 * Copy `source` to `target` atomically (temp file + rename). Returns
 * 'copied' or 'skipped' (target exists with identical SHA-256).
 */
async function copyIfChanged(source, target) {
  const sourceHash = await fileSha256(source);
  let targetHash = null;
  try {
    targetHash = await fileSha256(target);
  } catch {
    // missing target -> copy
  }
  if (targetHash === sourceHash) return 'skipped';
  const temp = `${target}.tmp-${process.pid}-${Date.now()}`;
  await copyFile(source, temp);
  // Verify what we just wrote before renaming it into place.
  if ((await fileSha256(temp)) !== sourceHash) {
    throw new Error(`ktp-go: copy verification failed for ${target}`);
  }
  const { rename } = await import('node:fs/promises');
  await rename(temp, target);
  return 'copied';
}

async function main() {
  const args = process.argv.slice(2);
  const command = args[0];
  if (command !== 'assets' || args.length > 2) {
    console.error('Usage: ktp-go assets [dir]   (default: public/ktp-go)');
    process.exit(command === 'assets' ? 1 : 0);
    return;
  }
  const targetDir = resolve(args[1] ?? 'public/ktp-go');

  const models = resolveModelsDir();
  if (!models) {
    console.error(
      'ktp-go: ktp-go-models is not installed; run `npm i ktp-go` (with models) or pass `--omit=optional` intentionally.',
    );
    process.exit(1);
    return;
  }
  const modelsDir = models.dir;
  const manifestSource = models.manifestPath;

  // Source files: wasm pair from ktp-go, models + ort + manifest from ktp-go-models.
  const entries = [
    { source: join(packageDir, 'wasm/ktp-core.wasm'), target: 'ktp-core.wasm' },
    { source: join(packageDir, 'wasm/wasm_exec.js'), target: 'wasm_exec.js' },
  ];

  // Manifest JSON comes from the package's `./manifest.json` export (shipped
  // in the tarball); assets come from the installed package directory.
  let manifest;
  try {
    manifest = JSON.parse(await readFile(manifestSource, 'utf8'));
  } catch (cause) {
    console.error(`ktp-go: cannot read models manifest at ${manifestSource}: ${String(cause)}`);
    process.exit(1);
    return;
  }
  entries.push({ source: manifestSource, target: 'manifest.json' });

  // Manifest-supplied file names are interpolated into copy paths: validate
  // them like modelLoader.ts does for spec.file (no separators, no '..',
  // absolute paths) before any join, so a tampered manifest cannot escape
  // the target directory. Fail closed before writing anything.
  const validateFileName = (label, file) => {
    if (
      typeof file !== 'string' ||
      file.length === 0 ||
      file.includes('/') ||
      file.includes('\\') ||
      file.includes('..') ||
      resolve(file) === file ||
      /^[a-zA-Z]:/.test(file)
    ) {
      console.error(
        `ktp-go: manifest ${label} ${JSON.stringify(file)} must be a bare file name (no '/', '\\\\' or '..')`,
      );
      process.exit(1);
    }
  };
  for (const model of manifest.models ?? []) {
    validateFileName(`models[].file for ${model.kind}`, model.file);
  }
  for (const file of manifest.ort?.files ?? []) {
    validateFileName('ort.files[] entry', file);
  }

  for (const model of manifest.models ?? []) {
    entries.push({
      source: join(modelsDir, 'assets', model.kind, model.file),
      target: `${model.kind}/${model.file}`,
    });
  }
  for (const file of manifest.ort?.files ?? []) {
    entries.push({
      source: join(modelsDir, 'assets/ort', file),
      target: `ort/${file}`,
    });
  }

  let copied = 0;
  let skipped = 0;
  for (const { source, target } of entries) {
    const targetPath = join(targetDir, target);
    await mkdir(dirname(targetPath), { recursive: true });
    let outcome;
    try {
      outcome = await copyIfChanged(source, targetPath);
    } catch (cause) {
      if (/** missing source */ cause?.code === 'ENOENT') {
        console.error(`ktp-go: source asset missing: ${source}`);
        process.exit(1);
        return;
      }
      throw cause;
    }
    if (outcome === 'copied') copied++;
    else skipped++;
  }

  console.log(
    `ktp-go: assets ready in ${targetDir} (copied ${copied}, skipped ${skipped}) from ktp-go + ktp-go-models`,
  );
}

main().catch((error) => {
  console.error(`ktp-go: ${error?.stack ?? error}`);
  process.exit(1);
});

// Copies the self-hosted runtime assets into examples/react/public/ so the
// dev server (and vite build) run with the SDK's zero-config default:
//   public/ktp-go/  ktp-core.wasm + wasm_exec.js (Go core)
//                   detection/ + recognition/ (manifest-verified ONNX models)
//                   ort/ (ONNX Runtime Web assets)
//                   manifest.json (models manifest: hashes + base)
// The ktp-go file set and the hash verification are owned by the
// `ktp-go assets` CLI (packages/js/cli.mjs): this script delegates to it
// instead of duplicating the copy logic.
//
// ktp-kit assets for the example's opt-in Compare mode are copied locally
// from the installed npm package by ktp-kit's own CLI. Optional: without
// them the example works fine and Compare mode reports the missing assets.
// public/ is gitignored and fully generated: never edit it by hand.
// Node built-ins only.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const APP = path.resolve(HERE, '..');
const ROOT = path.resolve(APP, '../..');
const PUBLIC = path.join(APP, 'public');
const KTP_GO_DIR = path.join(PUBLIC, 'ktp-go');
// The CLI resolves ktp-go-models from its own location, so run the
// workspace copy directly (same script the `ktp-go` bin points at).
const KTP_GO_CLI = path.join(ROOT, 'packages', 'js', 'cli.mjs');
// Remove only the directories this script manages (ktp-go and the legacy
// ktp-kit layout) so a stale legacy tree cannot linger next to the new one,
// while app-owned files in public/ (favicon, robots.txt, ...) survive.
// Keep ktp-go/ intact when it already matches the sources: the CLI's
// idempotence then skips every file (no rewrites), so dev-server rebuilds
// stay cheap and mtimes prove it.
const ktpKitDir = path.join(PUBLIC, 'ktp-kit');
fs.mkdirSync(PUBLIC, { recursive: true });
// Only ktp-kit/ is wiped up front: the ktp-kit CLI replaces its tree
// wholesale. ktp-go/ is NOT removed: the CLI's hash check then skips
// unchanged files, so dev-server rebuilds stay cheap and mtimes prove it.
fs.rmSync(ktpKitDir, { recursive: true, force: true });
// The legacy flat layout (public/wasm/, public/models/, public/config.json)
// was script-managed; remove those leftovers if present.
for (const legacy of ['wasm', 'models', 'config.json']) {
  fs.rmSync(path.join(PUBLIC, legacy), { recursive: true, force: true });
}
fs.mkdirSync(PUBLIC, { recursive: true });
execFileSync(process.execPath, [KTP_GO_CLI, 'assets', KTP_GO_DIR], { stdio: 'inherit' });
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
  fs.rmSync(ktpKitDir, { recursive: true, force: true });
  execFileSync(process.execPath, [ktpKitCli, 'assets', ktpKitDir], {
    stdio: 'inherit',
  });
} catch (err) {
  console.warn(
    `copy-assets: skipping ktp-kit assets (${err instanceof Error ? err.message : err}); Compare mode will be unavailable`,
  );
}
console.log('copy-assets: copied to examples/react/public/:');
console.log(
  '  ktp-go/{ktp-core.wasm, wasm_exec.js, detection/, recognition/, ort/, manifest.json}',
);
console.log('  ktp-kit/ (Compare mode, optional)');

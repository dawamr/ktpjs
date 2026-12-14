import { loadDefaultManifest, wasmSha256 } from './defaultAssets';
import { KtpInitError } from './errors';
import { KtpOcrImpl } from './ktpOcrImpl';
import type { KtpModelSpec, KtpModels, KtpOcr, KtpOcrOptions, ModelsManifest } from './types';

/**
 * Constructs and initializes a KTP OCR instance: spawns the worker, loads
 * the WASM core (integrity-checked in strict mode), and resolves once the
 * worker reports ready. The returned instance is the only public surface;
 * `initialize()` may also be called explicitly for lazy setup.
 *
 * Two call shapes:
 * - Explicit (0.1.x, byte-for-byte unchanged): pass `modelPath`/`models`/
 *   `wasmPath`/`wasmIntegrity`/`integrity`.
 * - Zero-config: no `models` and no `modelPath`. Defaults are resolved from
 *   the installed `ktp-go-models` manifest: `base: '/ktp-go/'`, strict
 *   integrity with the pinned WASM SHA-256, and the det/rec models from the
 *   manifest. `base` overrides the base (only in this shape); combining
 *   `base` with `models`/`modelPath` is contradictory and rejected.
 */
export function createKtpOCR(options?: KtpOcrOptions): Promise<KtpOcr> {
  const opts = options ?? {};
  const explicit = opts.models !== undefined || opts.modelPath !== undefined;
  if (explicit && opts.base !== undefined) {
    // Async rejection keeps the 0.1.x contract; no worker is constructed.
    return Promise.reject(
      new KtpInitError(
        'ktp-go: `base` cannot be combined with `models` or `modelPath`; pass only one shape',
      ),
    );
  }
  const promise = explicit
    ? initialize(new KtpOcrImpl(opts)) // explicit: worker constructed synchronously (0.1.x behavior)
    : resolveOptions(opts).then((resolved) => initialize(new KtpOcrImpl(resolved)));
  return promise;
}

async function initialize(impl: KtpOcrImpl): Promise<KtpOcr> {
  await impl.initialize();
  return impl;
}

function toModelSpec(asset: { file: string; sha256: string }): KtpModelSpec {
  return { file: asset.file, sha256: asset.sha256 };
}

async function resolveOptions(options: KtpOcrOptions): Promise<KtpOcrOptions> {
  const manifest: ModelsManifest = await loadDefaultManifest();
  const base = options.base ?? manifest.base;
  const byId = new Map<string, { file: string; sha256: string }>(
    manifest.models.map((m) => [m.id, { file: m.file, sha256: m.sha256 }]),
  );
  const det = byId.get('pp-ocrv6-det-small');
  const rec = byId.get('pp-ocrv6-rec-small');
  if (!det || !rec) {
    throw new KtpInitError('ktp-go: ktp-go-models manifest is missing det/rec entries');
  }
  const models: KtpModels = { det: toModelSpec(det), rec: toModelSpec(rec) };
  return {
    ...options,
    modelPath: base,
    wasmPath: base,
    // The WASM hash comes from THIS SDK build (generated from the built
    // artifact), never from the models manifest: the WASM belongs to ktp-go.
    wasmIntegrity: { sha256: wasmSha256() },
    integrity: options.integrity ?? 'strict',
    models,
  };
}

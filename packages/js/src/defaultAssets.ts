import { KtpModelLoadError } from './errors';
import { WASM_SHA256 } from './generated/wasmSha256';
import type { ModelsManifest } from './types';

/**
 * Zero-config asset resolution. The model package `ktp-go-models` is an
 * optionalDependency of `ktp-go`, so it may be absent at runtime: the import
 * is dynamic and its failure is converted into an actionable
 * KtpModelLoadError (never a raw module-not-found).
 */

/** SHA-256 of the WASM core this SDK build pins (generated from the built artifact). */
export function wasmSha256(): string {
  return WASM_SHA256;
}
/** Actionable error for the no-models case; names both fixes. */
export function defaultAssetsError(): KtpModelLoadError {
  return new KtpModelLoadError(
    'ktp-go: no models available. Install the model package (`npm i ktp-go`) or pass `models`/`modelPath` explicitly.',
  );
}

/**
 * Loads the manifest from the installed `ktp-go-models` package. Throws
 * `defaultAssetsError()` when the optional dependency is missing.
 */
export async function loadDefaultManifest(): Promise<ModelsManifest> {
  let manifest: ModelsManifest;
  try {
    const models = await import('ktp-go-models');
    manifest = models.MODELS_MANIFEST;
  } catch {
    throw defaultAssetsError();
  }
  if (!manifest || !Array.isArray(manifest.models) || manifest.models.length < 2) {
    throw defaultAssetsError();
  }
  return manifest;
}

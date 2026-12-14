import { assetErrorMessage, isHtmlBody } from './assetErrors';
import { KtpInitError, KtpIntegrityError, KtpModelLoadError } from './errors';

export type IntegrityMode = 'strict' | 'off';

/**
 * Resolves the effective integrity mode: explicit `strict`/`off` wins;
 * otherwise strict when an expected hash was provided (fail closed),
 * off otherwise.
 */
export function resolveIntegrityMode(integrity?: 'strict' | 'off', sha256?: string): IntegrityMode {
  if (integrity === 'off') return 'off';
  if (integrity === 'strict') return 'strict';
  return sha256 !== undefined ? 'strict' : 'off';
}

export interface LoadedWasm {
  bytes: ArrayBuffer;
}

/**
 * Fetches `${wasmPath}ktp-core.wasm` and, in strict mode, verifies its
 * SHA-256 with WebCrypto. The fetch uses `redirect: 'error'` so a
 * compromised host cannot bounce the request off-origin. Strict mode
 * without an expected hash is an init error (never a silent pass); a
 * mismatch is a fail-closed integrity error; `off` skips the check.
 *
 * Integrity scope note: `wasm_exec.js` is executed via `importScripts`
 * BEFORE this check runs and is therefore outside the integrity scope,
 * which covers `ktp-core.wasm` only.
 */
export async function loadWasm(
  wasmPath: string,
  mode: IntegrityMode,
  sha256?: string,
): Promise<LoadedWasm> {
  let response: Response;
  const url = `${wasmPath}ktp-core.wasm`;
  try {
    response = await fetch(url, { redirect: 'error' });
  } catch (cause) {
    throw new KtpModelLoadError(`wasmLoader: failed to fetch ${url}: ${String(cause)}`);
  }
  let bytes: ArrayBuffer;
  try {
    bytes = await response.arrayBuffer();
  } catch (cause) {
    throw new KtpModelLoadError(`wasmLoader: failed to read ${url} body: ${String(cause)}`);
  }
  const html = isHtmlBody(new Uint8Array(bytes));
  if (!response.ok || html) {
    throw new KtpModelLoadError(`wasmLoader: ${assetErrorMessage(url, response, html)}`);
  }
  if (mode === 'off') {
    return { bytes };
  }
  if (sha256 === undefined) {
    throw new KtpInitError('wasmLoader: integrity mode strict requires wasmIntegrity.sha256');
  }
  const actual = await sha256Hex(bytes);
  if (actual !== sha256.trim().toLowerCase()) {
    throw new KtpIntegrityError(
      `wasmLoader: ktp-core.wasm SHA-256 mismatch: expected ${sha256}, got ${actual}`,
    );
  }
  return { bytes };
}

async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

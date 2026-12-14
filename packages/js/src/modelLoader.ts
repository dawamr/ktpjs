import { assetErrorMessage, isHtmlBody } from './assetErrors';
import { KtpInitError, KtpIntegrityError, KtpModelLoadError } from './errors';
import type { IntegrityMode } from './wasmLoader';

export interface ModelSpec {
  file: string;
  sha256?: string;
}

/**
 * Fetches `${basePath}${kind}/${spec.file}` and, in strict mode, verifies its
 * SHA-256 with WebCrypto. `spec.file` is a bare file name: it must not
 * contain '/', '\' or '..' (path traversal / URL escape), and is rejected
 * with KtpModelLoadError before any fetch. Even though it is expected to
 * come from the app's own config, never from an untrusted source, it is
 * interpolated into the URL path and is validated defensively. The fetch uses
 * `redirect: 'error'` so a compromised host cannot bounce the request
 * off-origin. Strict mode without an expected
 * hash is an init error (never a silent pass); a mismatch is a fail-closed
 * integrity error; `off` skips the check.
 */
export async function loadModel(
  basePath: string,
  kind: 'detection' | 'recognition',
  spec: ModelSpec,
  mode: IntegrityMode,
): Promise<ArrayBuffer> {
  if (spec.file.includes('/') || spec.file.includes('\\') || spec.file.includes('..')) {
    throw new KtpModelLoadError(
      `modelLoader: ${kind} spec.file ${JSON.stringify(spec.file)} must be a bare file name (no '/', '\\\\' or '..')`,
    );
  }
  const url = `${basePath}${kind}/${spec.file}`;
  let response: Response;
  try {
    response = await fetch(url, { redirect: 'error' });
  } catch (cause) {
    throw new KtpModelLoadError(`modelLoader: failed to fetch ${url}: ${String(cause)}`);
  }
  const body = await readBody(url, response, 'modelLoader');
  if (response.ok && !body.html) {
    return finalize(url, body.bytes, spec, kind, mode);
  }
  throw new KtpModelLoadError(
    `modelLoader: ${assetErrorMessage(url, response, body.html)}${response.ok ? '' : ` (${response.status} ${response.statusText})`}`,
  );
}

async function readBody(
  url: string,
  response: Response,
  label: string,
): Promise<{ bytes: ArrayBuffer; html: boolean }> {
  let bytes: ArrayBuffer;
  try {
    bytes = await response.arrayBuffer();
  } catch (cause) {
    throw new KtpModelLoadError(`${label}: failed to read ${url} body: ${String(cause)}`);
  }
  const html = isHtmlBody(new Uint8Array(bytes));
  return { bytes, html };
}

async function finalize(
  url: string,
  bytes: ArrayBuffer,
  spec: ModelSpec,
  kind: 'detection' | 'recognition',
  mode: IntegrityMode,
): Promise<ArrayBuffer> {
  if (mode === 'off') {
    return bytes;
  }
  if (spec.sha256 === undefined || spec.sha256 === '') {
    throw new KtpInitError(`modelLoader: integrity mode strict requires ${kind} sha256`);
  }
  const actual = await sha256Hex(bytes);
  const expected = spec.sha256.trim().toLowerCase();
  if (actual !== expected) {
    throw new KtpIntegrityError(
      `modelLoader: ${url} SHA-256 mismatch: expected ${expected}, got ${actual}`,
    );
  }
  return bytes;
}

async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

import { KtpInitError } from './errors';

/**
 * SHA-256 via WebCrypto, with an explicit secure-context guard.
 *
 * `crypto.subtle` only exists in secure contexts (HTTPS, or http://localhost).
 * Over plain HTTP from a LAN IP (e.g. opening the Vite dev server from a
 * phone at http://192.168.x.x:5173) it is `undefined`, and an unguarded
 * `crypto.subtle.digest` call throws a bare TypeError that surfaces as an
 * opaque model-load failure. This guard fails with an actionable message
 * instead. Integrity verification itself is never weakened: strict mode
 * still requires a matching hash; the caller may explicitly opt into
 * `integrity: 'off'` if they accept skipping the check.
 */
export const SECURE_CONTEXT_HINT =
  'crypto.subtle is unavailable because this page is not a secure context. ' +
  'Serve the app over HTTPS (e.g. the example `dev:lan` script) or open it ' +
  'via http://localhost. To skip SHA-256 verification entirely, pass ' +
  "`integrity: 'off'` (not recommended for production).";

export async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) {
    throw new KtpInitError(`WebCrypto unavailable: ${SECURE_CONTEXT_HINT}`);
  }
  const digest = await subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

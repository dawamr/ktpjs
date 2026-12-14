/**
 * Shared message-composition helpers for asset-loading failures. Both loaders
 * (modelLoader.ts, wasmLoader.ts) use these so the actionable hint lives in
 * exactly one place. An asset fetch that returns a 404, any non-OK status, or
 * an HTML body (SPA fallback / wrong `base`) is far more likely to be a
 * missing-asset setup problem than a code bug, so the message tells the user
 * what to run.
 */

/** Hint appended to every asset-loading failure. Keep it one shared string. */
export const ASSET_ERROR_HINT =
  'run `npx ktp-go assets` to copy assets into your public directory and check the `base` option (default `/ktp-go/`)';

/** True when the response body starts (after whitespace) with `<`. */
export function isHtmlBody(bytes: Uint8Array): boolean {
  const view = bytes.subarray(0, 64);
  for (let i = 0; i < view.length; i += 1) {
    const b = view[i];
    if (b === 0x20 || b === 0x09 || b === 0x0a || b === 0x0d) continue;
    return b === 0x3c; // '<'
  }
  return false;
}

/**
 * Composes the error message for a failed asset response: exact URL, HTTP
 * status (when present), HTML indicator, and the actionable hint.
 */
export function assetErrorMessage(url: string, response: Response, html: boolean): string {
  const parts = [url];
  if (response.status !== undefined && response.status !== 0) {
    parts.push(`status ${response.status}${response.statusText ? ` ${response.statusText}` : ''}`);
  }
  if (html) {
    parts.push('HTML');
  }
  parts.push(ASSET_ERROR_HINT);
  return parts.join(' ');
}

import { KtpOcrImpl } from './ktpOcrImpl';
import type { KtpOcr, KtpOcrOptions } from './types';

/**
 * Constructs and initializes a KTP OCR instance: spawns the worker, loads
 * the WASM core (integrity-checked in strict mode), and resolves once the
 * worker reports ready. The returned instance is the only public surface;
 * `initialize()` may also be called explicitly for lazy setup.
 */
export async function createKtpOCR(options: KtpOcrOptions): Promise<KtpOcr> {
  const impl = new KtpOcrImpl(options);
  await impl.initialize();
  return impl;
}

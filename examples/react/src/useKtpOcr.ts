import { createKtpOCR, type KtpOcr } from 'ktp-go';
import { useEffect, useRef, useState } from 'react';

export type InitPhase = 'initializing' | 'ready' | 'error';

/**
 * Owns the single SDK instance for the app (one instance per worker).
 * StrictMode-safe: the effect's cleanup aborts in-flight init and disposes
 * the instance, so the double-invoked effect never leaks a worker.
 *
 * Zero-config: the SDK resolves every asset (models, WASM, ORT runtime)
 * from the installed `ktp-go-models` manifest at the default base
 * `/ktp-go/`; only the abort signal is passed.
 */
export function useKtpOcr(): {
  phase: InitPhase;
  initMs: number | null;
  error: Error | null;
  ocrRef: React.RefObject<KtpOcr | null>;
} {
  const [phase, setPhase] = useState<InitPhase>('initializing');
  const [initMs, setInitMs] = useState<number | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const ocrRef = useRef<KtpOcr | null>(null);

  useEffect(() => {
    let disposed = false;
    const controller = new AbortController();
    (async () => {
      try {
        const t0 = performance.now();
        const ocr = await createKtpOCR({ signal: controller.signal });
        if (disposed) {
          ocr.dispose();
          return;
        }
        ocrRef.current = ocr;
        setInitMs(Math.round(performance.now() - t0));
        setPhase('ready');
      } catch (cause) {
        if (!disposed) {
          setError(cause instanceof Error ? cause : new Error(String(cause)));
          setPhase('error');
        }
      }
    })();
    return () => {
      disposed = true;
      controller.abort();
      ocrRef.current?.dispose();
      ocrRef.current = null;
    };
  }, []);

  return { phase, initMs, error, ocrRef };
}

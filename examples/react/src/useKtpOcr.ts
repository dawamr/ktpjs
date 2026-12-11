import { createKtpOCR, type KtpOcr } from '@internal/ktp-ocr';
import { useEffect, useRef, useState } from 'react';

export type InitPhase = 'initializing' | 'ready' | 'error';

/**
 * Owns the single SDK instance for the app (one instance per worker).
 * StrictMode-safe: the effect's cleanup aborts in-flight init and disposes
 * the instance, so the double-invoked effect never leaks a worker.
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
        const [manifestRes, configRes] = await Promise.all([
          fetch('/models/manifest.json'),
          fetch('/config.json'),
        ]);
        if (!manifestRes.ok)
          throw new Error(`models/manifest.json fetch failed: ${manifestRes.status}`);
        if (!configRes.ok) throw new Error(`config.json fetch failed: ${configRes.status}`);
        const manifest = await manifestRes.json();
        const { wasmSha256 } = await configRes.json();
        const pick = (id: string) => {
          const m = manifest.models.find((x: { id: string }) => x.id === id);
          if (!m) throw new Error(`manifest entry ${id} missing`);
          return { file: m.file as string, sha256: m.sha256 as string };
        };
        if (disposed) return;
        const t0 = performance.now();
        const ocr = await createKtpOCR({
          modelPath: '/models/',
          wasmPath: '/wasm/',
          integrity: 'strict',
          wasmIntegrity: { sha256: wasmSha256 },
          signal: controller.signal,
          models: {
            det: pick('pp-ocrv6-det-small'),
            rec: pick('pp-ocrv6-rec-small'),
            modelVersion: 'pp-ocrv6-small-spike',
          },
        });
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

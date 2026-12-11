// ktp-kit engine wrapper for the example's Compare mode. Strictly opt-in:
// ktp-kit is dynamically imported on first use, so nothing of it loads until
// the user enables the compare toggle.
//
// Verified by reading the installed 0.4.2 source (engine.js / reader.js):
// the only network calls are downloads of ktp-kit's own asset files from the
// configured `base` URL (self-hosted here at /ktp-kit/, copied from the npm
// package by scripts/copy-assets.mjs, no download-time network). The image
// and the field values never leave the page; nothing is uploaded. ktp-kit
// stores only its model files in the browser Cache API under 'ktp-kit-v8'
// (clearable below); card images and field values are never stored.
import type { KtpFieldName } from '@internal/ktp-ocr';
import { extraKtpKitFields, type KtpKitRaw, ktpKitFlags, mapKtpKitFields } from './mapping';

export interface RgbaImage {
  w: number;
  h: number;
  data: Uint8ClampedArray;
}

export interface KtpKitOutcome {
  fields: Record<KtpFieldName, string | null> | null;
  extras: Array<{ name: string; value: string | null }>;
  flags: Array<{ field: string; reasons: string[] }>;
  ktpScore: number | null;
  ms: number | null;
  error: string | null;
}

interface KtpKitReader {
  preload: (onProgress?: (p: { loaded: number; total: number }) => void) => Promise<unknown>;
  readImage: (
    img: RgbaImage,
    onStep?: (step: string) => void,
  ) => Promise<Record<string, unknown> | null>;
  clearCache: () => Promise<boolean>;
}

export const KTPKIT_BASE = '/ktp-kit/';

/** Whether the self-hosted ktp-kit assets were copied into public/. */
export async function checkKtpKitAssets(): Promise<boolean> {
  try {
    const res = await fetch(`${KTPKIT_BASE}sizes.json`, { cache: 'no-store' });
    return res.ok;
  } catch {
    return false;
  }
}

let readerPromise: Promise<KtpKitReader> | null = null;

function getReader(): Promise<KtpKitReader> {
  readerPromise ??= (async () => {
    const [engine, ort] = await Promise.all([import('ktp-kit/engine'), import('ktp-kit/ort')]);
    return engine.createKtpReader({ base: KTPKIT_BASE, ort }) as unknown as KtpKitReader;
  })();
  return readerPromise;
}

/** Decode the picked file to RGBA pixels (in memory only). */
export async function decodeToRgba(file: File): Promise<RgbaImage> {
  const bitmap = await createImageBitmap(file);
  const { width: w, height: h } = bitmap;
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) {
    bitmap.close();
    throw new Error('canvas 2d context unavailable');
  }
  ctx.drawImage(bitmap, 0, 0);
  const data = ctx.getImageData(0, 0, w, h).data;
  bitmap.close();
  return { w, h, data };
}

/** Run ktp-kit on the picked image. Never throws: failures land in `error`. */
export async function readKtpKit(
  file: File,
  onStep?: (step: string) => void,
): Promise<KtpKitOutcome> {
  const empty: KtpKitOutcome = {
    fields: null,
    extras: [],
    flags: [],
    ktpScore: null,
    ms: null,
    error: null,
  };
  try {
    const reader = await getReader();
    const img = await decodeToRgba(file);
    const t0 = performance.now();
    const raw = (await reader.readImage(img, onStep)) as KtpKitRaw | null;
    const ms = Math.round(performance.now() - t0);
    if (!raw) {
      return { ...empty, ms, error: 'ktp-kit found nothing it could read (returned null).' };
    }
    const info = raw.info;
    const score =
      typeof info === 'object' && info !== null && 'ktp_score' in info
        ? (info as { ktp_score: unknown }).ktp_score
        : null;
    return {
      fields: mapKtpKitFields(raw),
      extras: extraKtpKitFields(raw),
      flags: ktpKitFlags(raw),
      ktpScore: typeof score === 'number' ? score : null,
      ms,
      error: null,
    };
  } catch (cause) {
    return {
      ...empty,
      error: cause instanceof Error ? `${cause.name}: ${cause.message}` : String(cause),
    };
  }
}

/** Remove ktp-kit's cached model files (Cache API 'ktp-kit-v8'). */
export async function clearKtpKitCache(): Promise<boolean> {
  const reader = await getReader();
  return reader.clearCache();
}

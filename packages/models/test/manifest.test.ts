import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { DEFAULT_BASE, MODELS_MANIFEST, resolveAssetPath } from '../src/index';

/** The tracked models/manifest.json, read from disk so the generated manifest
 * cannot drift from it. */
const tracked = JSON.parse(
  readFileSync(join(import.meta.dirname, '..', '..', '..', 'models', 'manifest.json'), 'utf8'),
) as { models: Array<{ id: string; sha256: string; sizeBytes: number }> };

/** The exact ORT asset names the existing ORT browser E2E actually loads
 * (recorded from `make test-ort-browser` with onnxruntime-web 1.26.0:
 * ORT 1.26.0's wasm backend requests the jsep glue + wasm pair). */
const ORT_FILES = ['ort-wasm-simd-threaded.jsep.mjs', 'ort-wasm-simd-threaded.jsep.wasm'];

const HEX64 = /^[0-9a-f]{64}$/;

describe('MODELS_MANIFEST', () => {
  it('has schemaVersion 1 and the default base', () => {
    expect(MODELS_MANIFEST.schemaVersion).toBe(1);
    expect(MODELS_MANIFEST.base).toBe('/ktp-go/');
  });

  it('contains both manifest entries with 64-hex sha256 and positive sizes matching models/manifest.json', () => {
    expect(MODELS_MANIFEST.models.map((m) => m.id)).toEqual([
      'pp-ocrv6-det-small',
      'pp-ocrv6-rec-small',
    ]);
    for (const entry of MODELS_MANIFEST.models) {
      expect(entry.sha256).toMatch(HEX64);
      expect(entry.sizeBytes).toBeGreaterThan(0);
      const trackedEntry = tracked.models.find((m) => m.id === entry.id);
      expect(trackedEntry).toBeDefined();
      expect(entry.sha256).toBe(trackedEntry?.sha256);
      expect(entry.sizeBytes).toBe(trackedEntry?.sizeBytes);
    }
  });

  it('does not embed a WASM hash (the WASM core belongs to ktp-go, which pins it from its own build)', () => {
    expect(MODELS_MANIFEST).not.toHaveProperty('wasm');
  });

  it('lists the exact ORT asset names loaded by the existing ORT E2E', () => {
    expect(MODELS_MANIFEST.ort.dir).toBe('ort');
    expect(MODELS_MANIFEST.ort.files).toEqual(ORT_FILES);
  });
});

describe('resolveAssetPath', () => {
  it('returns the detection path under the default base', () => {
    const det = MODELS_MANIFEST.models.find((m) => m.kind === 'detection');
    if (!det) throw new Error('detection entry missing');
    expect(resolveAssetPath(det)).toBe('/ktp-go/detection/PP-OCRv6_det_small.onnx');
  });

  it('returns the recognition path under the default base', () => {
    const rec = MODELS_MANIFEST.models.find((m) => m.kind === 'recognition');
    if (!rec) throw new Error('recognition entry missing');
    expect(resolveAssetPath(rec)).toBe('/ktp-go/recognition/PP-OCRv6_rec_small.onnx');
  });
});

describe('DEFAULT_BASE', () => {
  it('is the default asset base', () => {
    expect(DEFAULT_BASE).toBe('/ktp-go/');
  });
});

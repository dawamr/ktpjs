// Task 7 (tilted-photo alignment): the DocAligner lcnet100 fp32 corner
// entry in the tracked models/manifest.json. This file pins the entry
// shape so it cannot drift silently; the full SHA-256 is measured from the
// official DocsaidLab 1.1.1 GitHub release download.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const root = new URL('../..', import.meta.url).pathname;
const manifest = JSON.parse(readFileSync(join(root, 'models', 'manifest.json'), 'utf8')) as {
  models: Array<{
    id: string;
    kind: string;
    version: string;
    url: string;
    file: string;
    sha256: string;
    sizeBytes: number;
    license: string;
    inputSpec: string;
    outputSpec: string;
    provenance?: Record<string, unknown>;
  }>;
};

const CORNER_ID = 'docaligner-lcnet100-corners';
const SHA256 = 'f4117b786e3a18470f3865c93f3c2bd69d9b998edd60f385574a5c665e79594e';
const SIZE = 4767987;

describe('docaligner-lcnet100-corners manifest entry', () => {
  const entry = manifest.models.find((m) => m.id === CORNER_ID);

  it('exists exactly once', () => {
    expect(manifest.models.filter((m) => m.id === CORNER_ID)).toHaveLength(1);
    expect(entry).toBeDefined();
  });

  it('is a corner-detection model with the official DocsaidLab 1.1.1 release URL', () => {
    expect(entry?.kind).toBe('detection');
    expect(entry?.version).toBe('docaligner-1.1.1');
    expect(entry?.url).toBe(
      'https://github.com/DocsaidLab/DocAligner/releases/download/1.1.1/lcnet100_h_e_bifpn_256_fp32.onnx',
    );
    expect(entry?.file).toBe('lcnet100_h_e_bifpn_256_fp32.onnx');
  });

  it('pins the official fp32 weights SHA-256 and byte size', () => {
    expect(entry?.sha256).toBe(SHA256);
    expect(entry?.sizeBytes).toBe(SIZE);
    expect(entry?.license).toBe('Apache-2.0');
  });

  it('declares the corner tensor specs [1,3,256,256] -> [1,4,128,128]', () => {
    expect(entry?.inputSpec).toBe('float32[1,3,256,256]; RGB [0,1]');
    expect(entry?.outputSpec).toBe('float32[1,4,128,128]; corner heatmaps TL,TR,BR,BL');
  });

  it('carries provenance with the unconfirmed watermark and MIDV data-license risk', () => {
    const prov = entry?.provenance as
      | {
          source: string;
          licenseUrl: string;
          watermark: string;
          trainingData: string;
          trainingDataLicense: string;
          notes?: string;
        }
      | undefined;
    expect(prov).toBeDefined();
    expect(prov?.source).toBe('https://github.com/DocsaidLab/DocAligner (release 1.1.1)');
    expect(prov?.licenseUrl).toBe('https://docsaid.org/en/licensing');
    // Owner confirmation of watermark status is still open: never claim it.
    expect(prov?.watermark).toBe('belum dikonfirmasi pemilik');
    expect(prov?.trainingData).toMatch(/MIDV/);
    // No sign-off may be claimed anywhere in the entry.
    expect(JSON.stringify(entry)).not.toMatch(/sign[- ]?off(ed)?\s*[:=]/i);
    expect(JSON.stringify(entry)).not.toMatch(/approved|cleared|resolved/i);
  });
});

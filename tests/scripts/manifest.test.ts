import { execFileSync } from 'node:child_process';
import { describe, expect, it } from 'vitest';
import { validateManifest } from '../../scripts/lib/manifest.mjs';

const validEntry = {
  id: 'det-ppocr-v1',
  kind: 'detection',
  version: '1.0.0',
  url: 'https://models.example.com/det-ppocr-v1.onnx',
  file: 'det-ppocr-v1.onnx',
  sha256: 'a'.repeat(64),
  sizeBytes: 1024,
  license: 'Apache-2.0',
  inputSpec: 'float32[1,3,640,640]',
  outputSpec: 'float32[1,1,640,640]',
};

function manifest(entries) {
  return { schemaVersion: 1, models: entries };
}

describe('validateManifest', () => {
  it('accepts an empty manifest', () => {
    const r = validateManifest(manifest([]));
    expect(r.ok).toBe(true);
    expect(r.errors).toEqual([]);
  });

  it('accepts a valid entry', () => {
    const r = validateManifest(manifest([validEntry]));
    expect(r.ok).toBe(true);
    expect(r.errors).toEqual([]);
  });

  it('rejects a missing sha256', () => {
    const e = { ...validEntry };
    delete e.sha256;
    expect(validateManifest(manifest([e])).ok).toBe(false);
  });

  it('rejects a non-64-hex sha256', () => {
    for (const sha256 of ['abc', 'g'.repeat(64), `${'a'.repeat(63)} `]) {
      const r = validateManifest(manifest([{ ...validEntry, sha256 }]));
      expect(r.ok, `sha256=${JSON.stringify(sha256)}`).toBe(false);
    }
  });

  it('rejects a non-https URL', () => {
    const r = validateManifest(
      manifest([{ ...validEntry, url: 'http://models.example.com/x.onnx' }]),
    );
    expect(r.ok).toBe(false);
  });

  it('rejects a file containing ..', () => {
    const r = validateManifest(manifest([{ ...validEntry, file: '../evil.onnx' }]));
    expect(r.ok).toBe(false);
  });

  it('rejects an absolute file path', () => {
    const r = validateManifest(manifest([{ ...validEntry, file: '/etc/evil.onnx' }]));
    expect(r.ok).toBe(false);
  });

  it('rejects an unknown kind', () => {
    const r = validateManifest(manifest([{ ...validEntry, kind: 'classifier' }]));
    expect(r.ok).toBe(false);
  });

  it('rejects duplicate ids', () => {
    const r = validateManifest(manifest([validEntry, { ...validEntry, file: 'other.onnx' }]));
    expect(r.ok).toBe(false);
  });
});

describe('fetch-models.mjs --dry-run', () => {
  it('exits 0 on the empty committed manifest and prints "0 models"', () => {
    const out = execFileSync('node', ['scripts/fetch-models.mjs', '--dry-run'], {
      cwd: new URL('../..', import.meta.url).pathname,
      encoding: 'utf8',
    });
    expect(out).toMatch(/0 models/);
  });
});

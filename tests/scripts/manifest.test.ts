import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { mkdir, mkdtemp, readdir, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { fetchOne } from '../../scripts/fetch-models.mjs';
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

  it('rejects a nested file path', () => {
    for (const file of ['sub/evil.onnx', 'sub\\evil.onnx', 'a/b/c.onnx']) {
      const r = validateManifest(manifest([{ ...validEntry, file }]));
      expect(r.ok, `file=${JSON.stringify(file)}`).toBe(false);
    }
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

  it('accepts a valid provenance block', () => {
    const r = validateManifest(
      manifest([
        {
          ...validEntry,
          provenance: {
            source: 'https://example.com/model',
            licenseUrl: 'https://example.com/license',
            watermark: 'belum dikonfirmasi pemilik',
            trainingData: 'synthetic',
            trainingDataLicense: 'unverified',
          },
        },
      ]),
    );
    expect(r.ok).toBe(true);
  });

  it('rejects a provenance watermark that claims confirmation', () => {
    const r = validateManifest(
      manifest([
        {
          ...validEntry,
          provenance: {
            source: 'https://example.com/model',
            licenseUrl: 'https://example.com/license',
            watermark: 'watermark-free (confirmed)',
            trainingData: 'synthetic',
            trainingDataLicense: 'unverified',
          },
        },
      ]),
    );
    expect(r.ok).toBe(false);
  });

  it('rejects a provenance block missing required keys', () => {
    const r = validateManifest(
      manifest([{ ...validEntry, provenance: { source: 'https://example.com/model' } }]),
    );
    expect(r.ok).toBe(false);
  });
});

describe('fetch-models.mjs --dry-run', () => {
  it('exits 0 on the committed manifest and prints "3 models"', () => {
    const out = execFileSync('node', ['scripts/fetch-models.mjs', '--dry-run'], {
      cwd: new URL('../..', import.meta.url).pathname,
      encoding: 'utf8',
    });
    expect(out).toMatch(/3 models/);
  });
});

describe('committed models/manifest.json (spike entries)', () => {
  const root = new URL('../..', import.meta.url).pathname;
  const entries = JSON.parse(readFileSync(join(root, 'models', 'manifest.json'), 'utf8')).models;

  it('has exactly the two spike ids plus the corner entry', () => {
    expect(entries.map((e) => e.id).sort()).toEqual([
      'docaligner-lcnet100-corners',
      'pp-ocrv6-det-small',
      'pp-ocrv6-rec-small',
    ]);
  });

  for (const [id, prefix] of [
    ['pp-ocrv6-det-small', '090f04ab'],
    ['pp-ocrv6-rec-small', '6f327246'],
  ]) {
    const e = entries.find((m) => m.id === id);
    it(`${id} matches the spike shape`, () => {
      expect(e).toBeDefined();
      expect(e.url).toMatch(
        /^https:\/\/www\.modelscope\.cn\/models\/RapidAI\/RapidOCR\/resolve\/v3\.10\.0\/onnx\/PP-OCRv6\//,
      );
      expect(e.file).toMatch(/^[\w.-]+\.onnx$/);
      expect(e.sha256).toMatch(/^[0-9a-f]{64}$/);
      expect(e.sha256.startsWith(prefix)).toBe(true);
      expect(Number.isInteger(e.sizeBytes)).toBe(true);
      expect(e.sizeBytes).toBeGreaterThan(0);
      expect(e.license).toBe('Apache-2.0');
      expect(e.version).toBe('rapidocr-v3.10.0-ppocrv6-small');
    });
  }

  it('det entry specs match', () => {
    const e = entries.find((m) => m.id === 'pp-ocrv6-det-small');
    expect(e.kind).toBe('detection');
    expect(e.url.endsWith('/PP-OCRv6_det_small.onnx')).toBe(true);
    expect(e.file).toBe('PP-OCRv6_det_small.onnx');
    expect(e.inputSpec).toBe('float32[1,3,H,W]; H and W multiples of 32');
    expect(e.outputSpec).toBe('float32[1,1,H,W] probability map');
  });

  it('rec entry specs match', () => {
    const e = entries.find((m) => m.id === 'pp-ocrv6-rec-small');
    expect(e.kind).toBe('recognition');
    expect(e.url.endsWith('/PP-OCRv6_rec_small.onnx')).toBe(true);
    expect(e.file).toBe('PP-OCRv6_rec_small.onnx');
    expect(e.inputSpec).toBe('float32[N,3,48,W]');
    expect(e.outputSpec).toBe('float32[N,T,18710]; T=W/8');
  });
});

describe('fetchOne', () => {
  const body = Buffer.from('fake model bytes');
  const entry = {
    id: 'det-ppocr-v1',
    kind: 'detection',
    url: 'https://models.example.com/det-ppocr-v1.onnx',
    file: 'det-ppocr-v1.onnx',
    sha256: createHash('sha256').update(body).digest('hex'),
    sizeBytes: body.length,
  };

  function fakeFetch(res, captured = []) {
    return async (url, init) => {
      captured.push({ url, init });
      return res;
    };
  }

  function res({ status = 200, ok = status < 400, data = body, location = null } = {}) {
    return {
      ok,
      status,
      headers: { get: (name) => (name.toLowerCase() === 'location' ? location : null) },
      arrayBuffer: async () =>
        data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength),
    };
  }

  async function makeDir() {
    return mkdtemp(join(tmpdir(), 'fetch-models-test-'));
  }

  it('rejects an HTTP error status', async () => {
    const dir = await makeDir();
    await expect(
      fetchOne(entry, { fetchImpl: fakeFetch(res({ status: 404, ok: false })), destDir: dir }),
    ).rejects.toThrow(/HTTP 404/);
  });

  it('follows a 302 to a https CDN and still verifies the hash', async () => {
    const dir = await makeDir();
    const captured = [];
    const fetchImpl = async (url) => {
      captured.push(url);
      return url === entry.url
        ? res({ status: 302, ok: false, location: 'https://cdn.example.com/det.onnx' })
        : res();
    };
    const logs = [];
    await fetchOne(entry, { fetchImpl, destDir: dir, log: (m) => logs.push(m) });
    const dest = join(dir, 'detection', entry.file);
    expect(await readFile(dest)).toEqual(body);
    expect(captured).toEqual([entry.url, 'https://cdn.example.com/det.onnx']);
    expect(logs[0]).toMatch(/fetched det-ppocr-v1/);
  });

  it('refuses a redirect that downgrades to http://', async () => {
    const dir = await makeDir();
    const fetchImpl = async (url) =>
      url === entry.url
        ? res({ status: 302, ok: false, location: 'http://cdn.example.com/det.onnx' })
        : res();
    await expect(fetchOne(entry, { fetchImpl, destDir: dir })).rejects.toThrow(
      /non-https redirect/,
    );
    expect(await readdir(join(dir, 'detection'))).toEqual([]);
  });

  it('fails closed on the 6th redirect hop', async () => {
    const dir = await makeDir();
    let hops = 0;
    const fetchImpl = async () => {
      hops++;
      return res({ status: 302, ok: false, location: `https://hop${hops}.example.com/x` });
    };
    await expect(fetchOne(entry, { fetchImpl, destDir: dir })).rejects.toThrow(
      /too many redirects/,
    );
    expect(hops).toBe(6); // 5 followed, the 6th fails closed
    expect(await readdir(join(dir, 'detection'))).toEqual([]);
  });

  it('rejects a redirect to a 404', async () => {
    const dir = await makeDir();
    const fetchImpl = async (url) =>
      url === entry.url
        ? res({ status: 302, ok: false, location: 'https://cdn.example.com/missing.onnx' })
        : res({ status: 404, ok: false });
    await expect(fetchOne(entry, { fetchImpl, destDir: dir })).rejects.toThrow(/HTTP 404/);
    expect(await readdir(join(dir, 'detection'))).toEqual([]);
  });

  it('rejects a hash mismatch after a redirect and writes nothing', async () => {
    const dir = await makeDir();
    const bad = Buffer.alloc(body.length, 0x58);
    const fetchImpl = async (url) =>
      url === entry.url
        ? res({ status: 302, ok: false, location: 'https://cdn.example.com/det.onnx' })
        : res({ data: bad });
    await expect(fetchOne(entry, { fetchImpl, destDir: dir })).rejects.toThrow(/sha256 mismatch/);
    expect(await readdir(join(dir, 'detection'))).toEqual([]);
  });

  it('rejects a redirect without a Location header', async () => {
    const dir = await makeDir();
    const fetchImpl = async () => res({ status: 302, ok: false, location: null });
    await expect(fetchOne(entry, { fetchImpl, destDir: dir })).rejects.toThrow(
      /without a Location header/,
    );
  });

  it('rejects a size mismatch before hashing', async () => {
    const dir = await makeDir();
    await expect(
      fetchOne(
        { ...entry, sizeBytes: body.length + 1 },
        { fetchImpl: fakeFetch(res()), destDir: dir },
      ),
    ).rejects.toThrow(/size mismatch/);
    expect(await readdir(join(dir, 'detection'))).toEqual([]);
  });

  it('leaves an existing verified file untouched on hash mismatch', async () => {
    const dir = await makeDir();
    const dest = join(dir, 'detection', entry.file);
    await mkdir(dirname(dest), { recursive: true });
    await writeFile(dest, 'verified');
    const bad = Buffer.alloc(body.length, 0x58);
    await expect(
      fetchOne(entry, { fetchImpl: fakeFetch(res({ data: bad })), destDir: dir }),
    ).rejects.toThrow(/sha256 mismatch/);
    expect(await readFile(dest, 'utf8')).toBe('verified');
    // no temp files left behind
    expect(await readdir(join(dir, 'detection'))).toEqual([entry.file]);
  });

  it('writes the file with the right content on a good download', async () => {
    const dir = await makeDir();
    const logs = [];
    const captured = [];
    await fetchOne(entry, {
      fetchImpl: fakeFetch(res(), captured),
      destDir: dir,
      log: (m) => logs.push(m),
    });
    const dest = join(dir, 'detection', entry.file);
    expect(await readFile(dest)).toEqual(body);
    expect(logs[0]).toMatch(/fetched det-ppocr-v1/);
  });

  it('propagates an HTTP error status', async () => {
    const dir = await makeDir();
    await expect(
      fetchOne(entry, { fetchImpl: fakeFetch(res({ status: 404, ok: false })), destDir: dir }),
    ).rejects.toThrow(/HTTP 404/);
  });
});

import { execFileSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { validateManifest } from '../../scripts/lib/manifest.mjs';
import { fetchOne } from '../../scripts/fetch-models.mjs';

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

  function res({ status = 200, ok = status < 400, data = body, headers = {} } = {}) {
    return {
      ok,
      status,
      arrayBuffer: async () =>
        data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength),
    };
  }

  async function makeDir() {
    return mkdtemp(join(tmpdir(), 'fetch-models-test-'));
  }

  it('rejects a redirect to http:// via redirect: error', async () => {
    const captured = [];
    const dir = await makeDir();
    // Real fetch with redirect: 'error' refuses to follow cross-origin
    // downgrades; simulate by returning the redirect response it would
    // have refused, and assert the option was requested.
    await expect(
      fetchOne(
        entry,
        { fetchImpl: fakeFetch(res({ status: 302, ok: false }), captured), destDir: dir },
      ),
    ).rejects.toThrow(/HTTP 302/);
    expect(captured[0].init).toMatchObject({ redirect: 'error' });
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

import { execFileSync } from 'node:child_process';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

describe('license-inventory.mjs', () => {
  it('renders the manifest models into an injectable output path', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'license-inventory-test-'));
    const out = join(dir, 'LICENSES.md');
    try {
      execFileSync('node', ['scripts/license-inventory.mjs'], {
        cwd: new URL('../..', import.meta.url).pathname,
        encoding: 'utf8',
        env: { ...process.env, LICENSES_OUT: out },
      });
      const md = await readFile(out, 'utf8');
      expect(md).toContain('## Models (manifest)');
      expect(md).toContain('pp-ocrv6-det-small');
      expect(md).toContain('pp-ocrv6-rec-small');
      expect(md).toContain('Apache-2.0');
      expect(md).toContain('https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/');
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });
});

// Task 8 step 1: failing tests for check-docs and the documentation set.

import { execFileSync } from 'node:child_process';
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { checkDocs } from '../../scripts/check-docs.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const REQUIRED = [
  'README.md',
  'CONTRIBUTING.md',
  'docs/ARCHITECTURE.md',
  'docs/SECURITY.md',
  'docs/PRIVACY.md',
  'docs/OCR-PIPELINE.md',
  'docs/MODEL-MANAGEMENT.md',
  'docs/DEVELOPMENT.md',
  'docs/DEPENDENCIES.md',
];

const ADR_HEADINGS = [
  'Status',
  'Context',
  'Decision',
  'Alternatives',
  'Consequences',
  'Unresolved risks',
  'Revisit criteria',
];

describe('checkDocs', () => {
  it('reports every required file missing on an empty temp dir', () => {
    const empty = mkdtempSync(join(tmpdir(), 'docs-'));
    try {
      const problems = checkDocs(empty);
      for (const rel of REQUIRED) {
        expect(problems).toContain(`missing: ${rel}`);
      }
    } finally {
      rmSync(empty, { recursive: true, force: true });
    }
  });

  it('reports no problems on the real repo', () => {
    expect(checkDocs(root)).toEqual([]);
  });
});

describe('Task 10 documentation content', () => {
  it('lists all eight open decisions, §12a environment defaults, and Phases 2–5', () => {
    const decisions = readFileSync(join(root, 'docs', 'OPEN-DECISIONS.md'), 'utf8');
    const roadmap = readFileSync(join(root, 'docs', 'ROADMAP.md'), 'utf8');

    for (const item of [
      'Detector',
      'WASM size',
      'models',
      'test data',
      'Package scope',
      'Source control',
      'ORT Web',
      'License',
    ]) {
      expect(decisions).toContain(item);
    }
    for (const item of ['Chrome', 'measure-first', 'single-threaded WASM', 'Node 26']) {
      expect(decisions).toContain(item);
    }
    for (const phase of [2, 3, 4, 5]) {
      expect(roadmap).toMatch(new RegExp(`Phase ${phase}\\b`));
    }
  });
});

describe('documentation content', () => {
  it('PRIVACY.md states output is unverified and NIK validation is structural', () => {
    const privacy = join(root, 'docs', 'PRIVACY.md');
    const text = readFileSync(privacy, 'utf8');
    expect(text).toContain('unverified');
    expect(text).toContain('structural');
  });

  it('OCR-PIPELINE.md marks the pipeline as not yet implemented', () => {
    const text = readFileSync(join(root, 'docs', 'OCR-PIPELINE.md'), 'utf8');
    expect(text).toContain('not yet implemented');
  });

  it('no doc claims verified identity outside a negated sentence', () => {
    for (const rel of REQUIRED) {
      const lines = readFileSync(join(root, rel), 'utf8').split('\n');
      for (const line of lines) {
        if (/verified identity|identity verification/i.test(line)) {
          expect(line).toMatch(/\bnot\b|\bnever\b/i);
        }
      }
    }
  });
});

describe('ADR checks', () => {
  it('checkDocs reports every ADR missing on an empty temp dir', () => {
    const empty = mkdtempSync(join(tmpdir(), 'docs-'));
    try {
      const problems = checkDocs(empty);
      expect(problems).toContain('missing: docs/adr/');
    } finally {
      rmSync(empty, { recursive: true, force: true });
    }
  });

  it.each([1, 2, 3, 4])('ADR-000%d has all seven headings in order and a valid Status', (n) => {
    const files = readdirSync(join(root, 'docs', 'adr')).filter((f) => f.startsWith(`000${n}`));
    expect(files).toHaveLength(1);
    const lines = readFileSync(join(root, 'docs', 'adr', files[0]), 'utf8')
      .split('\n')
      .map((l) => l.trim());
    const headingIdx = ADR_HEADINGS.map((h) => lines.indexOf(`## ${h}`));
    for (const idx of headingIdx) {
      expect(idx).toBeGreaterThanOrEqual(0);
    }
    const sorted = [...headingIdx].sort((a, b) => a - b);
    expect(headingIdx).toEqual(sorted);
    const statusIdx = headingIdx[0];
    expect(lines.slice(statusIdx + 1, statusIdx + 4).join('\n')).toMatch(/Proposed|Accepted/);
  });

  it('ADR-0001 covers the async-bridge spike checklist and the fallback rule', () => {
    const files = readdirSync(join(root, 'docs', 'adr')).filter((f) => f.startsWith('0001'));
    const text = readFileSync(join(root, 'docs', 'adr', files[0]), 'utf8').toLowerCase();
    for (const term of [
      'goroutine lifecycle',
      'promise resolve/reject:',
      'callbacks',
      'worker termination',
      'deadlock',
      'fallback',
    ]) {
      expect(text).toContain(term.toLowerCase());
    }
  });

  it('ADR-0004 lists every warning code from tests/contract/warning-codes.json', () => {
    const codes = JSON.parse(
      readFileSync(join(root, 'tests', 'contract', 'warning-codes.json'), 'utf8'),
    );
    const files = readdirSync(join(root, 'docs', 'adr')).filter((f) => f.startsWith('0004'));
    const text = readFileSync(join(root, 'docs', 'adr', files[0]), 'utf8');
    for (const code of codes) {
      expect(text).toContain(code);
    }
  });
});

describe('check-docs.mjs CLI', () => {
  it('exits 0 on the real repo', () => {
    const out = execFileSync(process.execPath, [join(root, 'scripts', 'check-docs.mjs')], {
      cwd: root,
      encoding: 'utf8',
    });
    expect(out).toContain('docs ok');
  });

  it('exits non-zero on an empty temp dir', () => {
    const empty = mkdtempSync(join(tmpdir(), 'docs-'));
    try {
      let code = 0;
      try {
        execFileSync(process.execPath, [join(root, 'scripts', 'check-docs.mjs'), empty], {
          cwd: empty,
          encoding: 'utf8',
          stdio: 'pipe',
        });
      } catch (e) {
        code = e.status ?? 1;
      }
      expect(code).not.toBe(0);
    } finally {
      rmSync(empty, { recursive: true, force: true });
    }
  });
});

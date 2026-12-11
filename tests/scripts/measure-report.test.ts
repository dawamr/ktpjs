import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { validateReport } from '../../packages/js/test/ort/report-schema.mjs';

const ROOT = new URL('../..', import.meta.url).pathname;
const REPORT = join(ROOT, 'dist', 'measure', 'report.json');

function finiteNonNegative(value, path = '$', errors = []) {
  if (typeof value === 'number') {
    // growth counters legitimately go negative when GC reclaims memory.
    const growth = /growth/.test(path);
    if (!Number.isFinite(value) || (!growth && value < 0)) {
      errors.push(`${path} must be finite${growth ? '' : ' >= 0'}`);
    }
    return errors;
  }
  if (value !== null && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) finiteNonNegative(v, `${path}.${k}`, errors);
  }
  return errors;
}

const baseReport = {
  schemaVersion: 1,
  generatedAt: '2026-12-11T00:00:00.000Z',
  environment: {
    node: 'v26.13.0',
    go: 'go1.25.1',
    ort: '1.26.0',
    browser: 'HeadlessChrome 143.0',
    machine: { platform: 'darwin', arch: 'arm64', cpuModel: 'Apple M-series' },
    date: '2026-12-11',
  },
  load: {
    cold: { detMs: 10, recMs: 20, totalMs: 30 },
    warm: { detMs: 8, recMs: 15, totalMs: 23 },
  },
  latency: {
    recognizeRuns: 7,
    detect: { minMs: 1, medianMs: 2, maxMs: 3 },
    recognize: { minMs: 4, medianMs: 5, maxMs: 6 },
    totalRecognize: { minMs: 40, medianMs: 50, maxMs: 60 },
    goPrePostMsApprox: { minMs: 30, medianMs: 40, maxMs: 50 },
  },
  memory: {
    before: { rssBytes: 1, heapUsedBytes: 1 },
    after: { rssBytes: 2, heapUsedBytes: 2 },
    runs: [
      { run: 1, rssBytes: 1, heapUsedBytes: 1 },
      { run: 2, rssBytes: 1, heapUsedBytes: 1 },
      { run: 3, rssBytes: 1, heapUsedBytes: 1 },
      { run: 4, rssBytes: 1, heapUsedBytes: 1 },
      { run: 5, rssBytes: 2, heapUsedBytes: 2 },
    ],
    growthBytes: 1,
  },
  transfer: {
    files: [{ name: 'ktp-core.wasm', bytes: 10, gzipBytes: 5 }],
  },
  caveats: [
    'Synthetic fixture only; no accuracy claim.',
    'Single-threaded WASM EP; HeadlessChrome only.',
  ],
};

describe('validateReport', () => {
  it('accepts a well-formed report', () => {
    const r = validateReport(baseReport);
    expect(r.ok).toBe(true);
    expect(r.errors).toEqual([]);
  });

  it('requires the top-level sections', () => {
    for (const key of [
      'schemaVersion',
      'generatedAt',
      'environment',
      'load',
      'latency',
      'memory',
      'transfer',
      'caveats',
    ]) {
      const report = structuredClone(baseReport);
      delete report[key];
      const r = validateReport(report);
      expect(r.ok, `missing ${key}`).toBe(false);
      expect(r.errors.join('\n')).toMatch(key);
    }
  });

  it('records the environment', () => {
    const report = structuredClone(baseReport);
    delete report.environment.node;
    expect(validateReport(report).ok).toBe(false);
    const noMachine = structuredClone(baseReport);
    delete noMachine.environment.machine;
    expect(validateReport(noMachine).ok).toBe(false);
  });

  it('rejects negative or non-finite numbers', () => {
    const report = structuredClone(baseReport);
    report.load.cold.detMs = -1;
    expect(validateReport(report).ok).toBe(false);
    const nan = structuredClone(baseReport);
    nan.latency.recognize.medianMs = Number.NaN;
    expect(validateReport(nan).ok).toBe(false);
  });

  it('requires at least 5 recognize runs', () => {
    const report = structuredClone(baseReport);
    report.latency.recognizeRuns = 4;
    expect(validateReport(report).ok).toBe(false);
  });

  it('requires cold and warm load timings', () => {
    const report = structuredClone(baseReport);
    delete report.load.warm;
    expect(validateReport(report).ok).toBe(false);
  });

  it('requires min/median/max per latency stage', () => {
    const report = structuredClone(baseReport);
    delete report.latency.detect.maxMs;
    expect(validateReport(report).ok).toBe(false);
  });

  it('requires memory runs with growth tracking', () => {
    const report = structuredClone(baseReport);
    delete report.memory.growthBytes;
    expect(validateReport(report).ok).toBe(false);
    const noRuns = structuredClone(baseReport);
    noRuns.memory.runs = [];
    expect(validateReport(noRuns).ok).toBe(false);
  });

  it('requires non-empty caveats mentioning synthetic and no-accuracy', () => {
    const report = structuredClone(baseReport);
    report.caveats = [];
    expect(validateReport(report).ok).toBe(false);
    const weak = structuredClone(baseReport);
    weak.caveats = ['fast'];
    expect(validateReport(weak).ok).toBe(false);
  });

  it('rejects an accuracy field', () => {
    const report = structuredClone(baseReport);
    report.accuracy = { cer: 0.1 };
    expect(validateReport(report).ok).toBe(false);
  });

  it('rejects a transfer file list without sizes', () => {
    const report = structuredClone(baseReport);
    report.transfer.files = [{ name: 'x' }];
    expect(validateReport(report).ok).toBe(false);
  });
});

describe('dist/measure/report.json (generated by make measure-ort)', () => {
  const exists = existsSync(REPORT);
  it.skipIf(!exists)('validates the generated report', () => {
    const report = JSON.parse(readFileSync(REPORT, 'utf8'));
    const r = validateReport(report);
    expect(r.errors).toEqual([]);
    expect(r.ok).toBe(true);
    expect(report.latency.recognizeRuns).toBeGreaterThanOrEqual(5);
    expect(report.memory.runs.length).toBeGreaterThanOrEqual(5);
    expect(report.caveats.join(' ')).toMatch(/synthetic/i);
    expect(report.caveats.join(' ')).toMatch(/no accuracy/i);
    // Headless Chrome evidence: the binary is a headless shell, and its
    // --version string is a Chrome for Testing build.
    expect(report.environment.browser).toMatch(/Chrome/);
    const numberErrors = finiteNonNegative(report);
    expect(numberErrors).toEqual([]);
  });
});

// Task 6 (plan 2026-12-10-phase3-integration): page-side driver for the
// production-SDK browser/Worker integration test. Loaded as an ES module by
// index.html; imports the BUILT SDK from /sdk/index.js (packages/js/dist),
// whose worker (/sdk/worker.js) runs the built Go/wasm core from
// /wasm/ktp-core.wasm. No dependencies, no network beyond 127.0.0.1.
//
// Probes (plan Task 6): init ready; one recognize end-to-end returning a
// contract-valid KtpResult; abort during recognize; dispose terminates the
// worker and a later recognize rejects KtpDisposedError; worker termination
// mid-call with a fresh worker serving afterwards; main-thread
// responsiveness (rAF/timer drift) while the worker runs.
import { createKtpOCR, KtpDisposedError } from '/sdk/index.js';

const WASM_PATH = '/wasm/';
const FIXTURE_URL = '/fixture/tiny.png';
const WORKER_URL = '/sdk/worker.js';
const RESPONSIVENESS_MAX_GAP_MS = 200;
const PROBE_TIMEOUT_MS = 60000;

const results = [];
const $ = (id) => document.getElementById(id);
const log = (msg) => {
  $('log').textContent += msg + '\n';
};

function post(r) {
  return fetch('/report', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(r),
  }).catch(() => {});
}

function addRow(r) {
  results.push(r);
  const tr = document.createElement('tr');
  const td = (t, cls) => {
    const c = document.createElement('td');
    if (cls) c.className = cls;
    c.textContent = t;
    return c;
  };
  tr.appendChild(td(r.scenario));
  tr.appendChild(td(r.status, 'status ' + r.status));
  tr.appendChild(td(String(r.elapsedMs ?? '')));
  tr.appendChild(td(JSON.stringify(r.report ?? r.error ?? '')));
  $('results').appendChild(tr);
  $('progress').textContent = `running ${results.length} probes...`;
}

// rAF + timer drift sampler used by the responsiveness probe.
function startResponsivenessSampler() {
  const gaps = [];
  let last = performance.now();
  let rafLive = true;
  const loop = () => {
    const now = performance.now();
    gaps.push(now - last);
    last = now;
    if (rafLive) requestAnimationFrame(loop);
  };
  requestAnimationFrame(loop);
  const drifts = [];
  const driftTimer = setInterval(() => {
    const t0 = performance.now();
    setTimeout(() => drifts.push(performance.now() - t0 - 10), 10);
  }, 50);
  return () => {
    rafLive = false;
    clearInterval(driftTimer);
    const sorted = [...gaps].sort((a, b) => a - b);
    const p95 = sorted.length
      ? sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * 0.95))]
      : null;
    return {
      rafFrames: gaps.length,
      maxGapMs: gaps.length ? Number(Math.max(...gaps).toFixed(2)) : null,
      p95GapMs: p95 === null ? null : Number(p95.toFixed(2)),
      setTimeoutDriftMaxMs: drifts.length ? Number(Math.max(...drifts).toFixed(2)) : null,
      setTimeoutSamples: drifts.length,
    };
  };
}

// Contract check for a KtpResult, mirroring the Node integration assertions
// (tests/contract fixtures + Task 4 success scenario) for the fake runner.
function contractProblems(result) {
  if (!result || typeof result !== 'object') return ['result is not an object'];
  const problems = [];
  const meta = result.meta;
  if (!meta || typeof meta !== 'object') problems.push('meta missing');
  else {
    if (meta.status !== 'partial') problems.push(`meta.status ${meta.status} != partial`);
    if (meta.verification !== 'unverified') {
      problems.push(`meta.verification ${meta.verification} != unverified`);
    }
    if (typeof meta.durationMs !== 'number') problems.push('meta.durationMs not a number');
    if (meta.modelVersion !== 'phase3-fake') {
      problems.push(`meta.modelVersion ${meta.modelVersion} != phase3-fake`);
    }
  }
  const fields = result.fields;
  if (!fields || typeof fields !== 'object') problems.push('fields missing');
  else {
    const names = Object.keys(fields);
    if (names.length !== 14) problems.push(`field count ${names.length} != 14`);
    for (const name of names) {
      const f = fields[name];
      if (!f || typeof f !== 'object') {
        problems.push(`field ${name} is not an object`);
        continue;
      }
      if (f.status !== 'missing') problems.push(`field ${name} status ${f.status} != missing`);
      if (!('value' in f) || !('raw' in f) || !('confidence' in f)) {
        problems.push(`field ${name} missing value/raw/confidence`);
      }
      if (!Array.isArray(f.warnings)) problems.push(`field ${name} warnings not an array`);
    }
  }
  if (!Array.isArray(result.warnings)) problems.push('document warnings not an array');
  return problems;
}

async function fetchFixtureBlob() {
  const resp = await fetch(FIXTURE_URL);
  if (!resp.ok) throw new Error(`fixture fetch failed: HTTP ${resp.status}`);
  return resp.blob();
}

async function runProbe(scenario, fn, timeoutMs = PROBE_TIMEOUT_MS) {
  const t0 = performance.now();
  $('progress').textContent = `running: ${scenario}`;
  let timer;
  const timeout = new Promise((resolve) => {
    timer = setTimeout(
      () =>
        resolve({
          scenario,
          status: 'FAIL',
          error: `probe did not finish within ${timeoutMs}ms`,
          elapsedMs: timeoutMs,
        }),
      timeoutMs,
    );
  });
  const runner = Promise.resolve()
    .then(fn)
    .then((r) => ({
      scenario,
      status: r.status ?? 'PASS',
      report: r,
      elapsedMs: Math.round(performance.now() - t0),
    }))
    .catch((err) => ({
      scenario,
      status: 'FAIL',
      error: String((err && err.stack) || err),
      elapsedMs: Math.round(performance.now() - t0),
    }));
  const r = await Promise.race([runner, timeout]);
  clearTimeout(timer);
  addRow(r);
  await post({ type: 'probe', ...r });
  log(`${r.status} ${scenario} (${r.elapsedMs} ms)`);
  return r;
}

// Probe 1 + 2 + 3 + 4 share one instance: init, e2e recognize, abort during
// recognize, then dispose semantics.
async function initAndRecognize() {
  const t0 = performance.now();
  const ocr = await createKtpOCR({ modelPath: WASM_PATH, wasmPath: WASM_PATH });
  const initMs = Math.round(performance.now() - t0);
  const blob = await fetchFixtureBlob();
  const t1 = performance.now();
  const result = await ocr.recognize(blob);
  const recognizeMs = Math.round(performance.now() - t1);
  const problems = contractProblems(result);
  if (problems.length) throw new Error(`contract violations: ${problems.join('; ')}`);
  window.__ktpOcr = ocr; // reused by later probes
  return { ok: true, initMs, recognizeMs, result };
}

// Abort during recognize. The fake runner is fast, so the abort is issued a
// few event-loop turns after the call starts; a lost race (result settles
// first) is retried with a fresh call, and at least one AbortError rejection
// over several attempts is required.
async function abortDuringRecognize() {
  const ocr = window.__ktpOcr;
  const blob = await fetchFixtureBlob();
  const attempts = [];
  for (let i = 0; i < 5; i++) {
    const controller = new AbortController();
    const call = ocr.recognize(blob, { signal: controller.signal });
    await new Promise((r) => setTimeout(r, 0));
    controller.abort();
    try {
      const result = await call;
      attempts.push({ attempt: i + 1, outcome: 'resolved', status: result?.meta?.status });
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        return { ok: true, abortedAfterAttempts: i + 1, attempts };
      }
      throw new Error(`abort rejection was not AbortError: ${err?.name} ${err?.message}`);
    }
  }
  throw new Error(`recognize never rejected AbortError: ${JSON.stringify(attempts)}`);
}

async function disposeThenRecognize() {
  const ocr = window.__ktpOcr;
  ocr.dispose();
  const blob = await fetchFixtureBlob();
  let recognizeError = null;
  try {
    await ocr.recognize(blob);
  } catch (err) {
    recognizeError = err;
  }
  if (!(recognizeError instanceof KtpDisposedError)) {
    throw new Error(`recognize after dispose did not reject KtpDisposedError: ${recognizeError}`);
  }
  let initError = null;
  try {
    await ocr.initialize();
  } catch (err) {
    initError = err;
  }
  if (!(initError instanceof KtpDisposedError)) {
    throw new Error(`initialize after dispose did not reject KtpDisposedError: ${initError}`);
  }
  return { ok: true, recognizeError: recognizeError.message, initError: initError.message };
}

// Probe 5: terminate the production worker mid-call (raw protocol worker,
// several recognizes queued so termination lands while calls are in flight),
// verify the page stays alive and a fresh SDK instance serves afterwards.
async function terminateMidCallFreshWorker() {
  const blob = await fetchFixtureBlob();
  const bytes = new Uint8Array(await blob.arrayBuffer());
  const worker = new Worker(WORKER_URL, {
    type: 'module',
    name: JSON.stringify({ wasmPath: WASM_PATH, integrity: 'off' }),
  });
  const ready = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('raw worker never reported ready')), 30000);
    worker.onmessage = (e) => {
      if (e.data?.type === 'ready') {
        clearTimeout(timer);
        resolve(true);
      } else if (e.data?.type === 'initError') {
        clearTimeout(timer);
        reject(new Error(`raw worker initError: ${JSON.stringify(e.data.error)}`));
      }
    };
    worker.onerror = (e) => {
      clearTimeout(timer);
      reject(new Error(`raw worker onerror: ${e.message ?? e}`));
    };
    worker.postMessage({ type: 'init' });
  });
  let resultsSeen = 0;
  worker.onmessage = (e) => {
    if (e.data?.type === 'result') resultsSeen++;
  };
  for (let i = 1; i <= 20; i++) {
    const buffer = bytes.buffer.slice(0);
    worker.postMessage({ type: 'recognize', id: i, buffer }, [buffer]);
  }
  await new Promise((r) => setTimeout(r, 1));
  worker.terminate();
  let postTerm = 'no-throw';
  try {
    worker.postMessage({ type: 'cancel', id: 999 });
  } catch (err) {
    postTerm = `threw: ${err?.message ?? err}`;
  }
  let errorEvent = false;
  worker.onerror = () => {
    errorEvent = true;
  };
  const t1 = performance.now();
  await new Promise((r) => setTimeout(r, 0));
  const loopLag = Math.round(performance.now() - t1);
  const fresh = await createKtpOCR({ modelPath: WASM_PATH, wasmPath: WASM_PATH });
  const freshResult = await fresh.recognize(blob);
  fresh.dispose();
  const problems = contractProblems(freshResult);
  if (problems.length) throw new Error(`fresh worker contract violations: ${problems.join('; ')}`);
  if (postTerm !== 'no-throw' || errorEvent || loopLag > 5000) {
    throw new Error(
      `termination aftermath: postTerm=${postTerm} errorEvent=${errorEvent} loopLag=${loopLag}`,
    );
  }
  return { ok: true, ready, resultsBeforeTerminate: resultsSeen, postTerm, errorEvent, loopLag };
}

// Probe 6: main-thread responsiveness (rAF frames, frame gaps, timer drift)
// sampled over a fixed window that spans a recognize running in the worker.
async function mainThreadResponsiveness() {
  const ocr = await createKtpOCR({ modelPath: WASM_PATH, wasmPath: WASM_PATH });
  const blob = await fetchFixtureBlob();
  const WINDOW_MS = 700;
  const stop = startResponsivenessSampler();
  const t0 = performance.now();
  const result = await ocr.recognize(blob);
  const callMs = Math.round(performance.now() - t0);
  await new Promise((r) => setTimeout(r, WINDOW_MS));
  const sample = stop();
  ocr.dispose();
  const problems = contractProblems(result);
  if (problems.length)
    throw new Error(`responsiveness run contract violations: ${problems.join('; ')}`);
  const ok =
    sample.rafFrames > 0 &&
    sample.maxGapMs !== null &&
    sample.maxGapMs <= RESPONSIVENESS_MAX_GAP_MS &&
    sample.setTimeoutDriftMaxMs !== null &&
    sample.setTimeoutDriftMaxMs <= RESPONSIVENESS_MAX_GAP_MS &&
    sample.setTimeoutSamples > 0;
  if (!ok) {
    throw new Error(`main thread stalled: ${JSON.stringify(sample)}`);
  }
  return {
    ok: true,
    callMs,
    windowMs: WINDOW_MS,
    ...sample,
    boundMaxGapMs: RESPONSIVENESS_MAX_GAP_MS,
  };
}

// Probe 7: a synthetic 3024x4032 (12.19 MP) camera-sized JPEG is accepted and
// downscaled before recognition. The image is generated in-page (gradient plus
// a fixed pattern, no real document and no personal data) so the real
// browser decode + resample path is exercised, not a mock.
async function cameraSizedPhoto() {
  const WIDTH = 3024;
  const HEIGHT = 4032;
  const source = document.createElement('canvas');
  source.width = WIDTH;
  source.height = HEIGHT;
  const ctx = source.getContext('2d');
  if (!ctx) throw new Error('2d context unavailable');
  const gradient = ctx.createLinearGradient(0, 0, WIDTH, HEIGHT);
  gradient.addColorStop(0, '#f2f2f2');
  gradient.addColorStop(1, '#9aa0a6');
  ctx.fillStyle = gradient;
  ctx.fillRect(0, 0, WIDTH, HEIGHT);
  ctx.fillStyle = '#202124';
  for (let y = 240; y < HEIGHT - 240; y += 240) {
    ctx.fillRect(240, y, WIDTH - 480, 48);
  }
  const blob = await new Promise((resolve, reject) => {
    source.toBlob(
      (b) => (b ? resolve(b) : reject(new Error('toBlob returned null'))),
      'image/jpeg',
      0.9,
    );
  });
  const t0 = performance.now();
  const result = await window.__ktpOcr.recognize(blob);
  const recognizeMs = Math.round(performance.now() - t0);
  const problems = contractProblems(result);
  if (problems.length) throw new Error(`camera-sized contract violations: ${problems.join('; ')}`);
  return {
    ok: true,
    sourceWidth: WIDTH,
    sourceHeight: HEIGHT,
    sourceMegapixels: Number(((WIDTH * HEIGHT) / 1e6).toFixed(2)),
    blobBytes: blob.size,
    recognizeMs,
    resultStatus: result.meta.status,
  };
}
async function main() {
  $('env').textContent =
    navigator.userAgent + ' | cores: ' + (navigator.hardwareConcurrency ?? '?');
  await post({
    type: 'env',
    userAgent: navigator.userAgent,
    hardwareConcurrency: navigator.hardwareConcurrency,
    href: location.href,
  });
  log('env: ' + navigator.userAgent);

  await runProbe('init-ready+recognize-e2e', initAndRecognize);
  await runProbe('camera-sized-photo-3024x4032', cameraSizedPhoto);
  await runProbe('abort-during-recognize', abortDuringRecognize);
  await runProbe('dispose-then-recognize', disposeThenRecognize);
  await runProbe('worker-terminate-mid-call-fresh-worker', terminateMidCallFreshWorker);
  await runProbe('main-thread-responsiveness', mainThreadResponsiveness);

  const failed = results.filter((r) => r.status !== 'PASS');
  const summary = {
    type: 'done',
    userAgent: navigator.userAgent,
    total: results.length,
    pass: results.length - failed.length,
    failed,
    results,
  };
  addRow({
    scenario: 'SUMMARY',
    status: failed.length ? 'FAIL' : 'PASS',
    report: {
      total: summary.total,
      pass: summary.pass,
      failed: failed.length,
    },
  });
  await post(summary);
  $('progress').textContent = `done: ${summary.pass}/${summary.total} OK, ${failed.length} failed`;
  document.title = (failed.length ? 'FAIL ' : 'PASS ') + 'KTP SDK browser probes';
}

const AUTO = new URLSearchParams(location.search).get('auto') === '1';
if (AUTO) main();
else $('progress').textContent = 'manual mode: append ?auto=1 to run all probes';

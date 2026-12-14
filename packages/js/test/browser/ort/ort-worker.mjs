// Task 6: page-side driver for the ORT worker smoke. Two modes, chosen by
// the server's boot config (window.__KTP_ORT_MODE__):
//   'zero-config' (default): the SDK is driven through the new default path
//     with NO options — `createKtpOCR()` — serving the CLI-built asset tree
//     at /ktp-go/ (base '/ktp-go/', strict integrity, hashes pinned by the
//     SDK build itself). Plus one wrong-`base` probe: an init with
//     base '/ktp-go-missing/' must reject with the actionable
//     `npx ktp-go assets` hint.
//   'explicit' (legacy, kept for the pre-zero-config evidence shape):
//     explicit modelPath/wasmPath/integrity options as before.
// Imports the BUILT SDK from /sdk/index.js and runs the REAL pipeline
// (module worker, ONNX Runtime Web, self-hosted ORT assets, real det/rec
// ONNX models) over a synthetic canvas. No identity data: the canvas is a
// synthetic KTP fixture (fictitious SINTETIS values only).
import { createKtpOCR } from '/sdk/index.js';

const MODEL_VERSION = 'pp-ocrv6-small-spike';
// Mode comes from the server (/boot.json): 'zero-config' serves the CLI
// asset tree at /ktp-go/, 'explicit' keeps the legacy evidence shape.
const MODE = await fetch('/boot.json')
  .then((r) => (r.ok ? r.json() : { mode: 'zero-config' }))
  .then((b) => b?.mode ?? 'zero-config')
  .catch(() => 'zero-config');
/** Models + expected hashes, read from the real models/manifest.json so the
 * smoke cannot drift from the manifest. Only the explicit mode needs this. */
async function modelSpecs() {
  const res = await fetch('/models/manifest.json');
  if (!res.ok) throw new Error(`manifest fetch failed: ${res.status}`);
  const manifest = await res.json();
  const pick = (id) => {
    const m = manifest.models.find((x) => x.id === id);
    if (!m) throw new Error(`manifest entry ${id} missing`);
    return { file: m.file, sha256: m.sha256 };
  };
  return { det: pick('pp-ocrv6-det-small'), rec: pick('pp-ocrv6-rec-small') };
}
const results = [];
const $ = (id) => document.getElementById(id);
function post(r) {
  results.push(r);
  const tr = document.createElement('tr');
  const td = (t, cls) => {
    const c = document.createElement('td');
    if (cls) c.className = cls;
    c.textContent = t;
    return c;
  };
  tr.appendChild(td(r.scenario));
  tr.appendChild(td(r.status, `status ${r.status}`));
  tr.appendChild(td(String(r.elapsedMs ?? '')));
  tr.appendChild(td(JSON.stringify(r.report ?? r.error ?? '')));
  $('results').appendChild(tr);
  return fetch('/report', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(r),
  }).catch(() => {});
}
/** Synthetic document: the deterministic cmd/synthgen fixture (fictitious
 * SINTETIS values only; dummy-sample-ktp/ is never read). */
async function syntheticFixture() {
  const res = await fetch('/synthetic/ktp-clean.png');
  if (!res.ok) throw new Error(`fixture fetch failed: ${res.status}`);
  return res.blob();
}
async function main() {
  try {
    let ocr;
    if (MODE === 'zero-config') {
      // The new default path: NO options. base '/ktp-go/', strict
      // integrity, WASM + model hashes pinned from the SDK's own build.
      const t0 = performance.now();
      ocr = await createKtpOCR();
      await post({
        scenario: 'init',
        status: 'PASS',
        elapsedMs: Math.round(performance.now() - t0),
        report: { moduleWorker: true, mode: 'zero-config' },
      });
    } else {
      const [MODELS, config] = await Promise.all([
        modelSpecs(),
        (async () => {
          const res = await fetch('/config.json');
          if (!res.ok) throw new Error(`config fetch failed: ${res.status}`);
          return res.json();
        })(),
      ]);
      const t0 = performance.now();
      ocr = await createKtpOCR({
        modelPath: '/models/',
        wasmPath: '/wasm/',
        integrity: 'strict',
        wasmIntegrity: { sha256: config.wasmSha256 },
        models: { ...MODELS, modelVersion: MODEL_VERSION },
      });
      await post({
        scenario: 'init',
        status: 'PASS',
        elapsedMs: Math.round(performance.now() - t0),
        report: { moduleWorker: true, mode: 'explicit' },
      });
    }
    const t1 = performance.now();
    const result = await ocr.recognize(await syntheticFixture());
    const fields = Object.values(result.fields);
    await post({
      scenario: 'recognize',
      status: fields.some((f) => f.status === 'ok') ? 'PASS' : 'FAIL',
      elapsedMs: Math.round(performance.now() - t1),
      report: {
        status: result.meta.status,
        modelVersion: result.meta.modelVersion,
        fieldCount: fields.length,
        fieldStatuses: [...new Set(fields.map((f) => f.status))],
        okFields: Object.entries(result.fields)
          .filter(([, f]) => f.status === 'ok')
          .map(([k]) => k),
        fields: Object.fromEntries(
          Object.entries(result.fields).map(([k, f]) => [
            k,
            { value: f.value, raw: f.raw, confidence: f.confidence, status: f.status },
          ]),
        ),
        warningCodes: result.warnings.map((w) => w.code),
        warnings: result.warnings,
      },
    });
    const t2 = performance.now();
    let disposeError = null;
    try {
      ocr.dispose();
      await ocr.recognize(await syntheticFixture());
    } catch (e) {
      disposeError = e?.name ?? String(e);
    }
    await post({
      scenario: 'dispose',
      status: disposeError === 'KtpDisposedError' ? 'PASS' : 'FAIL',
      elapsedMs: Math.round(performance.now() - t2),
      report: { disposeError },
    });
    if (MODE === 'zero-config') {
      // Wrong-`base` probe: an asset fetch under a base with nothing served
      // must fail with the actionable hint naming `npx ktp-go assets` and
      // the exact URL (Task 6 browser-level 404 diagnostics probe).
      const t3 = performance.now();
      let hintError = null;
      try {
        await createKtpOCR({ base: '/ktp-go-missing/' });
      } catch (e) {
        hintError = e;
      }
      const message = hintError?.message ?? '';
      const hintOk =
        hintError !== null &&
        message.includes('/ktp-go-missing/') &&
        message.includes('npx ktp-go assets') &&
        message.includes('base');
      await post({
        scenario: 'wrong-base-hint',
        status: hintOk ? 'PASS' : 'FAIL',
        elapsedMs: Math.round(performance.now() - t3),
        report: { errorName: hintError?.name ?? null, message },
      });
    }
  } catch (e) {
    await post({
      scenario: 'smoke',
      status: 'ERROR',
      error: { message: e?.stack ?? String(e) },
    });
  }
  await post({ type: 'done' });
}
main();

// Task 6: page-side driver for the ORT worker smoke. Imports
// the BUILT SDK from /sdk/index.js and runs the REAL pipeline (module worker,
// ONNX Runtime Web, self-hosted ORT assets, real det/rec ONNX models) over a
// synthetic canvas. Model + wasm SHA-256 hashes come from models/manifest.json
// and the server-side /config.json, so the smoke runs integrity: 'strict'.
// No identity data: the canvas is a synthetic KTP fixture (fictitious
// SINTETIS values only).
import { createKtpOCR } from '/sdk/index.js';

const MODEL_VERSION = 'pp-ocrv6-small-spike';
/** Models + expected hashes, read from the real models/manifest.json so the
 * smoke cannot drift from the manifest. */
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
    const [MODELS, config] = await Promise.all([
      modelSpecs(),
      (async () => {
        const res = await fetch('/config.json');
        if (!res.ok) throw new Error(`config fetch failed: ${res.status}`);
        return res.json();
      })(),
    ]);
    const t0 = performance.now();
    const ocr = await createKtpOCR({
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
      report: { moduleWorker: true },
    });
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

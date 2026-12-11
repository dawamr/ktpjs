// Task 5 critical check: page-side driver for the ORT worker smoke. Imports
// the BUILT SDK from /sdk/index.js and runs the REAL pipeline (module worker,
// ONNX Runtime Web, self-hosted ORT assets, real det/rec ONNX models) over a
// synthetic canvas. No identity data: the canvas is a black rectangle.
import { createKtpOCR } from '/sdk/index.js';

const MODELS = {
  det: {
    file: 'PP-OCRv6_det_small.onnx',
    sha256: '090f04abcd9d9a7498bc4ebf677e4cb9bdce1fe4197ddb7e529f1ef44e1ff94f',
  },
  rec: {
    file: 'PP-OCRv6_rec_small.onnx',
    sha256: '6f327246b50388f3c176ae304bd95767ea6dc0c9ae92153ef8cbe210b3c14884',
  },
};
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
/** Synthetic document: white background, black "text line" rectangles. */
function syntheticCanvas() {
  const canvas = document.createElement('canvas');
  canvas.width = 960;
  canvas.height = 480;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#ffffff';
  ctx.fillRect(0, 0, 960, 480);
  ctx.fillStyle = '#000000';
  for (let i = 0; i < 8; i++) {
    const y = 40 + i * 50;
    ctx.fillRect(60, y, 700 - (i % 3) * 120, 26);
    ctx.fillRect(760, y, 140, 26);
  }
  return canvas;
}
async function main() {
  try {
    const t0 = performance.now();
    const ocr = await createKtpOCR({
      modelPath: '/models/',
      wasmPath: '/wasm/',
      integrity: 'off',
      models: { ...MODELS, modelVersion: 'pp-ocrv6-small-spike' },
    });
    await post({
      scenario: 'init',
      status: 'PASS',
      elapsedMs: Math.round(performance.now() - t0),
      report: { moduleWorker: true },
    });
    const t1 = performance.now();
    const result = await ocr.recognize(syntheticCanvas());
    const fields = Object.values(result.fields);
    await post({
      scenario: 'recognize',
      status: 'PASS',
      elapsedMs: Math.round(performance.now() - t1),
      report: {
        status: result.meta.status,
        modelVersion: result.meta.modelVersion,
        fieldCount: fields.length,
        fieldStatuses: [...new Set(fields.map((f) => f.status))],
        warningCodes: result.warnings.map((w) => w.code),
        warnings: result.warnings,
      },
    });
    const t2 = performance.now();
    let disposeError = null;
    try {
      ocr.dispose();
      await ocr.recognize(syntheticCanvas());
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

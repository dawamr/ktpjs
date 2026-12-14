import {
  KtpDisposedError,
  KtpInitError,
  KtpIntegrityError,
  KtpModelLoadError,
  type KtpOcrError,
  KtpRecognitionError,
  type KtpResult,
  KtpUnsupportedInputError,
} from 'ktp-go';
import { useEffect, useRef, useState } from 'react';
import { CompareView } from './components/Compare';
import { ImagePicker, ReviewForm } from './components/Review';
import { buildReviewedJson, describeError } from './lib/format';
import { useKtpOcr } from './useKtpOcr';

const ERROR_HINTS: Array<[new (message: string) => KtpOcrError, string]> = [
  [
    KtpIntegrityError,
    "A SHA-256 integrity check failed. Re-run `npx ktp-go assets` (or the example's asset step) and reload.",
  ],
  [
    KtpModelLoadError,
    'A model file could not be loaded. Run `npx ktp-go assets` to copy the runtime assets into public/ktp-go/ and check the `base` option (default `/ktp-go/`).',
  ],
  [
    KtpInitError,
    'Initialization failed. Run `npx ktp-go assets` to copy the runtime assets into public/ktp-go/ and check that the dev server serves /ktp-go/.',
  ],
  [KtpUnsupportedInputError, 'This input is not a supported image.'],
  [KtpRecognitionError, 'Recognition failed mid-run.'],
  [KtpDisposedError, 'The engine was disposed (StrictMode remount or unmount). Reload the page.'],
];

function errorHint(error: unknown): string | null {
  for (const [cls, hint] of ERROR_HINTS) {
    if (error instanceof cls) return hint;
  }
  return null;
}

export default function App() {
  const { phase, initMs, error: initError, ocrRef } = useKtpOcr();
  const [file, setFile] = useState<File | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [recognizeMs, setRecognizeMs] = useState<number | null>(null);
  const [result, setResult] = useState<KtpResult | null>(null);
  const [edits, setEdits] = useState<Record<string, string>>({});
  const [runError, setRunError] = useState<unknown>(null);
  const [copied, setCopied] = useState(false);
  const [tab, setTab] = useState<'review' | 'compare'>('review');
  const abortRef = useRef<AbortController | null>(null);

  // Revoke the previous object URL whenever the file changes or on unmount.
  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);

  useEffect(() => () => abortRef.current?.abort(), []);

  function selectFile(next: File) {
    if (previewUrl) URL.revokeObjectURL(previewUrl);
    setFile(next);
    setPreviewUrl(URL.createObjectURL(next));
    setResult(null);
    setEdits({});
    setRunError(null);
    setRecognizeMs(null);
    setTab('review');
  }

  async function run() {
    const ocr = ocrRef.current;
    if (!ocr || !file || running) return;
    setRunning(true);
    setRunError(null);
    setResult(null);
    setEdits({});
    setCopied(false);
    const controller = new AbortController();
    abortRef.current = controller;
    const t0 = performance.now();
    try {
      const r = await ocr.recognize(file, { signal: controller.signal });
      setResult(r);
      setRecognizeMs(Math.round(performance.now() - t0));
    } catch (cause) {
      if ((cause as { name?: string })?.name === 'AbortError') {
        setRunError(new Error('Recognition cancelled.'));
      } else {
        setRunError(cause);
      }
    } finally {
      abortRef.current = null;
      setRunning(false);
    }
  }

  function cancel() {
    abortRef.current?.abort();
  }

  async function copyJson() {
    if (!result) return;
    const text = buildReviewedJson(result, edits);
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
    } catch {
      window.prompt('Copy the reviewed JSON:', text);
    }
  }

  const error = runError ?? initError;
  const hint = error ? errorHint(error) : null;

  return (
    <main>
      <h1>KTP OCR SDK: React example</h1>
      <p className="notice" role="note">
        <strong>OCR output is unverified.</strong> It must be reviewed by a person. It is never an
        approval or rejection. Everything runs locally in your browser: no upload, no analytics,
        nothing persisted.
      </p>

      <section>
        <h2>Engine status</h2>
        <p>
          {phase === 'initializing' && 'Initializing (loading WASM core and models)...'}
          {phase === 'ready' && `Ready (init ${initMs} ms, integrity strict).`}
          {phase === 'error' && `Init failed: ${describeError(initError)}`}
        </p>
      </section>

      <section>
        <h2>Input</h2>
        <ImagePicker file={file} previewUrl={previewUrl} onFile={selectFile} />
        <p>
          <button type="button" disabled={phase !== 'ready' || !file || running} onClick={run}>
            Run
          </button>
          {running ? (
            <button type="button" onClick={cancel}>
              Cancel
            </button>
          ) : null}
        </p>
        {running && <p>Recognizing...</p>}
        {recognizeMs !== null && <p>Recognize: {recognizeMs} ms</p>}
      </section>

      {error && (
        <section role="alert">
          <h2>Error</h2>
          <p>
            <code>{describeError(error)}</code>
          </p>
          {hint && <p>{hint}</p>}
        </section>
      )}

      {result && (
        <section>
          <nav aria-label="Result views" className="tabs">
            <button type="button" aria-pressed={tab === 'review'} onClick={() => setTab('review')}>
              Review
            </button>
            <button
              type="button"
              aria-pressed={tab === 'compare'}
              onClick={() => setTab('compare')}
            >
              Compare
            </button>
          </nav>
          {tab === 'review' && (
            <>
              <h2>Review</h2>
              <p>
                meta.status: <code>{result.meta.status}</code>, model:{' '}
                <code>{result.meta.modelVersion}</code>, duration: {result.meta.durationMs} ms,
                verification: <code>{result.meta.verification}</code>
              </p>
              {result.warnings.length > 0 && (
                <div>
                  <h3>Document warnings</h3>
                  {result.warnings.map((w) => (
                    <p key={w.code}>
                      <code>{w.code}</code> {w.message}
                    </p>
                  ))}
                </div>
              )}
              <ReviewForm
                fields={result.fields}
                edits={edits}
                onChange={(name, value) => setEdits((prev) => ({ ...prev, [name]: value }))}
              />
              <p>
                <button type="button" onClick={copyJson}>
                  Copy reviewed JSON
                </button>
                {copied && <span> Copied to clipboard.</span>}
              </p>
            </>
          )}
          {tab === 'compare' && (
            <>
              <h2>Compare</h2>
              <CompareView file={file} sdkResult={result} sdkMs={recognizeMs} />
            </>
          )}
        </section>
      )}
    </main>
  );
}

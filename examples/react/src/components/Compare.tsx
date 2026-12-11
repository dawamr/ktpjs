import type { KtpFieldName, KtpResult } from '@internal/ktp-ocr';
import { useCallback, useEffect, useState } from 'react';
import { type Agreement, COMPARE_NORMALIZATION, compareRows } from '../compare/diff';
import {
  checkKtpKitAssets,
  clearKtpKitCache,
  type KtpKitOutcome,
  readKtpKit,
} from '../compare/ktpKit';
import { confidencePercent, FIELD_NAMES, roundMs } from '../lib/format';

const AGREEMENT_LABEL: Record<Agreement, string> = {
  match: 'match',
  differ: 'differ',
  'ours-missing': 'ours missing',
  'theirs-missing': 'ktp-kit missing',
  'both-missing': 'both missing',
};

/** Compare mode: the selected image through our SDK (already run) and ktp-kit
 * (opt-in, self-hosted assets). Agreement is not accuracy: no ground truth. */
export function CompareView({
  file,
  sdkResult,
  sdkMs,
}: {
  file: File | null;
  sdkResult: KtpResult | null;
  sdkMs: number | null;
}) {
  const [enabled, setEnabled] = useState(false);
  const [assetsOk, setAssetsOk] = useState<boolean | null>(null);
  const [running, setRunning] = useState(false);
  const [step, setStep] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<KtpKitOutcome | null>(null);
  const [cleared, setCleared] = useState(false);

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    checkKtpKitAssets().then((ok) => {
      if (!cancelled) setAssetsOk(ok);
    });
    return () => {
      cancelled = true;
    };
  }, [enabled]);

  const run = useCallback(async () => {
    if (!file || running) return;
    setRunning(true);
    setOutcome(null);
    setStep(null);
    setOutcome(await readKtpKit(file, setStep));
    setStep(null);
    setRunning(false);
  }, [file, running]);

  const rows =
    sdkResult && outcome?.fields
      ? compareRows(
          FIELD_NAMES,
          Object.fromEntries(
            FIELD_NAMES.map((name) => [name, sdkResult.fields[name].value]),
          ) as Record<KtpFieldName, string | null>,
          outcome.fields,
        )
      : null;

  return (
    <div>
      <p className="notice" role="note">
        <strong>Compare mode (opt-in).</strong>{' '}
        <label>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => {
              setEnabled(e.target.checked);
              setAssetsOk(null);
              setCleared(false);
            }}
          />{' '}
          Enable ktp-kit (Apache-2.0, pinned 0.4.2). When run, ktp-kit downloads its own models from
          this same origin (/ktp-kit/, about 13 MB the first time, cached by the browser as
          &quot;ktp-kit-v8&quot;); the image itself never leaves your device and is never uploaded
          or stored.
        </label>
      </p>
      {!enabled ? (
        <p>Enable ktp-kit above to compare. Nothing loads until you do.</p>
      ) : assetsOk === false ? (
        <p role="alert">
          ktp-kit assets are missing. From the repo root run{' '}
          <code>node examples/react/scripts/copy-assets.mjs</code> (after <code>pnpm install</code>)
          and reload.
        </p>
      ) : (
        <>
          <p>
            <button type="button" disabled={!file || running} onClick={run}>
              Run ktp-kit on the selected image
            </button>
            <button
              type="button"
              onClick={() => {
                clearKtpKitCache().then((ok) => setCleared(ok));
              }}
            >
              Clear ktp-kit cache
            </button>
            {cleared && <span> ktp-kit cache cleared.</span>}
          </p>
          {running && <p role="status">{step ?? 'Running ktp-kit...'}</p>}
        </>
      )}
      {sdkResult && (
        <p>
          Ours (SDK): {sdkResult.meta.status}, {roundMs(sdkResult.meta.durationMs)} ms
          {sdkMs !== null ? ` (wall ${sdkMs} ms)` : ''}.
        </p>
      )}
      {outcome && (
        <p>
          ktp-kit:{' '}
          {outcome.ms !== null
            ? `${roundMs(outcome.ms)} ms (excludes image decode)`
            : outcome.error !== null
              ? 'did not run to completion (no timing)'
              : 'no timing'}
          .
        </p>
      )}
      {!sdkResult && <p>Run the SDK first (Input section) to fill the &quot;ours&quot; column.</p>}
      {rows && outcome && sdkResult && (
        <>
          <p className="notice" role="note">
            No ground truth: agreement is not accuracy. Normalization for display only:{' '}
            {COMPARE_NORMALIZATION}. Timings are per-engine wall clock; ktp-kit timing excludes
            image decode.
          </p>
          {outcome.error && (
            <p role="alert">
              ktp-kit error (SDK column is unaffected): <code>{outcome.error}</code>
            </p>
          )}
          <table className="review compare">
            <thead>
              <tr>
                <th>Field</th>
                <th>Ours: value</th>
                <th>Ours: confidence</th>
                <th>Ours: status</th>
                <th>ktp-kit: value</th>
                <th>Agreement</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.field}>
                  <th scope="row">{row.field}</th>
                  <td>{row.ours ?? '-'}</td>
                  <td className="num">
                    {confidencePercent(sdkResult.fields[row.field].confidence)}
                  </td>
                  <td>{sdkResult.fields[row.field].status}</td>
                  <td>{row.theirs ?? '-'}</td>
                  <td className={`agreement-${row.agreement}`}>{AGREEMENT_LABEL[row.agreement]}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {outcome.ktpScore !== null && (
            <p>ktp-kit info.ktp_score (its own self-check, not accuracy): {outcome.ktpScore}</p>
          )}
          {outcome.flags.length > 0 && (
            <div>
              <h3>ktp-kit flags (perlu_dicek)</h3>
              {outcome.flags.map((f) => (
                <p key={f.field}>
                  <code>{f.field}</code> {f.reasons.join(', ')}
                </p>
              ))}
            </div>
          )}
          {outcome.extras.length > 0 && (
            <div>
              <h3>ktp-kit extra fields (outside our 14-field scope)</h3>
              {outcome.extras.map((e) => (
                <p key={e.name}>
                  <code>{e.name}</code> {e.value ?? '-'}
                </p>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}

import type { FieldResult, KtpFieldName } from '@internal/ktp-ocr';
import { useEffect, useRef, useState } from 'react';
import { confidencePercent } from '../lib/format';

export function StatusBadge({ status }: { status: FieldResult['status'] }) {
  return <span className={`badge badge-${status}`}>{status}</span>;
}

export function FieldRow({
  name,
  field,
  edit,
  onChange,
}: {
  name: KtpFieldName;
  field: FieldResult;
  edit: string | null;
  onChange: (value: string) => void;
}) {
  const value = edit ?? field.value ?? '';
  return (
    <tr>
      <th scope="row">{name}</th>
      <td>
        <input
          aria-label={`Review ${name}`}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      </td>
      <td className="raw">{field.raw ?? '-'}</td>
      <td className="num">{confidencePercent(field.confidence)}</td>
      <td>
        <StatusBadge status={field.status} />
      </td>
      <td>
        {field.warnings.length === 0
          ? '-'
          : field.warnings.map((w) => (
              <div key={w.code}>
                <code>{w.code}</code> {w.message}
                {w.suggestion !== undefined ? ` (suggestion: ${w.suggestion})` : ''}
              </div>
            ))}
      </td>
    </tr>
  );
}

export function ReviewForm({
  fields,
  edits,
  onChange,
}: {
  fields: Record<KtpFieldName, FieldResult>;
  edits: Record<string, string>;
  onChange: (name: KtpFieldName, value: string) => void;
}) {
  return (
    <table className="review">
      <thead>
        <tr>
          <th>Field</th>
          <th>Reviewed value (editable)</th>
          <th>Raw OCR</th>
          <th>Confidence</th>
          <th>Status</th>
          <th>Warnings</th>
        </tr>
      </thead>
      <tbody>
        {(Object.keys(fields) as KtpFieldName[]).map((name) => (
          <FieldRow
            key={name}
            name={name}
            field={fields[name]}
            edit={edits[name] ?? null}
            onChange={(value) => onChange(name, value)}
          />
        ))}
      </tbody>
    </table>
  );
}

/** File picker + drag-and-drop. The user selects the file themselves; the
 * app never reads any pre-existing directory (e.g. dummy-sample-ktp/). */
export function ImagePicker({
  file,
  previewUrl,
  onFile,
}: {
  file: File | null;
  previewUrl: string | null;
  onFile: (file: File) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);
  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);
  return (
    <div>
      <button
        type="button"
        className={`dropzone${dragging ? ' dragging' : ''}`}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          const f = e.dataTransfer.files[0];
          if (f) onFile(f);
        }}
        onClick={() => inputRef.current?.click()}
      >
        {file ? (
          <p>
            {file.name} ({file.size} bytes)
          </p>
        ) : (
          <p>Drop a KTP image here, or click to choose an image</p>
        )}
      </button>
      <input
        ref={inputRef}
        type="file"
        accept="image/*"
        hidden
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) onFile(f);
          e.target.value = '';
        }}
      />
      <img
        className="preview"
        src={previewUrl ?? ''}
        alt="Selected KTP preview"
        hidden={previewUrl === null}
      />
    </div>
  );
}

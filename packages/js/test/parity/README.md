# Local-only parity harness (Phase 4, Task 8)

Compares our production wasm pipeline against ktp-kit 0.4.2 on the real local
samples in `dummy-sample-ktp/`. **Never run in CI, never committed as
evidence.** The samples are real identity documents.

## Privacy boundary (enforced)

- `dummy-sample-ktp/` is read only at run time, and only by
  `parity-local.mjs` on the owner's machine. The driver refuses to run if the
  directory is missing, git-tracked, or not gitignored.
- Output is **counts and per-field agreement categories only**:
  `match | differ | missing | ours-only | theirs-only` are the only field
  categories. No value, name, NIK, number, filename, or any sample text is
  printed or written. Sample filenames are reduced to indices before
  reporting.
- `tests/scripts/parity-report.test.ts` proves the report schema cannot carry
  sample data (`value`/`raw`/`text` keys are rejected everywhere, free strings
  beyond category/timestamp length are rejected).
- The report is validated before it is written; a schema violation aborts with
  no file written.
- Output goes only to `dist/parity/` (gitignored under `/dist`).

## Run

```sh
make parity-local                 # no gate during bring-up
make parity-local PARITY_ARGS=--gate   # opt-in gate: exit 1 if ours < ktp-kit
```

Prerequisites: `make build` (wasm) and models (`node scripts/fetch-models.mjs`
if missing). The target bundles the ORT runner first, same as
`make test-ort-node`.

## Reading the output

Per sample index (holdout samples, the last two by sorted filename, are flagged
`[holdout]`): our ok-count and ktp-kit ok-count over the 14 shared contract
fields, then per-field categories. `match` means both engines read the field
and the normalized values agree; `differ` means both read but disagree (owner
judges; there is no ground truth); `missing` means neither read it; `ours-only`
/ `theirs-only` mean exactly one engine read it.

NIK is reported twice, because a valid reading and an acceptable reading are
not the same thing:

- Field agreement for `nik` is **digit-level**: `match` means both engines read
  the same 16 digits, whatever either one's validity policy says. `ok` counts
  stay status-based: our stricter structural validation (region dataset and
  encoded birth date) is never lowered to match ktp-kit's looser rule.
- `nikOk ours/ktp` is the count of NIKs that pass one shared structural rule
  (16 digits, plausible encoded day/month, province prefix 11-96) applied
  identically to both sides. `nikDigitsSame` is `true`/`false` when both read
  digits, `null` when at least one read none. `differ` is the number of fields
  both engines read but whose normalized values disagree.

A ktp-kit `ok` NIK with `nik_valid=false` therefore shows up as `nikOk` 0 on
the ktp-kit side and, if the digits agree, `nik=match`: the comparison does not
pretend the invalid reading is a valid one.

This is measurement only: it does not tune any parsing rule (overfitting guard,
plan Task 9).

## Holdout

Owner decision: the holdout is the **last two samples by sorted filename**
(currently indices 4 and 5). They are developed around, not on: rules are
judged by the first four samples and only verified on the holdout.

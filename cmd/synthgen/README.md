# synthgen: synthetic KTP-layout fixture generator

Phase 4 spike (plan Task 6). Generates deterministic, clearly fictitious
KTP-layout fixtures for end-to-end OCR smoke tests. Go stdlib only, built-in
5x7 ASCII bitmap font rendered with 4x supersampling (anti-aliased edges),
black on white, generous margins.

## Privacy boundary

Every generated value is fictitious: names and places carry the `SINTETIS`
marker, the NIK is seeded random digits, and there is no real wilayah
pairing and no real name corpus. `dummy-sample-ktp/` is never read, copied,
or printed by this command.

## Usage

```sh
make synthetic-fixtures            # writes dist/synthetic/ (gitignored)
go run ./cmd/synthgen -out dist/synthetic -seed 20261211 -scale 5
```

Outputs (deterministic for a fixed seed):

- `ktp-clean.png`: the clean fixture (14 KTP-layout label/value lines).
- `ktp-blur.png`: the clean image with a 3x3 box blur (mild distortion).
- `ktp-blur.jpg`: the blurred image saved as JPEG quality 80.

Lines are rendered uppercase: the 5x7 font has uppercase glyphs only and
PP-OCR is case-sensitive, so mixed-case text would render as unreadable
boxes.

## Tests

```sh
go test ./cmd/synthgen/
```

Cover: deterministic bytes for a fixed seed, seed changes bytes, valid PNG
dimensions with ink pixels, fictitious markers in the values, 16-digit NIK,
and exactly the expected output files.

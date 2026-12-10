# ADR-0000: ADR template

## Status

Proposed

## Context

Every architecture decision in this project is recorded as a short ADR so a
future contributor can see what was decided, what was rejected, and when the
decision must be revisited. This file is the template; real ADRs are numbered
`0001`, `0002`, ... and are not rewritten after acceptance (a new ADR
supersedes them).

## Decision

Copy this file for each new ADR. Keep the section headings exactly as below, in
this order. Fill every section; write `TBD after first benchmark` only in
`Revisit criteria` where a threshold genuinely cannot be known yet, and always
name the metric next to it.

## Alternatives

- Free-form notes in a design doc: decisions get lost, rejected options get
  re-litigated. Rejected.
- Decision log table only: no room for context and consequences. Rejected.

## Consequences

- Every ADR has the same shape, so reviewers know where to look.
- `scripts/check-docs.mjs` enforces the heading order and the `Proposed`
  status for Phase 1 ADRs.

## Unresolved risks

- ADRs can drift from the code they describe. Mitigation: revisit criteria
  force a re-read at each phase gate.

## Revisit criteria

- Template changes only when a section proves unusable in practice; decided at
  the Phase 1 review gate.

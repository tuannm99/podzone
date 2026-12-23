# Current Status

Living snapshot of where Podzone recovery stands. Update this at the end of
every sprint (see `docs/04-sprints/sprint-process.md`). This is a pointer and
snapshot, not a spec — link out to the owning doc for detail.

Last updated: 2026-07-11 (ADR/PZEP practice added).

> **Stale.** Everything below predates `frontend-v2` and PZEP-0002 onwards. For
> the current status and work order, see
> [Recovery status, 2026-12-22](./07-problems/recovery-status-2026-12-22.md).

## Read First

- [Documentation Index](./README.md) — canonical doc chain and start-here links.
- [Recovery Plan](./06-recovery/recovery-plan.md) — why we're in recovery mode and the phase plan.
- [Backbone Flow Refactor](./06-recovery/backbone-flow-refactor.md) — the one flow being stabilized right now.
- [Legacy Inventory](./06-recovery/legacy-inventory.md) — what exists, what's verified, what's not.

## Recovery Phase

Currently in **R0 (Documentation Spine) / R1 (Legacy Inventory)**, per
`docs/06-recovery/recovery-plan.md`'s sprint mapping. R2 (backbone
requirement/design) and R3 (contracts) are partially done ahead of schedule
for the store-readiness slice (see below).

## Backbone Flow Status

**2026-12-23:** the whole flow below works on `frontend-v2` in the Docker dev stack, from a
new clone, without manual database or KV edits. See
[Recovery status](./07-problems/recovery-status-2026-12-22.md). The points under it
describe the state before that run.

`sign in -> choose workspace -> request/select store -> onboarding resolves
placement -> open store-scoped Backoffice -> call one protected API`

- Combined store-readiness endpoint (`GET /requests/:id/readiness`) is
  **implemented** in onboarding, but **not yet called by the frontend** and
  **not verified end to end in Docker**. This is the next slice — see
  `docs/06-recovery/backbone-flow-refactor.md` "First Agent-Ready Task
  Candidate".
- Every other backbone capability (session validation, workspace
  membership, tenant DB route resolution, protected Backoffice API) is
  ⚠️ exists-but-unverified-in-Docker. No known code gap; the open work is
  running the stack and confirming the flow, not writing new handlers.

## Decision Records

ADR and PZEP practice now exists (previously referenced by 6+ governance
docs but never actually created — see `docs/08-adr/README.md` and
`docs/09-pzep/README.md` for the backfilled examples):

- [ADR-0001](./08-adr/ADR-0001-mfe-solid-js-not-federation-singleton.md) —
  MFE `solid-js` not a federation singleton.
- [ADR-0002](./08-adr/ADR-0002-npm-vite-alias-not-pnpm-workspaces.md) — npm
  + Vite alias, not pnpm workspaces.
- [PZEP-0001](./09-pzep/PZEP-0001-onboarding-store-readiness-endpoint.md) —
  onboarding store readiness endpoint (backend done, FE integration open).

## Known Doc Debt

- `docs/01-srs/traceability-matrix.md` is filled for the 6 backbone SRS
  IDs (Design/UI spec, Contract/DB, Sprint, Agent task, Verification
  columns) but still `TBD` for non-backbone IDs (IAM-002, CAT-001,
  PARTNER-001, ORDER-001, SETTLEMENT-001) — out of scope until R6.
- `docs/01-srs/podzone-srs.md` backbone requirement IDs lack acceptance
  criteria (single "shall" sentences only).
- `docs/03-architecture-detail-design/12-frontend-edge.md` and
  `13-frontend-solid-audit.md` predate the MFE split and are flagged
  stale inline — not re-verified against current `frontend/` code.

## Not Yet Started

- R4 (implementable slices beyond store readiness), R5 (stabilize runtime
  end to end), R6 (product surface expansion) — do not start R6 work until
  R5 exit criteria in `recovery-plan.md` are met.

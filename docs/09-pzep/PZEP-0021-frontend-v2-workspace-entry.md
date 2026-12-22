# PZEP-0021: frontend-v2 workspace entry — create first workspace, keep URL and session tenant in sync

## Status
Implementing — approved by the owner on 2026-12-22. All tasks are implemented;
QA scenarios 1 and 2 on Docker dev are still to run.

## Date
2026-12-22

## Related Commit
https://github.com/tuannm99/podzone/pull/5

## Requirement Sources
- Business: recovery backbone, `docs/06-recovery/recovery-plan.md`
- Feature: RS1, RS2, RS4, RS7 and the hide-button part of RS6 in
  [Recovery status, 2026-12-22](../07-problems/recovery-status-2026-12-22.md)
- Functional Requirements: SRS-ONB-001, SRS-IAM-001, SRS-BO-001
- Non-functional Requirements: SRS-NFR-001 (tenant isolation), SRS-NFR-002
  (fail closed)
- Acceptance Criteria: see mapping below
- UI Specs: `docs/06-recovery/backbone-flow-refactor.md` "Required Screens"
  (Workspace/store chooser); form behaviour ported from
  `frontend/apps/onboarding/src/pages/admin-home/WorkspaceSetup.tsx`

## Summary
Let a newly registered user create their first workspace in `frontend-v2`, and
make sure the tenant in the URL is always the tenant the session acts on.

## Problem
1. Registration creates a root organization but no tenant. The workspace screen
   then shows an empty state with no action, so a new user cannot continue.
2. Backoffice reads the tenant from the JWT and ignores `X-Tenant-ID`. The app
   switches the session tenant only when a workspace is clicked, so opening
   `/t/A/...` while the session is on B can show B's data under A's URL. Two
   tabs cause the same thing, because the token is shared in `localStorage`.
3. Tenant-scoped pages read `tenantId` once in their constructor. Angular reuses
   a component when only a route parameter changes, so they can keep the old
   tenant.

## Goals
- A new user can go from registration to the store screen without manual data
  edits.
- Every route under `/t/:tenantId` runs with that tenant active, or does not
  open.
- Backoffice refuses a request whose `X-Tenant-ID` contradicts the token.
- Tests cover the auth, tenant and readiness logic this flow depends on.

## Non-Goals
- Creating additional workspaces. The backend requires the platform permission
  `tenant:create` for that.
- Accepting invites, workspace rename, or workspace settings.
- Google sign-in on `frontend-v2`. This PZEP only hides the button.
- Any DB schema or event change.

## Proposed Solution

**Create first workspace.** `OnboardingWorkspaceService` gets
`createWorkspace(name)`. It calls the existing `POST /auth/v1/iam/tenants` with
`name` and a slug derived from it, then `selectWorkspace` on the returned tenant
and navigation to `/t/:tenantId/stores`. The form shows only when the user has
**no membership at all**. A user with only inactive memberships sees an
explanation instead, because the backend would reject the request. If creation
succeeds but the switch fails, the list reloads so the user can select the new
workspace rather than create a duplicate.

**Tenant guard.** A new `tenantGuard` runs after `authGuard` on both
`/t/:tenantId` route trees and calls `AuthService.ensureActiveTenant`. On
failure it redirects to `/` and shows the reason. Pages derive their scope from
the route parameter reactively instead of once in the constructor.

**Backoffice check.** `TenantMiddleware` compares `X-Tenant-ID` with the token's
tenant before authorization. A different, non-empty header is rejected. An
absent header keeps today's behaviour, so other callers are unaffected. This
matches what onboarding already does.

**Mismatch in the app.** When another tab switched the tenant, the Backoffice
GraphQL client receives `TENANT_MISMATCH`, calls `ensureActiveTenant` for the
page's tenant, and retries **a query** once. A mutation is never retried
automatically: the user sees the error and decides.

**Store chooser and login.** Retry is offered exactly for the statuses the
backend can move to `queued`: `failed`, `failed_retryable` and
`pending_platform_setup`. The Google button is hidden.

## Affected Components
- Frontend: `frontend-v2/src/app/{core/auth,features/onboarding,features/backoffice,features/auth/login-page}`, `app.routes.ts`
- Gateway: none
- Backend: `internal/backoffice/tenant_middleware.go`, `graphql_error.go`
- Worker: none
- Database: none
- External Integration: none

## Runtime Flow

```mermaid
sequenceDiagram
  actor User
  participant FE as frontend-v2
  participant GW as gRPC gateway
  participant IAM
  participant Auth
  participant BO as backoffice

  User->>FE: Create workspace (no memberships)
  FE->>GW: POST /auth/v1/iam/tenants
  GW->>IAM: CreateTenant
  IAM-->>FE: tenant, ownerMembership
  FE->>GW: POST /auth/v1/iam/tenants:switch
  GW->>Auth: SwitchActiveTenant
  Auth-->>FE: new access token
  FE->>User: /t/:tenantId/stores

  User->>FE: Open /t/A/... while session is on B
  FE->>GW: tenants:switch (A), from tenantGuard
  FE->>BO: GraphQL, X-Tenant-ID A, token A
```

## API Contract Changes
- Backoffice GraphQL: a non-empty `X-Tenant-ID` that differs from the token's
  `active_tenant_id` returns an error with code `TENANT_MISMATCH`. Previously
  the header was ignored. Document in
  `docs/03-architecture-detail-design/services/backoffice/api-design.md`.
- No change to IAM, auth or onboarding.

## DB Contract Changes
- None.

## Event Contract Changes
- None.

## Permission Changes
- None. `CreateTenant` already allows a user without memberships.

## Error Codes
- New: `TENANT_MISMATCH` (Backoffice GraphQL `extensions.code`).
- Existing, now shown on the form: slug already taken, permission denied.

## Data Ownership
- Unchanged. IAM owns tenants and memberships; auth owns the session's active
  tenant.

## Security Considerations
- Authentication: unchanged.
- Authorization: still enforced by backend services. `tenantGuard` is for
  correctness, not a security boundary.
- Tenant isolation: the Backoffice check is stricter than today and never widens
  access.
- Sensitive data: none added.

## Observability
- Logs: Backoffice logs a mismatch with both tenant IDs, without the token.
- Metrics, traces, alerts: none new.

## Alternatives Considered

### Option A: create a default workspace during registration
Pros:
- No extra screen.

Cons:
- Changes the auth/IAM registration contract, and the user cannot choose a name
  or slug.

### Option B: guard in the frontend only
Pros:
- No backend change.

Cons:
- Does not cover a second tab switching the tenant after the page has opened, so
  wrong data can still be shown.

### Option C: Backoffice takes the tenant from `X-Tenant-ID`
Pros:
- Tabs become independent.

Cons:
- Changes the authorization model for every service that trusts the token. Would
  need its own ADR.

## Test Plan
- Unit (Go): header equal, different, and absent in `TenantMiddleware`.
- Unit (Angular): `createWorkspace` success, slug conflict and failed switch;
  `tenantGuard`; `authGuard`; `platformAdminGuard`; interceptor refresh and
  retry; mismatch retry for a query but not a mutation; `isReadyToOpen`;
  retryable statuses.
- Manual QA: scenarios in
  [Sprint 2](../04-sprints/sprint-02-backbone-on-frontend-v2.md), phase 3.

Commands:

```bash
go test ./internal/backoffice/...
go tool golangci-lint run --timeout=5m ./internal/backoffice/...
cd frontend-v2 && npm run format:check && npm run build && npm run test -- --watch=false
```

## Agent Implementation Plan
Each task is one commit and is reviewable alone.

- TASK-0001: `TENANT_MISMATCH` in Backoffice, Go tests, `api-design.md`.
- TASK-0002: tests for the existing auth interceptor, guards and store status
  helpers, before that code is changed.
- TASK-0003: `tenantGuard`, reactive tenant scope, mismatch handling in the
  GraphQL client. Depends on TASK-0001 and TASK-0002.
- TASK-0004: create-first-workspace form and service. Depends on TASK-0003.
- TASK-0005: retryable statuses and hidden Google button.

Forbidden: changes to `internal/iam`, `internal/auth`, `internal/onboarding`,
protos, migrations or `frontend/`; new dependencies.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: a user with no membership creates a workspace and lands on its store screen | TASK-0004 | Unit + QA 1 |
| AC-2: a taken slug shows an error on the form and keeps the input | TASK-0004 | Unit |
| AC-3: a user with memberships is not offered workspace creation | TASK-0004 | Unit |
| AC-4: opening `/t/A/...` with the session on B shows A's data, or redirects if A is not allowed | TASK-0003 | Unit + QA 2 |
| AC-5: Backoffice rejects a contradicting `X-Tenant-ID` with `TENANT_MISMATCH` | TASK-0001 | Go unit |
| AC-6: after another tab switches tenant, a page never shows the other tenant's data | TASK-0001, TASK-0003 | Unit + QA 2 |
| AC-7: a mutation is not resent automatically after a mismatch | TASK-0003 | Unit |
| AC-8: Retry appears only where the backend accepts it | TASK-0005 | Unit |

## Resolved Questions
- The user can edit the slug. It is prefilled from the name, because slugs are
  unique across the platform and a conflict must be fixable.

## Known Limits
- The store chooser calls onboarding, not Backoffice. If another tab switches
  workspace while it is open, onboarding rejects its requests and the page shows
  an error until it is reloaded. No wrong data is shown. Tracked as RS12.

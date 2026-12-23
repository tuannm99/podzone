# PZEP-0022: Google sign-in on frontend-v2

## Status
Implementing — approved by the owner on 2026-12-22. All tasks are implemented;
a sign-in with a real Google OAuth client is still to run.

## Date
2026-12-22

## Related Commit
https://github.com/tuannm99/podzone/pull/5

## Requirement Sources
- Feature: RS6 in [Recovery status, 2026-12-22](../07-problems/recovery-status-2026-12-22.md)
- Functional Requirements: SRS-AUTH-001, SRS-ONB-001
- Non-functional Requirements: SRS-NFR-002 (fail closed)
- Acceptance Criteria: see mapping below
- UI Specs: none new; behaviour ported from
  `frontend/src/modules/shell/pages/auth/GoogleCallbackPage.tsx`

## Summary
Make "Sign in with Google" work on `frontend-v2`, from the button to the first
workspace, for any number of users.

## Problem
1. `frontend-v2` has no `/auth/google/callback` route, and Docker dev redirects
   to port 3000 (`frontend/`) instead of 3004.
2. Google users are inserted without a username. `users.username` is `UNIQUE`
   with default `''`, so only the first one can be created.
3. Google users get no root organization, unlike password users. Their first
   workspace would belong to no organization.
4. A failed callback leaves the user on a raw JSON response from the gateway.

## Goals
- A new Google user reaches "Create your workspace" and can create one.
- A returning Google user gets the same account.
- Every failure ends on the login page with a readable reason.

## Non-Goals
- Linking a Google identity to an existing password account.
- Other identity providers, or DB schema changes.

## Proposed Solution

**Identity.** A Google account is identified by Google's stable `sub`, stored as
username `google_<sub>`. Email is never used to pick an account that has
an owner.

- Known `google_<sub>`: sign in.
- Unknown, email free: create the user. Registration refuses usernames starting
  with `google_`.
- Unknown, email belongs to an invited account (created by
  `EnsureUserByEmail`, no password, never claimed): the user takes over that
  account and its memberships. Nobody could sign in to it before, so this is not
  account linking.
- Unknown, email already used: refuse with `account_exists` and ask the user to
  sign in with their password. No automatic linking.
- Google does not report the email as verified: refuse.

**Root organization.** The callback calls the same bootstrap step as `Login`,
for Google users too, so a failed attempt is repaired at the next sign-in.

**Browser binding.** The gateway stores the OAuth state in a short-lived,
`HttpOnly`, `SameSite=Lax` cookie at login and requires it to match on callback,
so a sign-in can only finish in the browser that started it. The one-time
exchange code is consumed atomically and left out of gateway logs. The frontend
also marks the tab that starts a sign-in, and refuses an exchange code in any
other tab, so a copied link cannot sign someone into another account.

**Frontend.** A public `/auth/google/callback` page exchanges the code through
`AuthService`, removes it from the browser history, and opens `/`. An `error`
parameter returns to `/login` with a message. The Google button comes back.

**Configuration.** Docker dev's `APP_REDIRECT_URL` defaults to port 3004.

## Affected Components
- Frontend: `frontend-v2/src/app/{core/auth,features/auth}`, `app.routes.ts`
- Gateway: `cmd/grpcgateway` (state cookie, log line)
- Backend: `internal/auth` domain and user repository
- Worker: none
- Database: none (existing columns only)
- External Integration: Google OAuth client configuration

## Runtime Flow

```mermaid
sequenceDiagram
  actor User
  participant FE as frontend-v2
  participant GW as gRPC gateway
  participant Auth
  participant Google
  participant IAM

  User->>GW: GET /auth/v1/google/login
  GW->>Auth: GoogleLogin
  GW-->>User: state cookie, redirect to Google
  Google-->>GW: GET /auth/v1/google/callback
  GW->>GW: state equals cookie
  GW->>Auth: GoogleCallback
  Auth->>Google: exchange code, read user info
  Auth->>IAM: ensure root organization
  GW-->>FE: /auth/google/callback?exchange_code
  FE->>GW: POST /auth/v1/google/exchange
  GW-->>FE: tokens
  FE->>User: workspace screen
```

## API Contract Changes
- `GoogleCallback` answers an expected failure with a redirect to
  `APP_REDIRECT_URL?error=<code>` instead of a JSON error. No proto change.

## DB Contract Changes
- None.

## Event Contract Changes
- None.

## Permission Changes
- None.

## Error Codes
- `account_exists`, `email_unverified`, `session_expired` (state missing,
  expired or not matching), `google_failed`.

## Data Ownership
- Unchanged: auth owns users, IAM owns organizations.

## Security Considerations
- Authentication: see Identity and Browser binding above.
- Authorization, tenant isolation: unchanged.
- Sensitive data: tokens never appear in a URL.

## Observability
- Logs: the error code of a refused sign-in, without email or exchange code.

## Alternatives Considered

### Option A: link to an existing account when the email matches
Pros:
- One account per person without an extra step.

Cons:
- Password registration does not verify email ownership, so a matching email
  does not prove it is the same person. Needs email verification first.

### Option B: a separate identities table
Pros:
- The right model for several providers and for linking.

Cons:
- A schema change that one provider without linking does not need. Do it with
  linking.

## Test Plan
- Unit (Go): two different new Google users; returning user after an email
  change; email in use; unverified email; bootstrap failure then retry; state
  cookie missing or different; exchange code used twice.
- Unit (Angular): successful exchange, failed exchange, each `error` code.
- Manual QA: needs a real Google OAuth client.

## Agent Implementation Plan
- TASK-0001: identity rules and root organization in `internal/auth`.
- TASK-0002: state cookie, error redirect and log change. Depends on TASK-0001.
- TASK-0003: callback page and button in `frontend-v2`, Docker dev default.
  Depends on TASK-0002.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: any number of new Google users can sign in | TASK-0001 | Go |
| AC-2: a returning user gets the same account | TASK-0001 | Go |
| AC-3: a Google user has a root organization before creating a workspace | TASK-0001 | Go + QA |
| AC-4: an email that is already used is refused, not linked | TASK-0001 | Go |
| AC-5: a callback in another browser is refused | TASK-0002 | Go |
| AC-6: every failure ends on `/login` with a message | TASK-0002, TASK-0003 | Go + Angular |
| AC-7: a person added to a workspace by email signs in with Google and gets that account | RS13 | Go |

## Implementation Notes
- The workspace header shows the full name first, because `google_<sub>` is not
  readable.
- Docker dev needs `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` and
  `OAUTH_REDIRECT_URL=http://localhost:8080/auth/v1/google/callback`, with the
  same redirect URL registered at Google.

## Open Questions
- Is refusing an email that already has a password account acceptable for the
  first version? Yes, approved with this PZEP.
- RS13: how do people added to a workspace by email get their account? By Google
  sign-in, approved on 2026-12-22. People without a Google account still need a
  set-password flow by email.

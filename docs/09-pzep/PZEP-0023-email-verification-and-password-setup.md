# PZEP-0023: Email verification and password setup

## Status
Implementing — approved by the owner 2026-12-22. Code done; QA on Docker dev is
open.

## Date
2026-12-22

## Related Commit
[PR #5](https://github.com/tuannm99/podzone/pull/5)

## Requirement Sources
- Feature: RS13 in [Recovery status, 2026-12-22](../07-problems/recovery-status-2026-12-22.md)
- Functional Requirements: SRS-AUTH-001, SRS-IAM-001. SRS-AUTH-001 does not
  mention email ownership or password recovery yet; TASK-0001 adds both.
- Non-functional Requirements: SRS-NFR-002 (fail closed)
- Acceptance Criteria: see mapping below
- UI Specs: none yet; four small screens described below

## Summary
Podzone can send email, so people can prove they own their address, recover a
password, and set the first password of an account somebody else created for
them. Workspace access is given by email only to a verified address.

## Problem
1. Registration accepts any address without checking it, yet workspace access is
   given by email. An address must be proven before it is used that way.
2. A person added to a workspace by email can only get in with Google.
3. A forgotten password cannot be recovered.
4. Podzone cannot send email at all.

## Goals
- A person added by email can set a password and sign in, without Google.
- A forgotten password can be reset by email.
- An unverified account never receives workspace access through its address.

## Non-Goals
- Changing the email of an account.
- Linking Google to an existing password account (PZEP-0022).
- Blocking sign-in, or a person's own first workspace, until they verify.
- Emails for other events, such as orders or adding an existing user.
- A separate notification service.

## Proposed Solution

**One mechanism.** A one-time token is mailed to the address. Using it proves
ownership. There are two purposes:

| Purpose | Sent when | Valid | Effect |
|---|---|---|---|
| `verify_email` | After registration, or on request | 24 hours | Marks the address verified |
| `set_password` | "Forgot password", or an account is created by email | 1 hour, 7 days for a created account | Sets the password, marks the address verified, revokes every session and refresh token |

A new token replaces older ones of the same purpose. Only a SHA-256 hash is
stored. Resetting a password revokes sessions, so whoever held the account
before loses it.

**Created accounts.** `EnsureUserByEmail` sends the `set_password` mail when it
creates an account. The person chooses a username and a password. If the link
expires, "Forgot password" sends a new one. Signing in with Google keeps working
until a password is set; both ways are not combined.

**Giving access.** IAM refuses to add an existing account by email, or accept an
invite, while its address is unverified. The administrator sees that the person
must verify first. Accounts created by email are accepted, because only the
owner of the address can enter them.

A Google account has no password. "Forgot password" for one sends a mail that says
to sign in with Google, without a link to set a password.

**Existing accounts.** Google accounts (`google_<sub>`) are marked verified by
the migration. Password accounts start unverified. They keep signing in and keep
their memberships; a banner offers to send the verification mail.

**Password rule.** At least 8 characters and at most 72 bytes (bcrypt's limit),
for registration and reset. Registration has no rule today.

**Sending.** An output port `Mailer` in auth with an SMTP adapter on Go's
standard library, so no new dependency. Sending happens in the background after
the database commit: responses do not wait for SMTP. A failed send is logged and
counted, and the person can ask again. Docker dev gets a Mailpit container that
catches every mail.

**Screens in `frontend-v2`:** `/verify-email`, `/forgot-password`,
`/reset-password` (also used for the first password), and the banner. Links carry
the token in the URL fragment, which is not sent to servers or in the referrer.
The page uses the token only after a click, so mail scanners do not consume it.

## Affected Components
- Frontend: `frontend-v2/src/app/{core/auth,features/auth}`, both shells (banner)
- Gateway: generated routes only
- Backend: `internal/auth`; `internal/iam` (add by email, accept invite)
- Worker: none
- Database: auth
- External Integration: an SMTP server

## Runtime Flow

```mermaid
sequenceDiagram
  actor Admin
  actor Person
  participant IAM
  participant Auth
  participant SMTP

  Admin->>IAM: add person@example.com to the workspace
  IAM->>Auth: EnsureUserByEmail
  Auth->>Auth: create account, store token hash
  Auth-->>IAM: account, created
  IAM->>IAM: add membership
  Auth->>SMTP: "set your password" link
  SMTP-->>Person: mail
  Person->>Auth: ResetPassword(token, username, password)
  Auth->>Auth: use token, set password, mark verified, revoke sessions
  Auth-->>Person: done, go to sign in
```

## API Contract Changes

| RPC | HTTP | Request | Response |
|---|---|---|---|
| `SendVerificationEmail` | `POST /auth/v1/email:send-verification` | signed-in user | `{}` |
| `VerifyEmail` | `POST /auth/v1/email:verify` | signed-in user, `token` | `{}` |
| `ForgotPassword` | `POST /auth/v1/password:forgot` | `email` | `{}`, always the same |
| `ResetPassword` | `POST /auth/v1/password:reset` | `token, password, username` (first password only) | `{}` |

- `ResetPassword` returns no tokens; the person signs in afterwards.
- `VerifyEmail` works only for the account the link was sent for. Otherwise
  somebody could register another person's address and get it verified when that
  person opens the mail.
- Internal: `EnsureUserByEmailResponse.unclaimed` is true when nobody has signed
  in to the account yet. IAM accepts such an account although it is not verified.
- `UserInfo.email_verified` exists in the contract and is filled from now on.

## DB Contract Changes

`users` gains `email_verified_at TIMESTAMPTZ NULL`. The migration sets it for
usernames starting with `google_`.

New table `auth_email_tokens`:

| Column | Type | Null | Notes |
|---|---|---|---|
| `id` | `TEXT` | no | primary key |
| `user_id` | `BIGINT` | no | references `users(id)`, cascade on delete |
| `purpose` | `TEXT` | no | `verify_email` or `set_password` |
| `email` | `TEXT` | no | the address it was sent to; must still be the user's |
| `token_hash` | `TEXT` | no | unique |
| `created_at`, `expires_at` | `TIMESTAMPTZ` | no | |
| `used_at` | `TIMESTAMPTZ` | yes | set in the same statement that checks it |

Index on `(user_id, purpose)`. Rolling back drops the table and the column.

## Event Contract Changes
- None.

## Permission Changes
- None. `tenant:manage_members` still guards adding members.

## Error Codes
Like the rest of auth and IAM, these are gRPC codes with a message:

- `InvalidArgument` (400): the link is unknown, used, replaced or expired; the
  password or username is not allowed.
- `FailedPrecondition` (400): IAM refuses access for an unverified address.
- `ResourceExhausted` (429): too many verification mails.
- `Unavailable` (503): mail is off or the queue is full.

## Data Ownership
- Auth owns verification and tokens. IAM reads `email_verified` through the
  existing user lookup and stores nothing.

## Security Considerations
- Authentication: tokens have 256 random bits, work once, and are stored hashed.
- Account discovery: `ForgotPassword` answers the same, equally fast, whether the
  address exists or not.
- Abuse: at most 1 mail per minute and 5 per hour for each address, counted in
  Redis. `ForgotPassword` drops a request over the limit without saying so. The
  one mail of a new account is counted but always sent. Limits by client IP belong to the gateway and are not part of this.
- Tenant isolation: unchanged.
- Sensitive data: tokens, links and addresses are never logged.

## Observability
- Logs: purpose, user id and result of each send.
- Metrics: none. The services have no metrics library, and adding one is a
  separate decision. Count the `Mail sent` and `Mail not sent` log lines.

## Configuration And Rollout
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD` (secret),
  `SMTP_FROM`, `SMTP_TLS`, and `APP_PUBLIC_URL` for links.
- Without SMTP settings the services run and log that mail is off.
- With `SMTP_HOST` set, auth does not start if the other settings are incomplete.
- The IAM check has a switch, `iam.require_verified_email` (or
  `IAM_REQUIRE_VERIFIED_EMAIL`): on in Docker dev, off
  elsewhere until mail works there. Otherwise nobody could be added by email.

## Alternatives Considered

### Option A: require verification before the first sign-in
Pros:
- One rule, and no unverified accounts in use.

Cons:
- A mail outage stops every registration, and existing accounts are locked out.

### Option B: an outbox and a mail worker
Pros:
- A mail survives a crash and is retried.

Cons:
- Auth has no outbox, and every mail here can be requested again. Do it when
  mails nobody can request again appear, such as order mails.

### Option C: a mail provider's HTTP API
Pros:
- Delivery reports.

Cons:
- Ties the code to one provider. All common providers accept SMTP.

## Test Plan
- Unit (Go): token used, replaced, expired, and used twice at once; reset revokes
  sessions; limits; equal answers of `ForgotPassword`; IAM refusal and switch.
- Integration: migration on existing users; SMTP adapter against a local server.
- Unit (Angular): each screen's success, error and missing-token state.
- E2E on Docker dev: add by email, read the mail in Mailpit, set a password, sign
  in, open the workspace.

## Agent Implementation Plan
- TASK-0001: SRS text, migration, tokens, `Mailer`, SMTP adapter, Mailpit.
- TASK-0002: the four RPCs, password rule, mails on registration and account
  creation. Depends on TASK-0001.
- TASK-0003: the IAM check with its switch. Depends on TASK-0002.
- TASK-0004: screens and banner. Depends on TASK-0002.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: a person added by email sets a password and opens the workspace | TASK-0002, TASK-0004 | Go + E2E |
| AC-2: a forgotten password can be reset; old sessions stop working | TASK-0002, TASK-0004 | Go + Angular |
| AC-3: an unverified account cannot receive access through its address | TASK-0003 | Go |
| AC-4: a token works once and not after it expires or is replaced | TASK-0001 | Go |
| AC-5: nobody can learn from the answers whether an address has an account | TASK-0002 | Go |
| AC-6: existing users still sign in and keep their workspaces | TASK-0001 | Go + QA |

## Open Questions
- Decided: unverified accounts may sign in and create their own workspace.
- Which SMTP provider will staging and production use? Not needed to start;
  Docker dev uses Mailpit.

# PZEP-0024: Workspace members and the stores they can see

## Status
Implemented — approved on 2026-12-22. Run on the Docker dev stack on 2026-12-23.

Decided with the approval: only `tenant_owner` manages members; `tenant_admin`
does not.

## Date
2026-12-22

## Related Commit

## Requirement Sources
- Business: Flow D "Team access management" in
  [Actors and business flows](../00-project-vision/02-actors-and-business-flows.md)
- Feature: RS19 in [Recovery status, 2026-12-22](../07-problems/recovery-status-2026-12-22.md);
  the `FindPage` gap left open by [PZEP-0018](./PZEP-0018-store-authorization-iam-single-authority.md)
- Functional Requirements: SRS-IAM-001, SRS-BO-001. Neither mentions managing
  members yet; TASK-0001 adds it to SRS-IAM-001.
- Non-functional Requirements: SRS-NFR-002 (fail closed)
- Acceptance Criteria: see mapping below
- UI Specs: none yet; one screen described below

## Summary
A workspace owner can add people, change their role and remove them in
`frontend-v2`. Every member sees in Backoffice exactly the stores they may open.

## Problem
1. `frontend-v2` has no screen for members, so a workspace has one person unless
   somebody calls the API by hand.
2. The Backoffice store list shows only stores whose `owner_id` is the reader. A
   member can open a store but does not see it in the list (RS19).
3. The API is not ready for a screen:
   - The member list has user ids, but no names or emails.
   - Adding somebody who is already a member silently replaces their role.
   - The last owner can be removed or demoted.
   - Removal leaves the person's policies and groups in that workspace behind.
     They apply again if the person is added later.
   - Removal and accepting an invite publish no event, so auth's copy of the
     memberships goes stale.

## Goals
- Add by email with a role, change a role, remove, all in the browser.
- A workspace always keeps an owner.
- The store list and opening a store follow the same decision.

## Non-Goals
- Invites with a link to accept. Adding by email covers the need, and new people
  get a mail to set their password (PZEP-0023).
- A mail to an existing user who is added.
- Access to single stores, custom roles, groups and policies in the UI.
- Leaving a workspace by yourself without `tenant:manage_members`.
- Per-store filtering of the store chooser (onboarding), which still checks
  `store:read` for the whole workspace.

## Proposed Solution

### Roles

| Role | Label | May |
|---|---|---|
| `tenant_owner` | Owner | everything, including members |
| `tenant_admin` | Admin | create, edit, activate and deactivate stores |
| `tenant_editor` | Editor | create and edit stores |
| `tenant_viewer` | Viewer | read |

These are today's permissions; nothing changes. Only an owner manages members.

### Rules for members
IAM enforces these on every path that writes a membership, including the older
`AddTenantMember` and accepting an invite:

- The role must be one of the four above.
- The last active owner cannot be removed or demoted.
- The root of the workspace's organization, normally its creator, cannot be
  removed or demoted. They would keep access through the organization anyway, so
  a "removed" message would be false.
- An owner may remove or demote themselves if the two rules above allow it.

The change locks the tenant row, checks, writes the membership and its outbox
event in one transaction. Two owners who remove each other at once cannot
leave the workspace without one.

Removal also deletes, in the same transaction, the person's policy attachments,
inline policies, permission boundary and group memberships of that workspace.

### Members screen
`/t/:tenantId/members`, inside the shell, with a "Members" item in the menu and a
link on the store chooser, so it works before the first store exists.

- A collection screen (ADR-0008): name, email, role, date added; search by name
  or email, filter by role, sort by role and date, pages, loading, error, empty.
- With `tenant:manage_members`: a form to add by email with a role, a role
  selector for each person, and Remove with a confirmation. Without it, the list
  is read-only.
- The person who cannot be removed is marked "Workspace creator" and has no
  actions. Your own row is marked "You".
- Removing or demoting yourself warns that you lose access, then returns to the
  workspace list or reloads as read-only.

Everybody in a workspace sees the names and emails of its members, as
`tenant:read` already allows for the ids.

### Names and emails
They belong to auth. For each page IAM asks auth for the users with those ids,
through the existing `ListUsers`, which filters by id and searches name and email.
For a search it first asks which members of this workspace match, then queries
its own table with those ids. If auth does not answer, the list fails with a
retry instead of showing numbers.

### Store list
Backoffice drops the `owner_id` filter and asks IAM which stores the reader may
see:

1. Read the ids of the stores in the tenant's schema.
2. Ask IAM once for `store:read` on those stores.
3. Query the page with `id IN (allowed)`, so totals and pages stay right.

IAM answers with the same evaluator that decides on opening a store. It loads the
statements once and evaluates each store in memory. The `stores` field no longer
needs `store:read` on `*`: the answer for each store decides, and somebody who may
read none gets an empty list. If IAM does not answer, the list fails.

`owner_id` stays as information about who created the store.

## Affected Components
- Frontend: `frontend-v2/src/app/features/members` (new), shell menu, store chooser
- Gateway: generated routes, and REST collection filters. The gateway dropped
  `collection.filters[N]` without an error, so no REST list could be filtered;
  the role filter needs it. The fix applies to every REST list.
- Backend: `internal/iam`, `internal/auth` (projection),
  `internal/backoffice` (store list)
- Worker: auth's existing IAM projection consumer handles one more event
- Database: none
- External Integration: none

## Runtime Flow

```mermaid
sequenceDiagram
  actor Member
  participant BO as Backoffice
  participant DB as Tenant schema
  participant IAM

  Member->>BO: stores(page, search)
  BO->>DB: ids of all stores
  BO->>IAM: CheckPermissionForResources(store:read, ids)
  IAM->>IAM: load statements once, decide for each store
  IAM-->>BO: allowed ids
  BO->>DB: page where id IN allowed
  BO-->>Member: stores and total
```

## API Contract Changes

| RPC | HTTP | Change |
|---|---|---|
| `ListTenantMembers` | `GET /auth/v1/iam/tenants/{tenant_id}/members` | response adds `users` (`DirectoryUser` for the members on this page) and `root_user_id` (0 if none) |
| `UpdateTenantMemberRole` (new) | `PATCH /auth/v1/iam/tenants/{tenant_id}/members/{user_id}` | body `role_name`; returns the membership |
| `AddTenantMemberByIdentity` | `POST /auth/v1/iam/tenants/{tenant_id}/members:resolve` | an existing member is refused instead of replaced |
| `RemoveTenantMember` | `DELETE /auth/v1/iam/tenants/{tenant_id}/members/{user_id}` | same shape, new rules |
| `CheckPermissionForResources` (new, IAM query service) | none | `tenant_id, user_id, permission, resources` (at most 500) → `allowed_resources`; only for the caller's own user, like `CheckPermission` |

Backoffice sends several requests for more than 500 stores. IAM asks auth for at
most 100 users at a time, the page limit of `ListUsers`. GraphQL has no change in
shape; `stores` returns more stores to members who are not the creator.

## DB Contract Changes
- None. Rows left by earlier removals stay: they cannot be told apart from
  policies of organization administrators, who may have no membership row.

## Event Contract Changes
- `tenant.member.removed` (new) on `podzone.iam.events`: `tenant_id`, `user_id`.
  Auth deletes the row in `iam_tenant_memberships_projection`.
- `tenant.member.added` is also published for a role change and an accepted
  invite. The payload is unchanged and consumers already upsert.

The projection may be behind for a moment. Access does not depend on it: IAM
decides on each request.

## Permission Changes
- None. `tenant:read` for the list, `tenant:manage_members` for changes.

## Error Codes
- `InvalidArgument` (400): the role is not a workspace role.
- `AlreadyExists` (409): the person is already a member.
- `FailedPrecondition` (400): last owner, workspace creator, or unverified email.
- `NotFound` (404): not a member.
- `PermissionDenied` (403): no `tenant:manage_members`.
- `Unavailable` (503): auth did not answer for names and emails.

## Data Ownership
- IAM owns memberships and decisions, auth owns names and emails, Backoffice owns
  stores. IAM stores no user data and does not learn store names.

## Security Considerations
- Authorization: backend only. The screen hides actions but protects nothing.
- Tenant isolation: IAM sends auth only ids of the workspace being read.
  Store ids come from the tenant's own schema.
- Loss of access: a removed or demoted person is refused on the next request; no
  sign-out is needed.
- Audit: add, role change and removal are recorded with actor, person and role.

## Observability
- Logs: failed calls from IAM to auth and from Backoffice to IAM, without emails.
- Metrics: none; the services have no metrics library.

## Rollout
Deploy auth first, so it knows the new event, then IAM, then Backoffice and the
frontend. The old Backoffice keeps working with the new IAM.

## Alternatives Considered

### Option A: drop the `owner_id` filter and nothing else
Pros:
- One line, right for today's default roles.

Cons:
- Shows stores that a policy denies. PZEP-0018 rejected it for this reason.

### Option B: IAM lists the resources a user may access
Pros:
- One general API for every service.

Cons:
- IAM does not know which stores exist, and a policy with a pattern or condition
  cannot be turned into a list of ids.

### Option C: copy names and emails into IAM
Pros:
- Search and sort by name in one query.

Cons:
- A second copy of personal data to keep in step.

## Test Plan
- Unit (Go): each member rule on each path; the batch decision equals
  `CheckPermissionForResource` for allow, deny, boundary, organization policy and
  session policy; more ids than one request holds.
- Integration (Postgres): two owners removing each other at once; removal deletes
  every leftover; store list with a denied store, right totals and pages.
- Unit (Angular): with and without `tenant:manage_members`, creator and own row,
  each error, removing yourself.
- E2E on Docker dev: owner adds an editor by email; the editor sets a password,
  sees the store in the list and opens it; the owner removes them; their next
  click is refused.

## Agent Implementation Plan
- TASK-0001: SRS text; IAM member rules, `UpdateTenantMemberRole`, cleanup on
  removal, events; auth projection of `tenant.member.removed`.
- TASK-0002: names, emails and search in `ListTenantMembers`.
- TASK-0003: `CheckPermissionForResources` and the Backoffice store list (RS19).
- TASK-0004: the members screen. Depends on TASK-0001 and TASK-0002.

TASK-0003 is independent and can ship first.

## Acceptance Criteria Mapping

| AC | Task | Test |
|---|---|---|
| AC-1: an owner adds, changes and removes a member in the browser | TASK-0001, 0004 | Go + Angular + E2E |
| AC-2: a workspace never loses its last owner or its creator | TASK-0001 | Go + Postgres |
| AC-3: adding an existing member does not change their role | TASK-0001 | Go |
| AC-4: a person removed and added again has only the new role | TASK-0001 | Postgres |
| AC-5: the list shows names and emails, and search finds them | TASK-0002, 0004 | Go + Angular |
| AC-6: a member sees every store they may open and no other, with right totals | TASK-0003 | Go + Postgres |
| AC-7: a member without `tenant:manage_members` cannot change anything | TASK-0001, 0004 | Go + Angular |

## Open Questions
- Should an Admin manage members too? Flow D says "owner or admin"; today only
  the owner may. Proposed: keep owner only. An admin who manages members could
  make themselves owner, so it would need an extra rule.

# Agent Working Rule

Podzone is developed with **Spec-first Vertical Slice Delivery**. Agents are
allowed to implement only after the target behavior is traceable to
requirements, architecture, contracts, and a scoped task.

## Delivery Chain

```text
Business need
  -> Requirement
  -> Use case
  -> Functional / non-functional requirement
  -> UI / mockup spec when frontend is involved
  -> Acceptance criteria
  -> PZEP when cross-component
  -> Architecture / component spec
  -> API / DB / event / permission contract
  -> Agent task
  -> Code
  -> Test
  -> Review
```

## Document Layers

| Layer | Current Podzone Location | Purpose |
|---|---|---|
| Governance | `docs/00-governance` | Rules, gates, naming, review, traceability |
| Product / BA | `docs/00-project-vision` | Why the product or feature exists |
| SRS | `docs/01-srs` | What the system must do and traceability |
| Architecture overall | `docs/02-architecture-overall` | C4, system context, containers, ownership |
| Detail design | `docs/03-architecture-detail-design` | Records, roles, actions, jobs, deployment |
| Sprints | `docs/04-sprints` | Approved vertical slices |
| Process | `docs/05-process` | SDLC templates and task format |
| Recovery | `docs/06-recovery` | History of the first code base |
| Problems | `docs/07-problems` | Evidence and dated issue notes |

## Implementation Gates

An agent must not code if any required item is missing:

- requirement or recovery source;
- use case or workflow when user behavior is involved;
- acceptance criteria;
- PZEP or architecture decision for cross-component work;
- API/DB/event/permission contract for integration work;
- component or module boundary;
- allowed files or allowed folders;
- forbidden changes;
- validation commands.

If missing, stop and respond:

```text
Cannot implement safely because these required documents are missing:
- ...
```

Review-only work is allowed without a ready implementation task, but it must not
modify source code. A review-only response must report findings, missing
documents, validation results, and the next documentation or implementation gate
needed before fixes begin.

## PZEP Rule

PZEP means **Podzone Enhancement Proposal**. It is required for:

- FE + BE + DB features;
- changes of routes or actions;
- permission/security changes;
- background jobs;
- service boundary or data ownership changes;
- external integration changes.

A PZEP explains the feature-level solution. It is not a business requirement and
does not replace ADRs for architecture decisions.

Minimum PZEP sections:

- status;
- requirement sources;
- goals and non-goals;
- proposed solution;
- affected components;
- runtime flow;
- API/DB/event/permission changes;
- test plan;
- agent implementation plan.

## Contract Rule

A contract must exist before anything uses it. It is in the
[design of the service](../03-architecture-detail-design/services/podzone/README.md): records with their fields and rules,
actions with input and answer, roles, jobs and files. Agents must not invent fields, routes, error codes or permissions
outside of it.

## Backend Rules

- Rules are in `internal/podzone/domain`, without storage, HTTP or metap.
- `entities` declares records, `guard` refuses plain changes that break a rule, and actions write what belongs together in
  one transaction.
- Every record of a store goes through `entities.StoreRecord`, and `roles` says who may do what with it.
- metap authorizes each request. A rule about a store needs a test that another store cannot break it.
- The service follows [twelve-factor](./twelve-factor.md).

## Frontend Rules

- A page of `web/` puts parts of `platform-ui` together. A missing general part goes into `platform-ui` or `design-system`.
- Calls go through `apiFetch` or the hooks of `platform-ui`, to documented routes only.
- `editor/src/core` has no React, and `editor/src/state` neither.
- A list shows loading, empty, error, search, filters and pages.
- A check of permissions in the browser is a help for the person, never a protection.

## Database Rules

- Migrations are written by `go run ./cmd/podzone migrate generate <name>` and reviewed. A merged one never changes.
- Each workspace has a database of its own. A record of a store has its `storeId`, and unique fields are unique in the
  store.

## Agent Task Rule

Every coding task must state:

- requirement source;
- acceptance criteria;
- PZEP/ADR when applicable;
- component/module;
- contract links;
- allowed files;
- forbidden changes;
- implementation steps;
- validation commands.

Agents must keep changes scoped. Unrelated refactors, dependencies, modules,
tables, and public contract changes are rejected by default.

## Required Handoff

After implementation, agents must report:

- summary of behavior changed;
- changed files;
- tests and checks run;
- skipped checks with reason;
- risks and follow-up;
- suggested commit message.

## Final Priority

```text
Correctness > Traceability > Simplicity > Consistency > Speed
```

# Agent Task Template

Use this prompt shape when assigning work to Claude, Codex, or another coding
agent.

```text
You are working in the Podzone monorepo.

Task:
<One small task only.>

Goal:
<What should work after this task.>

References:
- CLAUDE.md
- docs/00-governance/agent-working-rule.md
- agent/SKILL.md
- <feature spec>
- <architecture doc>
- <existing code file>

Scope:
You may modify:
- <file or folder>
- <file or folder>

Out of scope:
- Do not change API contracts unless listed above.
- Do not create new packages unless listed above.
- Do not modify database schema unless listed above.
- Do not refactor unrelated code.
- Do not add dependencies unless explicitly required.

Architecture rules:
- Controllers are inbound adapters only.
- Interactors own usecase orchestration.
- Domain must not import infrastructure.
- Usecases depend on ports, not adapters.
- Repositories must be tenant-aware where applicable.
- Frontend components must not call services directly.
- Frontend must not call IAM permission-check endpoints as authorization probes.

Acceptance criteria:
- <Criterion>
- <Criterion>

Validation:
- Run: <command>
- Run: <command>

Handoff:
- Changed files
- Behavior changed
- Verification results
- Known gaps
- Suggested commit message
```

## Good Task Example

```text
Task:
Let an operator add a note to a fulfillment.

Goal:
The next person who opens it knows what was agreed with the partner.

References:
- CLAUDE.md
- docs/01-srs/backoffice/SRS-ORDER-001-order-operations.md
- docs/03-architecture-detail-design/services/podzone/README.md

Scope:
You may modify:
- internal/podzone/domain/orders, internal/podzone/ordering and their tests
- web/src/orders
- the README of the service

Out of scope:
- Other actions.
- metap and platform-ui.

Acceptance criteria:
- The action `note` takes up to 2,000 characters and refuses an empty text.
- A viewer cannot use it, and nobody can use it for another store.
- The page of the fulfillment shows the notes, the newest first.

Validation:
- go test ./internal/podzone/...
- cd web && pnpm format:check && pnpm lint && pnpm test && pnpm build
```

## Bad Task Example

```text
Build orders properly and clean the UI.
```

This is too broad. It has no contract, no file scope, no done criteria, and no
verification target.

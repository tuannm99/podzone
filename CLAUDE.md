# CLAUDE.md

When working in this repository, do not use any plugins, including superpower.

## Read first

1. `docs/00-governance/agent-working-rule.md`
2. `docs/02-architecture-overall/README.md`
3. `docs/03-architecture-detail-design/services/podzone/README.md`: records, roles, actions, jobs
4. For `web/` and `editor/`: their `README.md`
5. The CLAUDE.md of [metap](https://github.com/metap-org/metap) before a change there

`docs/README.md` lists the rest. ADRs, PZEPs, sprints and problems are history: they describe the code of their time.

## Agent rules

- Do not start coding from broad requirements. Use a PZEP, a sprint slice or an agent task that links to requirements,
  contracts, acceptance criteria and verification. If something required is missing, stop and report it.
- Keep changes scoped to the requested slice. Do not refactor unrelated code.
- Do not add services, packages, tables or dependencies without a requirement or an architecture decision.
- Do not invent fields, routes or error codes outside of the documented contract. Change the docs with the contract.
- Do not bypass the separation of workspaces and stores or a permission check. A check in the browser is no security
  boundary.
- Something general that is missing belongs in metap, `tenant-manager`, `platform-ui` or `design-system`, not in a package
  or component here.

## Code

- `entities` declares the records. metap makes tables, REST routes, checks and history from them. Run
  `go run ./cmd/podzone migrate generate <name>` after a change, read the SQL, and never edit a migration that was merged.
- A record of a store goes through `entities.StoreRecord`, and `roles` needs a line for it. A test fails without one.
- `domain/...` has the rules without storage, HTTP or metap. `guard` refuses plain changes that break a rule. An action in
  `ordering` or `media` reads, applies the rules and writes in one transaction.
- Work that takes long is a job in the queue of metap. It can run twice, so it must bear that.
- The document of a design is read by `internal/podzone/domain/design` and by `editor/src/core`. Change both.
- A page of `web/` puts parts of `platform-ui` together. `editor/src/core` has no React.

## Commands

```bash
go test ./internal/podzone/...     # needs Docker
make test lint fmt
go run ./cmd/podzone migrate generate --check
make dev                           # the whole stack; then `make dev-check` in another terminal
make orders-target                 # 500 orders a second, on a computer with 16 CPUs
make e2e                           # an order through the pages in a browser, needs `make dev`
cd web && pnpm format:check && pnpm lint && pnpm test && pnpm build      # the same in editor/
```

CI does not run tests. Run them before a push. The user runs the Docker stack and dev servers: do not start another one
unless asked.

## Handoff

Report what changed in behavior, the changed files, the checks that ran, those that did not with the reason, and risks.
When behavior, contracts or architecture change, update the numbered docs in the same pull request.

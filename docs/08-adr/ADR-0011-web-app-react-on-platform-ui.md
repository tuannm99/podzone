# ADR-0011: The web app is React on `platform-ui`

## Status
Accepted by the project owner with [PZEP-0031](../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md). Replaces
[ADR-0007](./ADR-0007-frontend-v2-sole-active-app-frontend-frozen.md), and with it ADR-0006 and ADR-0008 for new work.

## Date
2026-12-23

## Context

The new service `podzone` runs on metap. metap has a library of screens, `@metap/platform-ui`, on the components of
`@metap/ui`: sign-in, account, members, roles, policies, and lists and forms made from the metadata of an entity. Both
are React. The active app, `frontend-v2`, is Angular and talks to services that go away in step B.

## Decision

- New web work goes into `web/`: React, Vite, TypeScript, pnpm, on `@metap/platform-ui`.
- `frontend-v2/` is frozen, like `frontend/`. Both stay as a reference until step E, which deleted them.
- `web/` holds what is about Podzone: pages, texts, the menu, screens that metadata cannot describe. What any product on
  metap could use goes into `platform-ui` or `design-system`.
- The design editor is another React project, `editor/`, with a build of its own (step D).
- One build serves all workspaces. The address in the browser says which one, see
  [the service](../03-architecture-detail-design/services/podzone/README.md#workspaces). There is no list of workspaces.
- Hiding a menu entry is only for looks. The server checks every request.

## Alternatives considered

- **Keep Angular, call the REST API of metap.** The screens for members, roles, policies, sign-in with a second factor
  and generated lists would be written again. This is most of the app.
- **Angular with React parts in it.** Two frameworks in one page, two sets of styles.

## Consequences

- About 600 lines give sign-up, sign-in, stores, partners, members with roles in stores, roles and policies.
- The team needs React. The screens for mockup and design are written again in step D.
- **Until both packages are on npm, `web/` needs their checkouts next to this repository.** CI checks out
  two fixed commits for it. The image of the pages takes a build that was made outside of it.

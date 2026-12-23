# Podzone web app

The web app of Podzone, in Angular 22. It is the only frontend under development; `frontend/` is
frozen ([ADR-0007](../docs/08-adr/ADR-0007-frontend-v2-sole-active-app-frontend-frozen.md)). The rules
for code are in the [style guide](../agent/ANGULAR_STYLE_GUIDE.md).

## Run it

`make docker-dev` in the root folder starts it with all services on <http://localhost:3004>, with hot
reload. See the [main README](../README.md).

Without Docker, while the services run:

```bash
npm ci
npm start -- --port 3004
```

## Folders in `src/app`

| Folder | Content |
|---|---|
| `core/` | sign-in, guards and what every screen needs |
| `shared/` | components and helpers that several screens use |
| `shell/` | the frame with navigation |
| `features/auth` | sign in, register, email verification, passwords |
| `features/onboarding` | choose or create a workspace, request a store |
| `features/backoffice` | stores, products, orders, fulfillment |
| `features/backoffice/design` | the design editor and its trial at `/design` |
| `features/members` | members of a workspace |
| `features/admin` | platform admin console |

The format of a design is described in
[Design Document](../docs/03-architecture-detail-design/services/design/document.md). It must stay
the same here and in `internal/design/domain`.

## Before you push

```bash
npm run format
npm run format:check
npm run build
npm run test
```

The tests use [Vitest](https://vitest.dev/). There are no end-to-end tests in the repository.

The app is built with native federation and exposes `./Component`
(see `federation.config.mjs`), but no other app loads it.

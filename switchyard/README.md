# switchyard

Stands between the edge and the [cells](../docs/09-pzep/PZEP-0063-pods-of-a-cell.md), and sends each request to the cell of its
workspace. An environment where all cells share their programs does not need it.

In a switchyard each wagon goes onto the track of its train. Until 2026-12-25 this program was called `nextgen-gateway`, and
`cellproxy` in deployments.

```
caller -> edge (Caddy) -> switchyard -> podzone, storefront or checkout of a cell
                              |
                              `-> tm.tm_tenants: the cell of each workspace
```

It checks no permission. A wrong answer sends a request to a cell that refuses it. Limits for each caller are the task of the edge.

## What it does

1. **Whose request is it?** The session (cookie `metap_session` or a bearer token) says it, then `X-Tenant-ID`, then the address.
2. **In which cell?** The list of `tenant-manager` says it. The answer counts for 30 seconds. After that it is still used for up to an
   hour while a new one comes, so a list that hangs or is away stops nobody who was here before.
3. **The cell says no?** With 421 and `X-Tenant-Elsewhere` it names a workspace that it does not serve. `switchyard` asks the list
   again and sends the request once more, if the body has at most 1 MB.
4. **A cell hangs?** Each service of each cell has 1,000 places. More requests get a 503 at once, so one cell takes no place of another.

A request without a workspace goes to the cell `default`. WebSockets go through.

| Port | Service | Setting |
|---|---|---|
| 4001 | podzone | `PODZONE_URL` |
| 4002 | storefront | `STOREFRONT_URL` |
| 4004 | checkout | `CHECKOUT_URL`. Without it nobody can order |
| 4005 | `/health`, `/ready`, `/metrics` | |

| Setting | |
|---|---|
| `TENANT_MANAGER_DATABASE_URL` | The list of workspaces, behind a PgBouncer in the same network |
| `TENANT_CELLS` | The cells besides `default`, such as `b,c`. Each has its own `PODZONE_URL_B` and so on |
| `LOG_FORMAT` | `json` for a line of JSON for each error, with the `X-Request-ID` that the caller sent. Else text |
| `SHUTDOWN_DELAY_SECONDS` | How long it still answers after it was told to stop. 0 by default |

## Files

| File | |
|---|---|
| `src/config.rs` | The settings |
| `src/registry.rs` | Finds the workspace and its cell, and remembers them |
| `src/proxy.rs` | Sends a request to its cell |
| `src/state.rs` | Health and measures |
| `src/app.rs` | Listens and stops |
| `src/tests.rs` | The whole way, over real connections |

```bash
cargo fmt --check && cargo clippy --all-targets -- -D warnings && cargo test
```

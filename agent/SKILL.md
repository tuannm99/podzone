# Go conventions for Podzone

The structure of the code is in [CLAUDE.md](../CLAUDE.md) and in the
[design of the service](../docs/03-architecture-detail-design/services/podzone/README.md). This page is about style.

- Look into metap before you write a helper. If it is general and missing, propose it there.
- Return errors with context and `%w`. Refuse a request with the errors of metap, so that the API answers with the right
  status. Use sentinel errors for what a caller must tell apart.
- `context.Context` is the first parameter and never stored in a struct.
- An interface is small and belongs to the package that uses it. Return concrete types.
- No global state besides what is registered at start. No work in `init` besides that.
- Money is counted in the smallest unit of its currency, in `domain/money`. Never use floats for it.
- Log with `log/slog` to stdout. Do not log secrets, signed links or the contact of a buyer.
- A goroutine has an owner that ends it and waits for it.
- Write the code so that a comment is not needed. A comment says why, in one or two lines.
- Tests use `testify`. Rules get table tests without a database; what a query must keep apart gets a test with
  `internal/podzone/shoptest`, which makes a workspace in a real Postgres.
- Format with `make fmt`. Lines have at most 120 characters.

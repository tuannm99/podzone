# Twelve-Factor App Rules

How the service follows the [twelve-factor app](https://12factor.net).

| Factor | Rule here |
|---|---|
| Codebase | One repository. What several products need is in metap, not copied |
| Dependencies | Pinned in `go.mod` and `pnpm-lock.yaml`. Go tools run with `go tool` |
| Config | Environment variables only. The list is in `cmd/podzone/main.go` and in the docs of metap. No real secret in the repository; those in `deployments/docker` are for development |
| Backing services | PostgreSQL, S3 and SMTP are addresses in the environment |
| Build, release, run | One image for each release. Migrations run in a job before the services |
| Processes | Nothing that must survive a restart is in memory or on the disk of a container |
| Port binding | `PORT` |
| Concurrency | More copies of the same image. `JOBS_SLOTS` says how many jobs a copy does |
| Disposability | On `SIGTERM` a copy finishes its requests, and gives its jobs back to the queue |
| Dev/prod parity | Docker dev has the same programs and storage as staging. No code asks which environment it is in |
| Logs | `log/slog` to stdout |
| Admin processes | Commands of the same program: `podzone migrate`, `podzone import-templates` |

# Deployment

Parent index: [03 Architecture Detail Design](./README.md). The programs are described in
[02 Architecture Overall](../02-architecture-overall/README.md).

## Development

`make dev` runs `deployments/docker/metap.yml`: PostgreSQL, SeaweedFS (S3), Mailpit, `tenant-manager`, `podzone` twice, and
Caddy on port 8090, which sends requests to the two services by path. Vite serves `web/` and `editor/` outside of Docker.
Ports, databases and keys are for this computer only.

## Kubernetes staging

`deployments/kubernetes/staging` has everything for one cluster:

| Path | Content |
|---|---|
| `persistent/` | Postgres with a copy each night, SeaweedFS, and a copy of both outside of the cluster |
| `metap/` | our services |
| `secrets.example.env` | every key of the secret `global-secrets` |
| `offsite.example.env` | the storage outside of the cluster, secret `offsite-backup` |
| `cert.yml`, `devops/` | an issuer for certificates, and SonarQube |

In `metap/`:

| File | Content |
|---|---|
| `config.yml` | settings that all share: domain, storage, mail |
| `setup.yml` | a job: databases, migrations, also of each workspace, and the blank products |
| `services.yml` | `tenant-manager`, `podzone` (2), `podzone-worker`, `podzone-edge` (2) |
| `ingress.yml` | `podzone.tuannm.uk` and `*.podzone.tuannm.uk`, both to the edge, and `s3.tuannm.uk` to SeaweedFS |

```mermaid
flowchart LR
    B["Browser"] --> I["Ingress"] --> E["podzone-edge: Caddy with web/ and editor/"]
    E --> P["podzone"]
    E --> T["tenant-manager"]
    P --> PG["Postgres: one database for each workspace"]
    T --> PG
    W["podzone-worker"] --> PG
    P --> S3["SeaweedFS"]
    W --> S3
    B -->|"signed links"| S3
```

The edge, `deployments/edge/Caddyfile`, serves the pages and sends the rest to the two services by path. Limits, sign-in
and permissions are in the services.

First time: set `SMTP_*` in `config.yml`, as a sign-up needs a mail. Then:

```bash
kubectl create secret generic global-secrets --from-env-file=<your copy of secrets.example.env>
kubectl apply -f deployments/kubernetes/staging/persistent/postgres/single.yml
kubectl apply -f deployments/kubernetes/staging/persistent/postgres/backup.yml
kubectl apply -f deployments/kubernetes/staging/persistent/seaweedfs/single.yml
# The keys that sign the sessions.
docker build -t podzone-metap -f deployments/docker/metap/Dockerfile .
for name in podzone tenant-manager; do
  mkdir -p tmp/keys/$name
  docker run --rm --user $(id -u) -v $PWD/tmp/keys/$name:/keys --entrypoint dev-tools podzone-metap gen-jwks-key /keys 1
  kubectl create secret generic $name-keys --from-file=tmp/keys/$name
done
make k8s ENV=staging
```

Then remove `tmp/keys`. For a new version run only the last line.

### Copies of the databases

`persistent/postgres/backup.yml` dumps every database at 19:17 UTC and keeps the last 14 copies. They hold the data of all
workspaces, so guard them like the databases. Make one now, and look at what it says:

```bash
kubectl create job --from=cronjob/postgres-backup postgres-backup-now
kubectl logs -f job/postgres-backup-now
```

To restore one database, start a pod with `postgres:15` that has the claim `postgres-backup` at `/backup` and the
variables of the job. This replaces the database with the copy, and everything after the copy is lost. The other
workspaces go on, and the services connect again by themselves:

```bash
dropdb --force <database> && pg_restore --create --exit-on-error -d postgres /backup/<copy>/<database>.dump
```

`podzone` and `tenant_manager` are the databases of the services, and each `tenant_...` is a workspace. On an empty server
run `globals.sql` first.

### A copy outside of the cluster

Those copies are on the disk of the cluster, and pictures that people uploaded cannot be made again.
`persistent/offsite.yml` takes both to another storage at 20:17 UTC: any that speaks S3, such as Cloudflare R2, AWS S3 or
Wasabi. Without it, a broken disk loses everything.

1. Make a private bucket at a provider, and a key that only opens this bucket.
2. Fill in a copy of `offsite.example.env` outside of the repository. Then:

```bash
kubectl create secret generic offsite-backup --from-env-file=<your copy of offsite.example.env>
kubectl apply -f deployments/kubernetes/staging/persistent/offsite.yml
kubectl create job --from=cronjob/offsite-backup offsite-backup-now
kubectl logs -f job/offsite-backup-now      # ends with "done"
```

The bucket has `postgres/` and `pictures/` as they are in the cluster. What is gone in the cluster moves to
`removed/<day>/` and stays there for 30 days. A run that fails removes nothing.

To restore, start a pod with `rclone/rclone:1.71`, the variables of the job and the volume `postgres-backup` at `/backup`,
writable. Then restore a database as above:

```bash
rclone copy there:$OFFSITE_BUCKET/postgres /backup
rclone copy there:$OFFSITE_BUCKET/pictures here:$S3_BUCKET
```

Keep copies of `global-secrets` and of the two secrets with keys (`podzone-keys`, `tenant-manager-keys`) in a password
manager. They are in no copy, and `SECRETS_ENCRYPTION_KEYS` cannot be made again.

**Status on 2026-12-24: not applied to a cluster.** The job and the services were run with Docker, with the commands,
users and variables of these files, on an empty Postgres 15. Sign-up, the design editor, images, an order and a trial
worked in a browser. The script of the copies ran against Postgres 15 and 16, and a workspace was restored from one
while the services ran. The script of the copy outside ran between two SeaweedFS, and a deleted picture came back.

- It needs DNS for every name under `podzone.tuannm.uk`. `/etc/hosts` cannot do that.
- With TLS: a wildcard certificate, which needs a DNS challenge, `https` in `PUBLIC_APP_URL` and `S3_PUBLIC_ENDPOINT`, and
  no `COOKIE_SECURE`.
- `tenant-manager` makes a database for each sign-up, so its user must be allowed to.
- Postgres is what limits how many workspaces work at once, not how many there are. A connection takes 6 to 8 MB of it.
  A copy of a service has up to 4 for a workspace at work, one after 20 quiet seconds, and none after 10 quiet minutes.
  With three copies that is about 20 MB for each workspace that somebody used in the last 10 minutes, and more while
  pages load. The limit of 1 GB is then enough for about 40, an estimate from 12 workspaces in Docker. Watch the memory
  and `pg_stat_activity`. Raise the limit, or lower `pool_max_conns`, before you raise the number of copies.
- Change the password of Postgres in `postgres-credentials` before anybody outside can reach the cluster.

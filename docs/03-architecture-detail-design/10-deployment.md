# Deployment

## Local Docker Runtime

```mermaid
flowchart TB
    subgraph Browser
        UI["Web app (frontend-v2) :3004"]
    end

    subgraph Edge
        APISIX["APISIX :9080"]
        GRPCGW["gRPC Gateway :8080"]
        BO["Backoffice :8000"]
        ONB["Onboarding HTTP :8800"]
    end

    subgraph Services
        AUTH["Auth API gRPC :50051"]
        AUTHW["Auth Worker"]
        IAM["IAM API gRPC :50053"]
        IAMW["IAM Worker"]
        PARTNER["Partner gRPC :50054"]
        MOCKUP["Mockup gRPC :50055"]
        MOCKUPW["Mockup Worker"]
        DESIGN["Design gRPC :50056"]
        DESIGNW["Design Worker"]
    end

    subgraph Infra
        PG["Postgres / PgBouncer :5432/:6432"]
        REDIS["Redis :6379"]
        MONGO["Mongo :27017"]
        RUNTIME_KV["Mongo runtime_kv"]
        KAFKA["Kafka KRaft :9092"]
        ETCD["etcd :2379"]
        S3["SeaweedFS (S3) :8333"]
    end

    UI --> APISIX
    APISIX --> GRPCGW
    APISIX --> BO
    APISIX --> ONB

    GRPCGW --> AUTH
    GRPCGW --> IAM
    GRPCGW --> PARTNER
    GRPCGW --> MOCKUP
    GRPCGW --> DESIGN

    BO --> IAM
    BO --> PARTNER
    BO --> MOCKUP
    BO --> PG
    BO --> KAFKA

    AUTH --> PG
    AUTH --> REDIS
    AUTHW --> PG
    AUTHW --> KAFKA
    IAM --> PG
    IAM --> AUTH
    IAMW --> PG
    IAMW --> KAFKA
    PARTNER --> PG
    PARTNER --> KAFKA
    MOCKUP --> PG
    MOCKUP --> AUTH
    MOCKUP --> IAM
    MOCKUP --> S3
    MOCKUPW --> PG
    MOCKUPW --> S3
    DESIGN --> PG
    DESIGN --> AUTH
    DESIGN --> IAM
    DESIGN --> MOCKUP
    DESIGN --> S3
    DESIGNW --> PG
    DESIGNW --> S3
    UI -->|"signed URLs"| S3
    ONB --> MONGO
    ONB --> RUNTIME_KV
    BO --> RUNTIME_KV

    APISIX --> ETCD
```

## Production-Target Runtime Shape

```mermaid
flowchart LR
    Ingress["Ingress / API Gateway"]
    Router["Tenant Routing Layer"]
    BOPoolA["Backoffice Pool A"]
    BOPoolB["Backoffice Pool B"]
    UI["Seller Portal"]
    Gateway["gRPC Gateway"]
    Auth["Auth Service"]
    AuthWorker["Auth Projection Worker"]
    IAM["IAM Service"]
    IAMWorker["IAM Event Publisher"]
    Backoffice["Backoffice Service"]
    Partner["Partner Service"]
    Mockup["Mockup Service"]
    MockupWorker["Mockup Worker"]
    Design["Design Service"]
    DesignWorker["Design Worker"]
    ObjectStorage["S3 storage"]
    Onboarding["Onboarding Service"]
    Kafka["Kafka Cluster"]
    Redis["Redis"]
    SQL["Service-owned Postgres DBs"]
    RuntimeKV["Mongo runtime_kv"]
    Mongo["Mongo"]

    UI --> Ingress
    Ingress --> Gateway
    Ingress --> Router
    Router --> BOPoolA
    Router --> BOPoolB
    Ingress --> Onboarding

    Gateway --> Auth
    Gateway --> IAM
    Gateway --> Partner
    Gateway --> Mockup
    Gateway --> Design

    BOPoolA --> Backoffice
    BOPoolB --> Backoffice

    Backoffice --> IAM
    Backoffice --> Partner
    Backoffice --> Mockup

    Auth --> SQL
    Auth --> Redis
    AuthWorker --> SQL
    AuthWorker --> Kafka
    IAM --> SQL
    IAM --> Auth
    IAMWorker --> SQL
    IAMWorker --> Kafka
    Partner --> SQL
    Partner --> Kafka
    Mockup --> SQL
    Mockup --> ObjectStorage
    MockupWorker --> SQL
    MockupWorker --> ObjectStorage
    Design --> Mockup
    Design --> SQL
    Design --> ObjectStorage
    DesignWorker --> SQL
    DesignWorker --> ObjectStorage
    Backoffice --> SQL
    Backoffice --> Kafka
    Onboarding --> Mongo
    Onboarding --> RuntimeKV
```

## Backoffice Tenant Routing Model

```mermaid
flowchart TB
    Browser["Browser / Seller UI"]
    Edge["Ingress / Gateway / LB"]
    PoolPlacement["Tenant -> Backoffice Pool Placement"]
    BOPool["Backoffice Runtime Pool"]
    TenantRuntime["Backoffice Tenancy Runtime"]
    DBPlacement["Tenant -> DB Placement"]
    StoreScope["Store-scoped Operation"]
    TenantDB["Tenant DB / Schema"]

    Browser --> Edge
    Edge --> PoolPlacement
    PoolPlacement --> BOPool
    BOPool --> TenantRuntime
    TenantRuntime --> DBPlacement
    DBPlacement --> TenantDB
    TenantRuntime --> StoreScope
    StoreScope --> TenantDB
```

## Notes

- Local runtime mirrors the target service split with simplified single-node infrastructure.
- `APISIX` fronts both GraphQL and HTTP/gRPC-gateway surfaces.
- Local Docker now includes a one-shot `apisix-init` seed step for routes, services, shared plugins, and a JWT edge probe route.
- Kafka is the single async backbone target for service integration.
- The same script seeds the gateway in staging, as a Kubernetes Job.
- `auth` and `iam` now run separate API and worker binaries in local Docker.
- Projection and event publisher workers no longer share the gRPC server runtime by default.
- `Backoffice` should be treated as stateless API capacity inside tenant-assigned runtime pools.
- Tenant-to-runtime-pool routing belongs to edge/runtime placement, not to business handlers.
- Tenant-to-database placement belongs to `pdtenantdb` and application runtime placement resolution.

## Kubernetes Staging

`deployments/kubernetes/staging` has everything for one cluster:

| Folder | Content |
|---|---|
| `persistent/` | Postgres, PgBouncer, Mongo, Redis, Kafka, SeaweedFS (S3) |
| `gateway/` | APISIX with etcd, and the ingresses |
| `services/` | one file for each service, with its worker in the same file |
| `metap/` | the [new stack](#the-new-stack-on-metap) (PZEP-0031) |
| `setup/` | two jobs: databases, buckets and templates; routes of APISIX |
| `secrets.example.env` | every key of the secret `global-secrets` |

**Status: written on 2026-12-23 and not yet applied to a cluster.** The YAML parses and all images build.

First deployment:

```bash
kubectl create secret generic global-secrets --from-env-file=<your copy of secrets.example.env>
for name in postgres mongo redis seaweedfs; do
  kubectl apply -f deployments/kubernetes/staging/persistent/$name/single.yml
done
kubectl apply -f deployments/kubernetes/staging/persistent/kafka/kafka.yml
kubectl apply -f deployments/kubernetes/staging/gateway
for svc in migrate mockup design; do make k8s-image ENV=staging SVC=$svc; done
make k8s-setup ENV=staging
kubectl wait --for=condition=complete --timeout=10m job/platform-setup
make k8s ENV=staging SVC="auth iam partner mockup design backoffice onboarding grpcgateway"
make k8s-ui ENV=staging
```

`gateway/init-db`, `services/storefront.yml`, PgBouncer, Elasticsearch, Kibana and the UIs for Kafka and
Redis are not part of it. The first restores an old backup of
the gateway routes over the current ones. The second has no configuration for production yet.

For a new version, build the images, run `make k8s-setup` when there are new migrations, then `make k8s`.
Migrations run in the job and not in the services, because two copies of a service would run them at the
same time.

- One image holds a service, its worker and its commands for operators: `iam` also has `iam-worker` and
  `iam-bootstrap`. The first platform admin:
  `kubectl exec deploy/iam-service -- /app/iam-bootstrap --user-id <id> --role platform_owner --reason "<why>"`.
- Browsers use two hosts. `podzone-ui.tuannm.uk` goes to APISIX, which serves the web app and the APIs, so
  the production build of the web app has no address in it. `s3.tuannm.uk` goes to the storage; links to
  files are signed for that name (`S3_PUBLIC_ENDPOINT`), and it must allow the web app by CORS.
- APISIX trusts `X-Real-IP` from `10.42.0.0/16`, the pods of k3s. Change it for another network, or all
  visitors share one limit for guest sessions.
- `GUEST_SECRET` is the same for Design and Mockup. The manifests take both from one key.
- The workers of Design and Mockup may use 1.5 GB each.
- Change the password of Postgres in `postgres-credentials` and in PgBouncer, and the admin keys of APISIX,
  before anybody outside can reach the cluster.

### The new stack on metap

`staging/metap/` runs next to the old services and shares only Postgres and SeaweedFS with them.

| File | Content |
|---|---|
| `config.yml` | settings that all share: domain, storage, mail |
| `setup.yml` | a job: databases, migrations, also of each workspace, and the blank products |
| `services.yml` | `tenant-manager`, `podzone` (2), `podzone-worker`, `podzone-edge` (2) |
| `ingress.yml` | `podzone.tuannm.uk` and `*.podzone.tuannm.uk`, both to the edge |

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

The edge, `deployments/edge/Caddyfile`, takes the place of APISIX. It serves the pages, and sends the rest to the two
services by path. Limits, sign-in and permissions are in the services.

First time: set `SMTP_*` in `config.yml`, as a sign-up needs a mail, and the keys of `secrets.example.env`. Postgres and
SeaweedFS must run. Then make the keys that sign the sessions:

```bash
docker build -t podzone-metap -f deployments/docker/metap/Dockerfile .
for name in podzone tenant-manager; do
  mkdir -p tmp/keys/$name
  docker run --rm --user $(id -u) -v $PWD/tmp/keys/$name:/keys --entrypoint dev-tools podzone-metap gen-jwks-key /keys 1
  kubectl create secret generic $name-keys --from-file=tmp/keys/$name
done
make k8s-metap ENV=staging
```

Then remove `tmp/keys`. For a new version run only the last line.

**Status on 2026-12-24: not applied to a cluster.** The job and the services were run with Docker, with the commands,
users and variables of these files, on an empty Postgres 15. Sign-up, the design editor, images, an order and a trial
worked in a browser.

- The new stack needs DNS for every name under `podzone.tuannm.uk`. `/etc/hosts` cannot do that.
- With TLS: a wildcard certificate, which needs a DNS challenge, `https` in `PUBLIC_APP_URL` and `S3_PUBLIC_ENDPOINT`, and
  no `COOKIE_SECURE`.
- `tenant-manager` makes a database for each sign-up, so its user must be allowed to.
- An open workspace needs up to 4 connections in each copy of a service. Lower `pool_max_conns` before you raise the
  number of copies.

## Kubernetes Direction

- Each service keeps its own Deployment and DB binding.
- `auth-api`, `auth-worker`, `iam-api`, and `iam-worker` should be modeled as separate Deployments or ECS services.
- Shared code can still live in one repo and one bounded context, but runtime scaling is now independent.
- `backoffice` should support sharded runtime pools where:
  - ingress routes tenant traffic into the correct pool
  - multiple pods can exist within one pool
  - pod count can scale independently from tenant placement metadata
- tenant placement metadata should remain externalized so scale-in and rescheduling do not require application rebinding.

## Terraform / AWS Future

- Keep service runtime bootstrap declarative enough to migrate later into:
  - MSK topics and ACLs
  - RDS per-service databases
  - ECS/EKS service modules
  - APISIX or alternative gateway Admin API seed resources
- The current Docker seed scripts should be treated as the local equivalent of future infra bootstrap modules, not as the final production mechanism.

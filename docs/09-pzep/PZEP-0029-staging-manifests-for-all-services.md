# PZEP-0029: Staging manifests for all services

## Status

Implemented, not yet applied to a cluster. The owner asked for it on 2026-12-23 and tests the cluster.

## Problem

`deployments/kubernetes/staging` could not run the product:

- IAM, Partner, Mockup, Design and the four workers had no manifest, and the gateway knew only Auth.
- `Dockerfile` copied one folder of `internal/`, so images of the workers could not be built.
- Nothing ran the migrations: every production configuration has them off.
- Mongo mounted a ConfigMap that does not exist, so its pod could not start.
- Onboarding listened on another port than its Service and had no Kafka address.
- Backoffice had no `JWT_SECRET`. Its configuration then holds the text `${JWT_SECRET}` as the secret.
- `gateway/ingress.yml` had no port number, so Kubernetes refuses it.
- The image of the web app was built from the frozen `frontend/`.

## Decision

- One image for each service with its worker and its commands for operators.
- `cmd/migrate` brings the five databases up to date. It runs in the job `platform-setup`, with the
  commands that already make buckets and import templates.
- APISIX gets its routes from the script of Docker dev, now with the addresses as settings. A new route
  `/onboarding/v1/*` lets the web app use one host for everything.
- SeaweedFS as storage, as in Docker dev ([ADR-0009](../08-adr/ADR-0009-mockup-service-and-s3-object-storage.md)).
- The APISIX dashboard has no ingress any more: its password is the default one.

The steps are in [Deployment](../03-architecture-detail-design/10-deployment.md#kubernetes-staging).

## Out of scope

Production manifests, autoscaling, backups, TLS, and the storefront, which has no production configuration.

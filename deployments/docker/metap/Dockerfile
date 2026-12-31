# podzone, tenant-manager, accounts and the key tool of metap for Docker dev.

# The version of the Postgres servers, for the image move.
ARG POSTGRES=16-alpine
# What runs, for metap_build_info: `git describe --always --dirty`.
ARG VERSION=

FROM golang:1.26.12 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/podzone cmd/podzone
COPY internal/packed internal/packed
COPY internal/podzone internal/podzone
COPY internal/catalog internal/catalog
COPY internal/checkoutpb internal/checkoutpb
COPY internal/files internal/files
COPY internal/stream internal/stream
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/podzone \
	github.com/metap-org/tenant-manager/cmd/tenant-manager \
	github.com/metap-org/tenant-manager/cmd/accounts \
	github.com/metap-org/metap/cmd/dev-tools

FROM build AS build-storefront
COPY cmd/storefront cmd/storefront
COPY internal/storefront internal/storefront
RUN CGO_ENABLED=0 go build -o /out-storefront/ ./cmd/storefront

# What buyers reach. It has nothing of the services.
FROM alpine:3.22 AS storefront
COPY --from=build-storefront /out-storefront/ /usr/local/bin/
USER 65532
ARG VERSION
ENV SERVICE_VERSION=$VERSION
ENTRYPOINT ["storefront"]

FROM build AS build-checkout
COPY cmd/checkout cmd/checkout
COPY internal/checkout internal/checkout
RUN CGO_ENABLED=0 go build -o /out-checkout/ ./cmd/checkout

# Takes the orders of buyers. It has no database.
FROM alpine:3.22 AS checkout
COPY --from=build-checkout /out-checkout/ /usr/local/bin/
USER 65532
ARG VERSION
ENV SERVICE_VERSION=$VERSION
ENTRYPOINT ["checkout"]

FROM build AS build-catalog
COPY cmd/catalog cmd/catalog
RUN CGO_ENABLED=0 go build -o /out-catalog/ ./cmd/catalog

# The blank products, and the folders that `catalog import` publishes. `catalog manage` is the page to add more.
FROM alpine:3.22 AS catalog
COPY --from=build-catalog /out-catalog/ /usr/local/bin/
COPY deployments/mockup-templates /mockup-templates
USER 65532
ARG VERSION
ENV SERVICE_VERSION=$VERSION
ENTRYPOINT ["catalog"]

FROM rust:1.97-alpine AS build-switchyard
WORKDIR /src
COPY switchyard/Cargo.toml switchyard/Cargo.lock ./
COPY switchyard/src src
RUN cargo build --release --locked

# Sends each request to the cell of its workspace, see cells.yml.
FROM alpine:3.22 AS switchyard
COPY --from=build-switchyard /src/target/release/switchyard /usr/local/bin/
USER 65532
ENTRYPOINT ["switchyard"]

# Only for `make load`, so it is not in the image of the services.
FROM build AS build-load
COPY cmd/podzone-load cmd/podzone-load
RUN CGO_ENABLED=0 go build -o /out-load/ ./cmd/podzone-load

FROM alpine:3.22 AS load
COPY --from=build-load /out-load/ /usr/local/bin/
ENTRYPOINT ["podzone-load"]

# Moves a workspace to another server, and puts idle ones to sleep. Both need pg_dump of the version of the servers, and no
# service does.
FROM postgres:${POSTGRES} AS move
COPY --from=build /out/tenant-manager /usr/local/bin/
COPY internal/podzone/migrations /product-migrations
ENTRYPOINT ["tenant-manager", "move-tenant"]

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
COPY internal/podzone/migrations /product-migrations
COPY deployments/docker/metap/start.sh /start.sh
ARG VERSION
ENV SERVICE_VERSION=$VERSION
ENTRYPOINT ["sh", "/start.sh"]

# podzone, tenant-manager and the key tool of metap for Docker dev.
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
	github.com/metap-org/metap/cmd/dev-tools

FROM build AS build-storefront
COPY cmd/storefront cmd/storefront
COPY internal/storefront internal/storefront
RUN CGO_ENABLED=0 go build -o /out-storefront/ ./cmd/storefront

# What buyers reach. It has nothing of the services.
FROM alpine:3.22 AS storefront
COPY --from=build-storefront /out-storefront/ /usr/local/bin/
USER 65532
ENTRYPOINT ["storefront"]

FROM build AS build-checkout
COPY cmd/checkout cmd/checkout
COPY internal/checkout internal/checkout
RUN CGO_ENABLED=0 go build -o /out-checkout/ ./cmd/checkout

# Takes the orders of buyers. It has no database.
FROM alpine:3.22 AS checkout
COPY --from=build-checkout /out-checkout/ /usr/local/bin/
USER 65532
ENTRYPOINT ["checkout"]

FROM build AS build-catalog
COPY cmd/catalog cmd/catalog
RUN CGO_ENABLED=0 go build -o /out-catalog/ ./cmd/catalog

# The blank products, and the folders that `catalog import` publishes. It has no database.
FROM alpine:3.22 AS catalog
COPY --from=build-catalog /out-catalog/ /usr/local/bin/
COPY deployments/mockup-templates /mockup-templates
USER 65532
ENTRYPOINT ["catalog"]

FROM build AS build-cellproxy
COPY cmd/cellproxy cmd/cellproxy
RUN CGO_ENABLED=0 go build -o /out-cellproxy/ ./cmd/cellproxy

# Sends each request to the cell of its workspace, see cells.yml.
FROM alpine:3.22 AS cellproxy
COPY --from=build-cellproxy /out-cellproxy/ /usr/local/bin/
USER 65532
ENTRYPOINT ["cellproxy"]

# Only for `make load`, so it is not in the image of the services.
FROM build AS build-load
COPY cmd/podzone-load cmd/podzone-load
RUN CGO_ENABLED=0 go build -o /out-load/ ./cmd/podzone-load

FROM alpine:3.22 AS load
COPY --from=build-load /out-load/ /usr/local/bin/
ENTRYPOINT ["podzone-load"]

# Moves a workspace to another server. It needs pg_dump, and no service does.
FROM postgres:16-alpine AS move
COPY --from=build /out/tenant-manager /usr/local/bin/
ENTRYPOINT ["tenant-manager", "move-tenant"]

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
COPY internal/podzone/migrations /product-migrations
COPY deployments/docker/metap/start.sh /start.sh
ENTRYPOINT ["sh", "/start.sh"]

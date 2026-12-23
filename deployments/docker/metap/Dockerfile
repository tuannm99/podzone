# podzone, tenant-manager and the key tool of metap for Docker dev.
#
# metap 1.2 cannot sign in to a workspace that has its own database. The patch adds it. Remove the
# metap stage and the replace once a release of metap has it (PZEP-0030).
FROM golang:1.26.12 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY deployments/docker/metap/identity-in-tenant-database.patch /tmp/
RUN cp -r "$(go list -m -f '{{.Dir}}' github.com/metap-org/metap)" /metap \
	&& chmod -R u+w /metap \
	&& cd /metap && git apply /tmp/identity-in-tenant-database.patch
COPY cmd/podzone cmd/podzone
COPY internal/podzone internal/podzone
RUN go mod edit -replace github.com/metap-org/metap=/metap \
	&& CGO_ENABLED=0 go build -o /out/ ./cmd/podzone \
		github.com/metap-org/tenant-manager/cmd/tenant-manager \
		github.com/metap-org/metap/cmd/dev-tools

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
COPY internal/podzone/migrations /product-migrations
COPY deployments/docker/metap/start.sh /start.sh
ENTRYPOINT ["sh", "/start.sh"]

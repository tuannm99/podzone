FROM golang:1.26.12-alpine AS builder

ARG SERVICE_NAME
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY pkg/ pkg/
COPY internal/ internal/
COPY deployments/mockup-templates/ deployments/mockup-templates/

# The image of a service also has its worker and its commands for operators, such as iam-worker and
# iam-bootstrap in the image of iam.
RUN --mount=type=cache,target=/root/.cache/go-build \
    mkdir /out && \
    for dir in cmd/${SERVICE_NAME} cmd/${SERVICE_NAME}-*; do \
        [ ! -d "$dir" ] || CGO_ENABLED=0 GOOS=linux go build -o /out/ "./$dir" || exit 1; \
    done && \
    cp cmd/${SERVICE_NAME}/config.prod.yml /out/config.yml && \
    if [ "${SERVICE_NAME}" = mockup ]; then cp -r deployments/mockup-templates /out/templates; fi

# -----------------------------------------

FROM alpine:3.22

ARG SERVICE_NAME

WORKDIR /app

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/ /app/

ENV CONFIG_PATH=/app/config.yml
ENV SERVICE_NAME=${SERVICE_NAME}

USER 65532:65532

CMD ["sh", "-c", "exec /app/$SERVICE_NAME"]

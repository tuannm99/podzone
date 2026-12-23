#!/bin/sh
set -eu

service="${GO_SERVICE:-}"

if [ -z "$service" ]; then
  echo "GO_SERVICE is required" >&2
  exit 1
fi

case "$service" in
  auth)
    build_cmd='go build -o ./bin/auth ./cmd/auth'
    build_bin='./bin/auth'
    ;;
  auth-worker)
    build_cmd='go build -o ./bin/auth-worker ./cmd/auth-worker'
    build_bin='./bin/auth-worker'
    ;;
  iam)
    build_cmd='go build -o ./bin/iam ./cmd/iam'
    build_bin='./bin/iam'
    ;;
  iam-worker)
    build_cmd='go build -o ./bin/iam-worker ./cmd/iam-worker'
    build_bin='./bin/iam-worker'
    ;;
  catalog)
    build_cmd='go build -o ./bin/catalog ./cmd/catalog'
    build_bin='./bin/catalog'
    ;;
  partner)
    build_cmd='go build -o ./bin/partner ./cmd/partner'
    build_bin='./bin/partner'
    ;;
  design)
    build_cmd='go build -o ./bin/design ./cmd/design'
    build_bin='./bin/design'
    ;;
  design-worker)
    build_cmd='go build -o ./bin/design-worker ./cmd/design-worker'
    build_bin='./bin/design-worker'
    ;;
  mockup)
    build_cmd='go build -o ./bin/mockup ./cmd/mockup'
    build_bin='./bin/mockup'
    ;;
  mockup-worker)
    build_cmd='go build -o ./bin/mockup-worker ./cmd/mockup-worker'
    build_bin='./bin/mockup-worker'
    ;;
  onboarding)
    build_cmd='go build -o ./bin/onboarding ./cmd/onboarding'
    build_bin='./bin/onboarding'
    ;;
  backoffice)
    build_cmd='go build -o ./bin/backoffice ./cmd/backoffice'
    build_bin='./bin/backoffice'
    ;;
  grpcgateway)
    build_cmd='go build -o ./bin/grpcgateway ./cmd/grpcgateway'
    build_bin='./bin/grpcgateway'
    ;;
  *)
    echo "Unsupported GO_SERVICE: $service" >&2
    exit 1
    ;;
esac

# air creates its folder, but not the parent, which a new clone does not have.
mkdir -p tmp

exec air \
  -c deployments/docker/air.toml \
  --build.cmd "$build_cmd" \
  --build.bin "$build_bin" \
  --tmp_dir "tmp/air-$service"

.PHONY: mockhub-image help proto test coverage lint vulncheck fmt sonar dev dev-down dev-check e2e load orders-target watch watch-files alerts-check alerts-try break edge-image k8s portfw
.DEFAULT_GOAL := help

GO := go
GO_CACHE ?= /tmp/podzone-gocache
COVERAGE_MIN ?= 90
# staging, onprem or cloud: deployments/kubernetes.
ENV ?= staging
VERSION ?= $(shell git describe --always --dirty)
NAMESPACE ?= $(if $(filter staging,$(ENV)),default,podzone)
# Where the workspaces are: "acme" is at acme.$(BASE_DOMAIN).
BASE_DOMAIN ?= podzone.tuannm.uk

help:
	@echo "make dev         start everything in Docker, http://<workspace>.localhost:8090"
	@echo "make dev-check   sign up two workspaces on it and check that they cannot see each other"
	@echo "make load        put load on it and compare with the run before (LOAD=\"-callers 96\")"
	@echo "make dev-down    stop it"
	@echo "make test        all Go tests, needs Docker"
	@echo "make coverage    the same, and fails below $(COVERAGE_MIN)%"
	@echo "make lint        golangci-lint"
	@echo "make fmt         format the Go code"
	@echo "make proto       write the Go files of internal/checkoutpb, needs protoc"
	@echo "make vulncheck   known problems in dependencies that the code reaches"
	@echo "make k8s         build, push, migrate and deploy (ENV=$(ENV) BASE_DOMAIN=$(BASE_DOMAIN))"
	@echo "make portfw      Postgres and the storage of the cluster on localhost"

test:
	GOCACHE=$(GO_CACHE) $(GO) test ./...
	cd switchyard && cargo test --locked

coverage:
	@GOCACHE=$(GO_CACHE) $(GO) test ./internal/... -coverpkg=./internal/... \
		-covermode=atomic -coverprofile=/tmp/podzone-coverage.out
	@# Nobody writes the code of protoc by hand.
	@sed -i.all '/internal\/checkoutpb\//d' /tmp/podzone-coverage.out
	@coverage=$$(GOCACHE=$(GO_CACHE) $(GO) tool cover \
		-func=/tmp/podzone-coverage.out | awk '/^total:/ {gsub("%", "", $$3); print $$3}'); \
	echo "coverage: $${coverage}% (minimum: $(COVERAGE_MIN)%)"; \
	awk -v coverage="$$coverage" -v minimum="$(COVERAGE_MIN)" \
		'BEGIN { if (coverage + 0 < minimum + 0) exit 1 }'

lint:
	GOCACHE=$(GO_CACHE) $(GO) tool golangci-lint run --timeout=5m ./cmd/... ./internal/... ./pkg/...
	cd switchyard && cargo clippy --all-targets --locked -- -D warnings

vulncheck:
	GOCACHE=$(GO_CACHE) $(GO) tool govulncheck ./cmd/... ./internal/...

fmt:
	$(GO) tool golines -w --max-len=120 cmd internal pkg
	$(GO) tool gofumpt -w cmd internal pkg
	cd switchyard && cargo fmt

PROTO_TOOLS := /tmp/podzone-proto
proto:
	GOBIN=$(PROTO_TOOLS) $(GO) install google.golang.org/protobuf/cmd/protoc-gen-go
	GOBIN=$(PROTO_TOOLS) GOWORK=off $(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0
	PATH=$(PROTO_TOOLS):$$PATH protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative internal/checkoutpb/checkout.proto

# The first time it builds mockhub, which takes long.
dev: watch-files mockhub-image
	docker compose -f deployments/docker/metap.yml up --build

MOCKHUB_IMAGE ?= $(shell sed -n "s/.*:-\(podzone-mockhub-dev:[0-9a-f]*\).*/\1/p" deployments/docker/metap.yml)
export MOCKHUB_IMAGE
mockhub-image:
	@docker image inspect $(MOCKHUB_IMAGE) >/dev/null 2>&1 || \
	  docker build -t $(MOCKHUB_IMAGE) "https://github.com/tuannm99/mockhub.git#$(lastword $(subst :, ,$(MOCKHUB_IMAGE)))"

dev-down:
	docker compose -f deployments/docker/metap.yml down

dev-check:
	python3 scripts/dev/check_metap_path.py

# The way of an order through the pages, in a browser. CHROMIUM can name one that is there already.
e2e:
	cd web && pnpm e2e

load:
	docker compose -f deployments/docker/metap.yml --profile load up -d --no-deps edge
	docker compose -f deployments/docker/metap.yml --profile load run --rm --no-deps --build load $(LOAD)

# Whether the stack takes 500 orders a second for five minutes. Needs 16 CPUs, and no running `make dev`.
orders-target: watch-files mockhub-image
	python3 scripts/dev/measure_orders.py $(TARGET)

# Prometheus on :9090 and Grafana on :3000, beside a running `make dev`.
# The programs start again, as they now send their spans.
watch: watch-files
	TRACES_URL=http://alloy:4318 docker compose -f deployments/docker/metap.yml --profile watch up -d --no-deps prometheus alertmanager grafana machine \
	  postgres-exporter pgbouncer-exporter kafka-exporter valkey-exporter loki tempo alloy \
	  podzone podzone-worker podzone-orders storefront checkout catalog catalog-page
	@# They do not see a file that git replaced.
	docker compose -f deployments/docker/metap.yml --profile watch restart prometheus grafana postgres-exporter

# The commit of https://github.com/metap-org/watch that the clusters take, for Docker and the checks.
WATCH := $(shell sed -n "s/.*cluster?ref=\([0-9a-f]*\).*/\1/p" deployments/kubernetes/monitoring/kustomization.yml)
watch-files:
	@test -d .watch/.git || git init -q .watch
	@test "$$(git -C .watch rev-parse -q --verify HEAD)" = "$(WATCH)" || \
	  (git -C .watch fetch -q --depth 1 https://github.com/metap-org/watch $(WATCH) && git -C .watch checkout -q --detach FETCH_HEAD)

# The rules of podzone, and that both ask the same of Postgres and Kafka. Those of watch have their tests there.
alerts-check: watch-files
	docker run --rm -v $(CURDIR)/deployments/kubernetes/monitoring/rules:/rules:ro \
	  --entrypoint promtool prom/prometheus:v3.5.0 test rules /rules/alerts_test.yml
	docker run --rm -v $(CURDIR)/deployments:/d:ro --entrypoint promtool prom/prometheus:v3.5.0 check config --syntax-only /d/docker/metap/prometheus.yml
	cmp deployments/kubernetes/postgres-measures/queries.yml .watch/cluster/postgres/queries.yml
	cmp deployments/kubernetes/kafka/measures.yml .watch/cluster/kafka/measures.yml

# What Telegram, Slack, the mailbox and the phone get, in mockhub.
alerts-try: watch-files mockhub-image
	COMPOSE=deployments/docker/metap.yml python3 .watch/mockhub/try_alerts.py

break:
	python3 scripts/dev/break_metap.py $(if $(ALERTS),--alerts) $(BREAK)

sonar:
	$(GO) test ./cmd/... ./internal/... -coverprofile=coverage.out
	docker run --rm \
	  -e SONAR_HOST_URL="http://sonarqube.tuannm.uk" \
	  -v $(CURDIR):/usr/src \
	  -v /etc/hosts:/etc/hosts:ro \
	  sonarsource/sonar-scanner-cli \
	  -Dsonar.projectKey=podzone \
	  -Dsonar.sources=. \
	  -Dsonar.exclusions=**/*_test.go,**/docs/**,**/scripts/**,**/deployments/**,**/node_modules/**,**/dist/**,**/*.config.* \
	  -Dsonar.test.inclusions=**/*_test.go \
	  -Dsonar.go.coverage.reportPaths=coverage.out \
	  -Dsonar.login=admin \
	  -Dsonar.password=1

# The pages of web/ and editor/ with their proxy. Needs the setup of web/README.md.
edge-image:
	cd web && pnpm install --frozen-lockfile && VITE_BASE_DOMAIN=$(BASE_DOMAIN) pnpm build
	cd editor && pnpm install --frozen-lockfile && VITE_BASE_DOMAIN=$(BASE_DOMAIN) pnpm build
	docker build -t tuannm99/podzone-edge:$(ENV) -f deployments/edge/Dockerfile .

# Brings all databases to the version of the images. It can run again.
define k8s_setup
	kubectl delete job -l step=setup -n $(NAMESPACE) --ignore-not-found
	kubectl apply -k deployments/kubernetes/$(ENV) -l step=setup
	kubectl wait -n $(NAMESPACE) --for=condition=complete --timeout=30m job -l step=setup
endef

# The version of the Postgres servers. pg_dump has to be of the same one.
POSTGRES = $(if $(filter staging,$(ENV)),15,16)

# Those that make or wake workspaces, and those that a new podzone and podzone-edge ask: accounts and catalog.
FIRST = tenant-manager, accounts, sleeper, catalog
THEN = podzone, podzone-worker, podzone-orders, storefront, checkout, podzone-edge, switchyard, catalog-page

# Builds and pushes the images, migrates, then starts the services. The old tenant-manager may have made a workspace with the
# old tables after the first setup, and the old sleeper may have brought one back, so the second one comes after both are gone.
# No other program may be new before that, but for accounts and catalog. Fails when a new program does not start.
k8s: edge-image
	docker build --build-arg VERSION=$(VERSION) -t tuannm99/podzone-metap:$(ENV) -f deployments/docker/metap/Dockerfile .
	docker build --build-arg VERSION=$(VERSION) -t tuannm99/podzone-storefront:$(ENV) --target storefront -f deployments/docker/metap/Dockerfile .
	docker build --build-arg VERSION=$(VERSION) -t tuannm99/podzone-checkout:$(ENV) --target checkout -f deployments/docker/metap/Dockerfile .
	docker build -t tuannm99/podzone-move:$(ENV) --target move --build-arg POSTGRES=$(POSTGRES)-alpine -f deployments/docker/metap/Dockerfile .
	docker build -t tuannm99/podzone-switchyard:$(ENV) --target switchyard -f deployments/docker/metap/Dockerfile .
	docker build --build-arg VERSION=$(VERSION) -t tuannm99/podzone-catalog:$(ENV) --target catalog -f deployments/docker/metap/Dockerfile .
	docker push tuannm99/podzone-metap:$(ENV)
	docker push tuannm99/podzone-catalog:$(ENV)
	docker push tuannm99/podzone-storefront:$(ENV)
	docker push tuannm99/podzone-checkout:$(ENV)
	docker push tuannm99/podzone-move:$(ENV)
	docker push tuannm99/podzone-switchyard:$(ENV)
	docker push tuannm99/podzone-edge:$(ENV)
	kubectl apply -k deployments/kubernetes/$(ENV) -l step=config
	$(k8s_setup)
	kubectl apply -k deployments/kubernetes/$(ENV) -l 'app in ($(FIRST))'
	kubectl rollout restart -n $(NAMESPACE) deployment -l 'app in ($(FIRST))'
	kubectl rollout status -n $(NAMESPACE) --timeout=10m deployment -l 'app in ($(FIRST))'
	$(k8s_setup)
	kubectl apply -k deployments/kubernetes/$(ENV) -l 'step notin (config, setup)'
	kubectl rollout restart -n $(NAMESPACE) deployment -l 'app in ($(THEN))'
	kubectl rollout status -n $(NAMESPACE) --timeout=10m deployment -l 'app in ($(THEN))'

portfw:
	@trap 'kill 0' EXIT INT TERM; \
	kubectl port-forward svc/postgres 5432:5432 & \
	kubectl port-forward svc/seaweedfs 8333:8333 & \
	wait

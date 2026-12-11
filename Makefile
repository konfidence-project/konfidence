# Image registry and tag for build/push targets; use localhost:5001 for dev-cluster.
REGISTRY ?= ghcr.io/konfidence-project
TAG      ?= dev

# Namespace for deploying to Kubernetes cluster
NAMESPACE ?= konfidence-system

# API OIDC values for `make deploy`; unset deploys the operator only.
DEPLOY_OIDC_ISSUER_URL ?=
DEPLOY_OIDC_CLIENT_ID ?=
DEPLOY_OIDC_REDIRECT_URL ?=
DEPLOY_OIDC_CLIENT_SECRET ?=
DEPLOY_OIDC_ALLOWED_RETURN_HOSTS ?=
DEPLOY_OIDC_CLIENT_SECRET_FILE ?=
# Non-empty mounts the local mkcert CA into the API pod for HTTPS issuer URLs.
DEPLOY_OIDC_TRUST_LOCAL_CA ?=

# kind cluster name; must match hack/kind/dev-cluster.sh's CLUSTER_NAME.
KIND_CLUSTER_NAME ?= konfidence-dev

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# CONTAINER_TOOL defines the container tool used for building images.
# Replace with podman or another tool if needed.
CONTAINER_TOOL ?= docker

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

# Add Hermit bin directory to PATH for all make targets
export PATH := $(shell pwd)/bin:$(PATH)

REPO_ROOT := $(shell git rev-parse --show-toplevel)

SAMPLE_DIR ?= test/data/samples
CRD_DIR ?= test/data/crds
SCHEMA_DIR ?= $(REPO_ROOT)/.tmp/schemas
# Staging dir for the full CRD set (konfidence.cloud group).
CRD_STAGING_DIR ?= $(REPO_ROOT)/.tmp/crds

# Merged API package (single group konfidence.cloud).
API_PATHS = paths="./api/v1alpha1/..."

# Internal controller packages of the konfidence operator, input to manifest
# (RBAC) generation. Auto-discover by finding all internal/ subdirs containing
# setup.go, then append /internal/controller.
OPERATOR_INTERNAL_DIRS = $(shell find internal -maxdepth 2 -name setup.go -exec dirname {} \; | sed 's|^|./|; s|$$|/internal/controller|' | sort)
OPERATOR_INTERNAL_PATHS = $(foreach d,$(OPERATOR_INTERNAL_DIRS),paths="$(d)")

# Operator domains, recursively tested by test-operators.
OPERATOR_DOMAIN_DIRS = $(shell find internal -maxdepth 2 -name setup.go -exec dirname {} \; | sort)
OPERATOR_TEST_PATHS = $(foreach d,$(OPERATOR_DOMAIN_DIRS),./$(d)/...)

# Kubernetes / envtest versions
ENVTEST_K8S_VERSION ?= 1.33
# Kubeconfig written by dev-kube-apiserver; export KUBECONFIG to it for run, run-kden-api and kden.
ENVTEST_KUBECONFIG ?= $(REPO_ROOT)/.tmp/envtest.kubeconfig
# Per-machine local certificates; local/ is ignored by Git.
DEV_CERT_DIR ?= $(REPO_ROOT)/local/certs
export DEV_CERT_DIR

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

## Tool Binaries
KUBECTL        ?= kubectl
KIND           ?= kind
CONTROLLER_GEN ?= controller-gen
ENVTEST        ?= setup-envtest
GOLANGCI_LINT   = golangci-lint
HELM           ?= helm
HELM_DOCS      ?= helm-docs
SQLC           ?= sqlc
OAPI_CODEGEN   ?= go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0
OPENAPI_SPEC   ?= api/openapi.yaml

## Image names
OPERATOR_IMAGE = $(REGISTRY)/konfidence-operator:$(TAG)
API_IMAGE      = $(REGISTRY)/api:$(TAG)

## GOARCH for locally-built container images; defaults to the host's.
DOCKER_GOARCH ?= $(shell go env GOARCH)

## Local Konfidence config; command-line Make variables override this file.
DEV_KONFIDENCE_ENV_FILE ?= hack/kden_local_dev/konfidence.env
include $(DEV_KONFIDENCE_ENV_FILE)
export VITE_KONFIDENCE_API_BASE_URL

.PHONY: all
all: api build

##@ General

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: manifests
manifests: hermit manifests-crds ## Generate CRDs, RBAC, and webhook manifests for the konfidence operator chart.
	@echo "Generating manifests for konfidence..."
	@mkdir -p $(CRD_DIR) charts/konfidence/templates/crds config/rbac config/webhook
	$(CONTROLLER_GEN) rbac:roleName=konfidence-manager \
		$(OPERATOR_INTERNAL_PATHS) \
		$(API_PATHS) \
		output:rbac:artifacts:config=config/rbac
	$(CONTROLLER_GEN) webhook $(API_PATHS) output:webhook:artifacts:config=config/webhook
	@rm -f $(CRD_DIR)/*.yaml charts/konfidence/templates/crds/*.yaml
	@cp $(CRD_STAGING_DIR)/*.yaml $(CRD_DIR)/
	for f in $(CRD_DIR)/*.yaml; do \
		charts/patch-crd.sh konfidence "$$f" "charts/konfidence/templates/crds/$$(basename $$f)"; \
	done
	charts/patch-clusterrole.sh konfidence config/rbac/role.yaml charts/konfidence/templates/clusterrole.yaml
	charts/patch-webhook.sh konfidence config/webhook charts/konfidence/templates/validatingwebhookconfiguration.yaml
	$(HELM_DOCS) -c charts/konfidence > charts/konfidence/README.md

.PHONY: manifests-crds
manifests-crds: hermit ## Generate the full CRD set (single konfidence.cloud group) into the staging dir.
	@echo "Generating CRDs for the konfidence.cloud group..."
	@rm -rf $(CRD_STAGING_DIR)
	@mkdir -p $(CRD_STAGING_DIR)
	$(CONTROLLER_GEN) crd $(API_PATHS) output:crd:artifacts:config=$(CRD_STAGING_DIR)

.PHONY: generate
generate: hermit ## Generate DeepCopy implementations.
	$(CONTROLLER_GEN) object $(API_PATHS)

.PHONY: docs
docs: docs-reference docs-cli ## Regenerate all API references (CRD + CLI).

.PHONY: docs-cli
docs-cli: hermit ## Generate kden CLI reference into api/docs/cli.md.
	@mkdir -p api/docs
	go run ./cmd/kden docs --type markdown --dir api/docs --frontmatter

.PHONY: check-generate
check-generate: docs ## Verify all API references in api/docs/ are committed and up to date.
	@hack/check-generate.sh

.PHONY: check-manifests
check-manifests: manifests ## Verify committed manifests (CRDs, RBAC, webhook) are in sync with Go types.
	@hack/check-manifests.sh


generate-mocks: hermit ## Regenerate all gomock mocks via go generate.
	go generate ./...

.PHONY: regenerate-mocks
regenerate-mocks: hermit ## Wipe every mocks/ directory's contents, then regenerate from go:generate directives.
	find . -path ./vendor -prune -o -type d -name mocks -print -exec sh -c 'rm -rf "$$0"/*' {} \;
	$(MAKE) generate-mocks

.PHONY: fmt
fmt: hermit ## Run go fmt against the entire codebase.
	go fmt ./...

.PHONY: vet
vet: hermit ## Run go vet against the entire codebase.
	go vet ./...

.PHONY: lint
lint: hermit ## Run golangci-lint against the entire codebase.
	$(GOLANGCI_LINT) run

.PHONY: lint-fix
lint-fix: hermit ## Run golangci-lint and apply automatic fixes.
	$(GOLANGCI_LINT) run --fix

.PHONY: lint-config
lint-config: hermit ## Verify the golangci-lint configuration.
	$(GOLANGCI_LINT) config verify

.PHONY: webhook-certs
webhook-certs: hermit ## Generate self-signed certificates for local webhook development.
	@./hack/generate-webhook-certs.sh

##@ API

.PHONY: api
api: hermit manifests generate generate-api generate-sqlc schemas docs-reference helm-lint ## Run full API generation pipeline (manifests, deepcopy, OpenAPI clients/server, sqlc, schemas, CRD reference doc, helm lint).

.PHONY: generate-api
generate-api: generate-api-go generate-api-typescript ## Generate all server and client code from api/openapi.yaml.

.PHONY: generate-api-go
generate-api-go: hermit ## Generate the OpenAPI Go server and kden client.
	$(OAPI_CODEGEN) -config api/codegen-server.yaml $(OPENAPI_SPEC)
	$(OAPI_CODEGEN) -config api/codegen-client.yaml $(OPENAPI_SPEC)

.PHONY: install-js-deps
install-js-deps: hermit ## Install locked JavaScript workspace dependencies.
	pnpm install --frozen-lockfile

.PHONY: generate-api-typescript
generate-api-typescript: install-js-deps ## Generate the shared TypeScript API contract.
	pnpm --filter @konfidence/api-client exec openapi-typescript "$(abspath $(OPENAPI_SPEC))" -o src/schema.d.ts
	pnpm --filter @konfidence/api-client exec oxfmt src/schema.d.ts

.PHONY: check-openapi
check-openapi: generate-api ## Verify committed OpenAPI-derived code is up to date.
	@hack/check-openapi.sh

.PHONY: generate-sqlc
generate-sqlc: hermit ## Generate the API server's database access code from cmd/api/sqlc.yaml.
	cd cmd/api && $(SQLC) generate

.PHONY: docs-reference
docs-reference: hermit ## Generate + transform the CRD reference into api/docs/crd.md.
	@echo "Generating CRD reference (api/docs/crd.md)..."
	@mkdir -p api/docs
	@set -e; \
	tmp=$$(mktemp -d); \
	trap 'rm -rf "$$tmp"' EXIT; \
	crd-ref-docs \
		--source-path="api/v1alpha1" \
		--config="$(REPO_ROOT)/api/.crd-ref-docs.config.yaml" \
		--renderer=markdown \
		--output-path="$$tmp"; \
	hack/transform-crd-docs.sh < "$$tmp/out.md" > "$$tmp/crd.md"; \
	if ! grep -q '^### Resource Types' "$$tmp/crd.md"; then \
		echo "::error::transform produced a degenerate crd.md (no 'Resource Types' section) — refusing to overwrite."; \
		exit 1; \
	fi; \
	mv "$$tmp/crd.md" api/docs/crd.md

.PHONY: schemas
schemas: hermit manifests ## Extract JSON schemas for each CRD version.
	@rm -rf $(SCHEMA_DIR)
	@mkdir -p $(SCHEMA_DIR)
	@for crd in $(CRD_DIR)/*.yaml; do \
		crd_kind=$$(yq ".spec.names.kind" $$crd | tr '[:upper:]' '[:lower:]'); \
		crd_group="$$(yq ".spec.group" $$crd)"; \
		for ver in $$(yq -r '.spec.versions[].name' $$crd); do \
			yq -o=json ".spec.versions[] | select(.name == \"$$ver\") | .schema.openAPIV3Schema" $$crd \
				> "$(SCHEMA_DIR)/$${crd_group}_$${crd_kind}_$${ver}.json"; \
		done; \
	done

.PHONY: validate
validate: schemas check-samples ## Validate all sample resources against their JSON schemas.
	@kubeconform -summary \
		-schema-location default \
		-schema-location "$(SCHEMA_DIR)/{{.Group}}_{{.ResourceKind}}_{{.ResourceAPIVersion}}.json" \
		$(SAMPLE_DIR)

.PHONY: check-samples
check-samples: hermit manifests ## Verify every top-level CRD Kind has a sample in $(SAMPLE_DIR).
	@SAMPLE_DIR=$(SAMPLE_DIR) CRD_DIR=$(CRD_DIR) hack/check-samples.sh

.PHONY: helm-lint
helm-lint: hermit ## Run helm lint against the konfidence chart.
	$(HELM) lint charts/konfidence

## Tool Binaries (Testing)
GINKGO ?= $(LOCALBIN)/ginkgo

##@ Testing

.PHONY: test
test: hermit manifests generate fmt vet test-operators test-pkg test-kden-cli test-conformance-impl test-api ## Run all unit tests.

.PHONY: test-operators
test-operators: hermit manifests setup-envtest ginkgo ## Run unit tests for the konfidence operator.
	KUBEBUILDER_ASSETS="$$($(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" \
		$(GINKGO) --coverprofile=cover-operators.out -v ./api/... $(OPERATOR_TEST_PATHS) ./cmd/konfidence/...

.PHONY: test-pkg
test-pkg: hermit ginkgo ## Run unit tests for shared pkg packages.
	$(GINKGO) --coverprofile=cover-pkg.out -v ./pkg/...

.PHONY: test-kden-cli
test-kden-cli: hermit ginkgo ## Run unit tests for the kden CLI.
	$(GINKGO) --coverprofile=cover-kden-cli.out -v ./cmd/kden/... ./internal/kden/...

.PHONY: test-conformance-impl
test-conformance-impl: hermit ginkgo ## Test the conformance tool implementation; does not execute deployer conformance scenarios.
	$(GINKGO) -v ./internal/conformance/... ./cmd/kden-conformance/...

.PHONY: test-api
test-api: hermit fmt vet ginkgo ## Run unit tests for the API server and kden API client.
	$(GINKGO) --coverprofile=cover-api.out -v ./cmd/api/... ./internal/api/... ./internal/kden/apiclient/... ./internal/auth/... ./internal/artifactdeployment/...

# Setup and registry variables: test/e2e/chainsaw/README.md.
CHAINSAW      ?= chainsaw
CHAINSAW_ARGS ?=
E2E_CLUSTER   ?= konfidence-e2e
E2E_TAG       := e2e-$(shell date +%s)
KLO_REPO      ?= konfidence-project/kubernetes-landscape-orchestrator
E2E_CORE_DIR  ?= .
SUPPORT_BUNDLE ?= support-bundle
E2E_SNAPSHOT_DIR ?= $(REPO_ROOT)/.tmp/e2e-snapshot

.PHONY: e2e-cluster
e2e-cluster: hermit
	$(KIND) get clusters | grep -qx $(E2E_CLUSTER) || $(KIND) create cluster --name $(E2E_CLUSTER)
	$(KIND) export kubeconfig --name $(E2E_CLUSTER)
	$(KUBECTL) apply --server-side -f https://github.com/fluxcd/flux2/releases/latest/download/install.yaml
	$(KUBECTL) apply --server-side -f https://github.com/kubernetes-sigs/gateway-api/releases/latest/download/standard-install.yaml

.PHONY: e2e-up
e2e-up: e2e-cluster ## Create a kind cluster with this checkout's operator and the latest orchestrator main build.
	$(MAKE) -C "$(E2E_CORE_DIR)" docker-build REGISTRY="$(REGISTRY)" TAG=$(E2E_TAG)
	$(KIND) load docker-image $(REGISTRY)/konfidence-operator:$(E2E_TAG) --name $(E2E_CLUSTER)
	$(MAKE) -C "$(E2E_CORE_DIR)" webhook-certs deploy REGISTRY="$(REGISTRY)" NAMESPACE="$(NAMESPACE)" TAG=$(E2E_TAG)
	@# Orchestrator main publishes images per commit but no charts; use the chart from that commit.
	ref=$${KLO_REF:-$$(gh run list --repo github.com/$(KLO_REPO) --workflow main-pipeline.yaml --branch main --status success --limit 1 --json headSha --jq '.[0].headSha')}; \
	test -n "$$ref" || { echo "Set KLO_REF; no successful $(KLO_REPO) main build found." >&2; exit 1; }; \
	printf 'KLO/VDS revision: %s\n' "$$ref"; \
	rm -rf .tmp/klo && mkdir -p .tmp/klo && \
	curl -fsSL "https://github.com/$(KLO_REPO)/archive/$$ref.tar.gz" | tar -xz -C .tmp/klo --strip-components=1 && \
	$(HELM) upgrade --install kubernetes-landscape-orchestrator .tmp/klo/charts/kubernetes-landscape-orchestrator \
		--namespace $(NAMESPACE) --set-string image.tag=$$ref --wait && \
	printf '%s\n' "$$ref" > .tmp/klo/ref
	$(KUBECTL) wait deployment --all --all-namespaces --for=condition=Available --timeout=300s

.PHONY: e2e-up-release
e2e-up-release: hermit ## Create a fresh kind cluster with the latest published Konfidence, orchestrator, and VDS releases.
	@clusters=$$($(KIND) get clusters); \
	if printf '%s\n' "$$clusters" | grep -qx "$(E2E_CLUSTER)"; then \
		echo "Run make e2e-down E2E_CLUSTER=$(E2E_CLUSTER) before selecting a released stack." >&2; exit 1; \
	fi
	$(MAKE) e2e-cluster
	$(MAKE) webhook-certs
	$(KUBECTL) create namespace $(NAMESPACE) --dry-run=client -o yaml | $(KUBECTL) apply -f -
	$(KUBECTL) create secret tls konfidence-webhook-server-cert -n $(NAMESPACE) \
		--cert=/tmp/k8s-webhook-server/serving-certs/tls.crt \
		--key=/tmp/k8s-webhook-server/serving-certs/tls.key --dry-run=client -o yaml | $(KUBECTL) apply -f -
	@konfidence_version=$$(gh release view --repo github.com/konfidence-project/konfidence --json tagName --jq '.tagName'); \
	klo_version=$$(gh release view --repo github.com/$(KLO_REPO) --json tagName --jq '.tagName'); \
	test -n "$$konfidence_version" && test -n "$$klo_version"; \
	printf 'Released Konfidence: %s\nReleased KLO/VDS: %s\n' "$$konfidence_version" "$$klo_version"; \
	rm -rf .tmp/klo && mkdir -p .tmp/klo/charts; \
	$(HELM) pull oci://ghcr.io/konfidence-project/charts/vector-data-service \
		--version "$$klo_version" --untar --untardir .tmp/klo/charts; \
	ca_bundle=$$(base64 < /tmp/k8s-webhook-server/serving-certs/ca.crt | tr -d '\n'); \
	$(HELM) upgrade --install konfidence oci://ghcr.io/konfidence-project/charts/konfidence \
		--version "$$konfidence_version" --namespace $(NAMESPACE) --set api.enabled=false \
		--set-string webhook.caBundle="$$ca_bundle" --wait; \
	$(HELM) upgrade --install kubernetes-landscape-orchestrator \
		oci://ghcr.io/konfidence-project/charts/kubernetes-landscape-orchestrator \
		--version "$$klo_version" --namespace $(NAMESPACE) --wait; \
	printf '%s\n' "$$klo_version" > .tmp/klo/ref
	$(KUBECTL) wait deployment --all --all-namespaces --for=condition=Available --timeout=300s

.PHONY: e2e-down
e2e-down: hermit ## Delete the e2e kind cluster.
	$(KIND) delete cluster --name $(E2E_CLUSTER)

.PHONY: e2e-snapshot
e2e-snapshot: hermit ## Collect cluster state and kind logs into a local support bundle.
	@command -v "$(firstword $(SUPPORT_BUNDLE))" >/dev/null || { \
		echo "Install the Troubleshoot CLI or set SUPPORT_BUNDLE." >&2; exit 1; \
	}
	@test "$$($(KUBECTL) config current-context)" = "kind-$(E2E_CLUSTER)" || { \
		echo "Select kind-$(E2E_CLUSTER) before collecting a snapshot." >&2; exit 1; \
	}
	@umask 077; mkdir -p "$(E2E_SNAPSHOT_DIR)"; \
	E2E_CLUSTER="$(E2E_CLUSTER)" $(SUPPORT_BUNDLE) test/e2e/support-bundle.yaml \
		--interactive=false --auto-update=false --request-timeout=2s \
		--redactors=test/e2e/snapshot-redactors.yaml \
		--output="$(E2E_SNAPSHOT_DIR)/snapshot.tar.gz"

.PHONY: test-e2e
test-e2e: ## Run Chainsaw e2e tests against the current cluster.
	@ref=$$(cat .tmp/klo/ref); \
	test -n "$$ref"; \
	KLO_REF="$$ref" $(CHAINSAW) test test/e2e/chainsaw --config test/e2e/chainsaw/.chainsaw.yaml $(CHAINSAW_ARGS)

.PHONY: setup-envtest
setup-envtest: hermit ## Download the envtest binaries for the configured Kubernetes version.
	@echo "Setting up envtest binaries for Kubernetes version $(ENVTEST_K8S_VERSION)..."
	@$(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path || { \
		echo "Error: Failed to set up envtest binaries for version $(ENVTEST_K8S_VERSION)."; \
		exit 1; \
	}

.PHONY: ginkgo
ginkgo: hermit ## Install ginkgo CLI to LOCALBIN.
	go build -o $(LOCALBIN)/ginkgo github.com/onsi/ginkgo/v2/ginkgo

##@ Build

.PHONY: build
build: manifests generate fmt vet build-operator build-kden-cli build-conformance ## Build all binaries.

.PHONY: build-operator
build-operator: hermit ## Build the konfidence operator binary.
	GORELEASER_CURRENT_TAG=dev goreleaser build --clean --snapshot --single-target --id konfidence -o bin/konfidence

.PHONY: build-kden-cli
build-kden-cli: hermit ## Build the kden cli binary.
	pnpm cli-pages:build
	GORELEASER_CURRENT_TAG=dev goreleaser build --clean --snapshot --single-target --skip=before --id kden -o bin/kden

.PHONY: build-conformance
build-conformance: hermit ## Build the standalone conformance executable.
	GORELEASER_CURRENT_TAG=dev goreleaser build --clean --snapshot --single-target --skip=before --id kden-conformance -o bin/kden-conformance

.PHONY: run
run: manifests generate fmt vet ## Run the konfidence operator from your host.
	go run ./cmd/konfidence/main.go

.PHONY: run-kden-api
run-kden-api: fmt vet ## Run the kden API server locally.
	@API_OIDC_CLIENT_SECRET="$(API_OIDC_CLIENT_SECRET)" API_DB_CONNECTION="$(API_DB_CONNECTION)" go run ./cmd/api/main.go \
		--oidc-enabled=$(API_OIDC_ENABLED) \
		--oidc-issuer-url=$(API_OIDC_ISSUER_URL) \
		--oidc-client-id=$(API_OIDC_CLIENT_ID) \
		--oidc-scopes=$(API_OIDC_SCOPES) \
		--oidc-redirect-url=$(API_OIDC_REDIRECT_URL) \
		--oidc-allowed-return-hosts=$(API_OIDC_ALLOWED_RETURN_HOSTS) \
		--session-cookie-secure=$(API_SESSION_COOKIE_SECURE) \
		--session-cookie-same-site=$(API_SESSION_COOKIE_SAME_SITE) \
		--session-storage-type=$(API_SESSION_STORAGE_TYPE) \
		--ui-asset-path=$(API_UI_ASSET_PATH)

##@ Local Development

DEV_COMPOSE_FILE ?= hack/kden_local_dev/docker-compose.yml

.PHONY: dev-ui
dev-ui: hermit ## Run Vite for access through the local Caddy HTTPS proxy.
	pnpm --filter konfidence-ui dev --host 0.0.0.0

.PHONY: dev-kube-apiserver
dev-kube-apiserver: hermit manifests setup-envtest ## Run a local Kubernetes API server with the CRDs installed; no cluster needed.
	go build -o $(LOCALBIN)/envtest-apiserver ./hack/envtest
	KUBEBUILDER_ASSETS="$$($(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" \
		$(LOCALBIN)/envtest-apiserver --crd-dir $(CRD_DIR) --kubeconfig $(ENVTEST_KUBECONFIG)

.PHONY: dev-registry
dev-registry: ## Start a local OCI registry at localhost:5001.
	@CONTAINER_TOOL=$(CONTAINER_TOOL) KIND=$(KIND) KUBECTL=$(KUBECTL) ./hack/kind/dev-cluster.sh registry

.PHONY: dev-up
dev-up: dev-certs ## Generate certificates and start HTTPS local dependencies and Postgres.
	$(CONTAINER_TOOL) compose -f $(DEV_COMPOSE_FILE) up -d

.PHONY: dev-certs
dev-certs: hermit ## Generate and trust per-machine local development certificates.
	@./hack/kden_local_dev/setup-certs.sh

.PHONY: dev-down
dev-down: ## Stop local dev dependencies started by dev-up.
	$(CONTAINER_TOOL) compose -f $(DEV_COMPOSE_FILE) down

.PHONY: dev-logs
dev-logs: ## Tail logs from local dev dependencies.
	$(CONTAINER_TOOL) compose -f $(DEV_COMPOSE_FILE) logs -f

.PHONY: dev-reset
dev-reset: ## Stop local dev dependencies and delete their data.
	$(CONTAINER_TOOL) compose -f $(DEV_COMPOSE_FILE) down -v

.PHONY: dev-db-migrate
dev-db-migrate: hermit ## Apply the API server's migrations to the Postgres from dev-up.
	go run ./cmd/api/main.go migrate up --db-connection="$(API_DB_CONNECTION)"

.PHONY: dev-cluster
dev-cluster: hermit ## Create a local kind cluster wired to the local OCI registry (starts it if needed).
	@CONTAINER_TOOL=$(CONTAINER_TOOL) KIND=$(KIND) KUBECTL=$(KUBECTL) ./hack/kind/dev-cluster.sh up

.PHONY: dev-cluster-down
dev-cluster-down: hermit ## Delete the local kind cluster and its registry container.
	@CONTAINER_TOOL=$(CONTAINER_TOOL) KIND=$(KIND) KUBECTL=$(KUBECTL) ./hack/kind/dev-cluster.sh down

# Local-only targets (not in pipeline); they cross-compile for Linux themselves.
.PHONY: docker-build
docker-build: hermit ## Build the konfidence operator container image (local use only).
	@mkdir -p bin/linux-build
	GOOS=linux GOARCH=$(DOCKER_GOARCH) GORELEASER_CURRENT_TAG=$(TAG) goreleaser build --clean --snapshot --single-target --id konfidence -o bin/linux-build/konfidence
	$(CONTAINER_TOOL) build -f Dockerfile --build-arg TARGETPLATFORM=bin/linux-build --build-arg OPERATOR_NAME=konfidence -t $(OPERATOR_IMAGE) .

.PHONY: docker-push
docker-push: ## Push the konfidence operator container image.
	$(CONTAINER_TOOL) push $(OPERATOR_IMAGE)

.PHONY: docker-build-api
docker-build-api: hermit ## Build the kden API server container image (local use only).
	@mkdir -p bin/linux-build
	GOOS=linux GOARCH=$(DOCKER_GOARCH) GORELEASER_CURRENT_TAG=$(TAG) goreleaser build --clean --snapshot --single-target --id api -o bin/linux-build/api
	$(CONTAINER_TOOL) build -f Dockerfile.api --build-arg TARGETPLATFORM=bin/linux-build -t $(API_IMAGE) .

.PHONY: docker-push-api
docker-push-api: ## Push the kden API server container image.
	$(CONTAINER_TOOL) push $(API_IMAGE)

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif

.PHONY: install
install: hermit manifests ## Install CRDs into the cluster specified in ~/.kube/config.
	$(HELM) upgrade --install konfidence charts/konfidence --namespace=$(NAMESPACE) --create-namespace --set controller.install=false --set api.enabled=false --set crd.keep=false

.PHONY: uninstall
uninstall: hermit ## Uninstall CRDs from the cluster. Use ignore-not-found=true to suppress errors.
	$(HELM) uninstall konfidence --namespace=$(NAMESPACE) --ignore-not-found

.PHONY: deploy
deploy: hermit manifests ## Deploy the konfidence operator to the cluster specified in ~/.kube/config.
	@# Ensure namespace exists
	@echo "Checking if namespace '$(NAMESPACE)' exists..."
	@kubectl get namespace $(NAMESPACE) >/dev/null 2>&1 || \
		(echo "Creating namespace '$(NAMESPACE)'..." && kubectl create namespace $(NAMESPACE))
	@# Check for webhook certificates and prepare CA bundle
	@HELM_EXTRA_ARGS=""; \
	if [ -f /tmp/k8s-webhook-server/serving-certs/tls.crt ] && [ -f /tmp/k8s-webhook-server/serving-certs/tls.key ]; then \
		echo "Creating webhook certificate secret in namespace '$(NAMESPACE)'..."; \
		kubectl create secret tls konfidence-webhook-server-cert \
			--cert=/tmp/k8s-webhook-server/serving-certs/tls.crt \
			--key=/tmp/k8s-webhook-server/serving-certs/tls.key \
			--namespace=$(NAMESPACE) \
			--dry-run=client -o yaml | kubectl apply -f - || true; \
		echo "✓ Webhook certificate secret created/updated"; \
		if [ -f /tmp/k8s-webhook-server/serving-certs/ca.crt ]; then \
			echo "Setting webhook CA bundle from ca.crt..."; \
			CA_BUNDLE=$$(base64 < /tmp/k8s-webhook-server/serving-certs/ca.crt | tr -d '\n'); \
			HELM_EXTRA_ARGS="--set-string webhook.caBundle=$$CA_BUNDLE"; \
		fi; \
	elif grep -q "webhook.enabled.*true" charts/konfidence/values.yaml 2>/dev/null; then \
		echo ""; \
		echo "⚠️  Warning: Webhooks are enabled but certificates not found."; \
		echo ""; \
		echo "Generate certificates first by running:"; \
		echo "  make webhook-certs"; \
		echo ""; \
		echo "Or disable webhooks with:"; \
		echo "  --set webhook.enabled=false"; \
		echo ""; \
		read -p "Continue deployment without webhook certificates? (y/N): " -n 1 -r CONTINUE; \
		echo ""; \
		if [[ ! $$CONTINUE =~ ^[Yy]$$ ]]; then \
			echo "Deployment cancelled."; \
			exit 1; \
		fi; \
	fi; \
	OIDC_CLIENT_SECRET="$(DEPLOY_OIDC_CLIENT_SECRET)"; \
	if [ -n "$(DEPLOY_OIDC_CLIENT_SECRET_FILE)" ]; then \
		if [ ! -r "$(DEPLOY_OIDC_CLIENT_SECRET_FILE)" ]; then \
			echo "OIDC client secret file is not readable: $(DEPLOY_OIDC_CLIENT_SECRET_FILE)" >&2; \
			exit 1; \
		fi; \
		OIDC_CLIENT_SECRET=$$(<"$(DEPLOY_OIDC_CLIENT_SECRET_FILE)"); \
	fi; \
	if [ -n "$$OIDC_CLIENT_SECRET" ]; then \
		echo "Creating API OIDC client secret in namespace '$(NAMESPACE)'..."; \
		printf '%s' "$$OIDC_CLIENT_SECRET" | kubectl create secret generic konfidence-api-oidc \
			--from-file=client-secret=/dev/stdin \
			--namespace=$(NAMESPACE) \
			--dry-run=client -o yaml | kubectl apply -f - >/dev/null; \
		HELM_EXTRA_ARGS="$$HELM_EXTRA_ARGS --set api.oidc.clientSecretRef.name=konfidence-api-oidc --set api.oidc.clientSecretRef.key=client-secret"; \
	fi; \
	if [ -n "$(DEPLOY_OIDC_TRUST_LOCAL_CA)" ]; then \
		if [ ! -s "$(DEV_CERT_DIR)/rootCA.pem" ]; then \
			echo "Local development CA not found. Run 'make dev-certs' first." >&2; \
			exit 1; \
		fi; \
		echo "Trusting the local development CA in namespace '$(NAMESPACE)'..."; \
		kubectl create configmap konfidence-dev-ca --from-file=ca-certificates.crt="$(DEV_CERT_DIR)/rootCA.pem" \
				--namespace=$(NAMESPACE) --dry-run=client -o yaml | kubectl apply -f - >/dev/null; \
		HELM_EXTRA_ARGS="$$HELM_EXTRA_ARGS \
			--set api.volumes[0].name=dev-ca \
			--set api.volumes[0].configMap.name=konfidence-dev-ca \
			--set api.volumeMounts[0].name=dev-ca \
			--set api.volumeMounts[0].mountPath=/etc/konfidence/ca \
			--set api.env[0].name=SSL_CERT_FILE \
			--set api.env[0].value=/etc/konfidence/ca/ca-certificates.crt"; \
	fi; \
	if [ -z "$(DEPLOY_OIDC_ISSUER_URL)" ]; then \
		echo "No DEPLOY_OIDC_* values set; deploying the operator only (api.enabled=false)."; \
		HELM_EXTRA_ARGS="$$HELM_EXTRA_ARGS --set api.enabled=false"; \
	else \
		HELM_EXTRA_ARGS="$$HELM_EXTRA_ARGS \
			--set api.oidc.issuerURL=$(DEPLOY_OIDC_ISSUER_URL) \
			--set api.oidc.clientId=$(DEPLOY_OIDC_CLIENT_ID) \
			--set api.oidc.redirectURL=$(DEPLOY_OIDC_REDIRECT_URL) \
			--set api.oidc.allowedReturnHosts={$(DEPLOY_OIDC_ALLOWED_RETURN_HOSTS)}"; \
		case "$(DEPLOY_OIDC_ISSUER_URL)" in \
			*host.docker.internal*) \
				echo "Resolving host.docker.internal for the API pod (kind node has no such DNS entry outside Docker Desktop)..."; \
				NODE=$$($(KIND) get nodes --name $(KIND_CLUSTER_NAME) | head -n1); \
				GATEWAY_IP=$$($(CONTAINER_TOOL) exec $$NODE ip route show default | awk '{print $$3}'); \
				echo "  aliasing host.docker.internal -> $$GATEWAY_IP (gateway seen from node '$$NODE')"; \
				echo "  browser login redirects go to https://auth.localhost instead (host.docker.internal doesn't resolve on the host itself)"; \
				HELM_EXTRA_ARGS="$$HELM_EXTRA_ARGS \
					--set api.hostAliases[0].ip=$$GATEWAY_IP --set api.hostAliases[0].hostnames[0]=host.docker.internal \
					--set api.oidc.authorizationURL=https://auth.localhost/api/oidc/authorization"; \
				;; \
		esac; \
	fi; \
	$(HELM) upgrade --install konfidence charts/konfidence \
		--namespace=$(NAMESPACE) \
		--set image.repository=$(REGISTRY)/konfidence-operator \
		--set image.tag=$(TAG) \
		--set api.image.repository=$(REGISTRY)/api \
		--set api.image.tag=$(TAG) \
		--set crd.keep=false \
		$$HELM_EXTRA_ARGS

.PHONY: undeploy
undeploy: hermit ## Undeploy the konfidence operator. Use ignore-not-found=true to suppress errors.
	$(HELM) uninstall konfidence \
		--namespace=$(NAMESPACE) \
		--ignore-not-found

##@ Developer Setup

.PHONY: hermit
hermit: ## Check that Hermit is installed and its environment is activated.
	@command -v hermit >/dev/null 2>&1 || { \
		echo "Hermit is not installed. Please install it from https://cashapp.github.io/hermit/"; \
		exit 1; \
	}
	@hermit status >/dev/null 2>&1 || { \
		echo "Hermit environment is not activated. Run 'source ./bin/activate-hermit' or 'eval \"\$$(hermit env)\"'"; \
		exit 1; \
	}

.PHONY: install-git-hooks
install-git-hooks: hermit ## Install git hooks via prek.
	@echo "Setting up prek (pre-commit) installing git hooks..."
	prek install

.PHONY: uninstall-git-hooks
uninstall-git-hooks: hermit ## Uninstall git hooks via prek.
	@echo "Uninstalling prek (pre-commit) git hooks..."
	prek uninstall

GO_SERVICES := auth discovery exporter
GO_PACKAGES := api kcore x-ware
GO_CMDS     := telark
GO_DIRS      := $(addprefix services/,$(GO_SERVICES)) $(addprefix internal/,$(GO_PACKAGES)) $(addprefix cmd/,$(GO_CMDS))
CHART_DIR    := charts/telark
CRDS_DIR     := charts/telark-crds
REGISTRY     ?= oci://ghcr.io/telark/charts
PYTHON       ?= python3
HELM_DOCS    := go run github.com/norwoodj/helm-docs/cmd/helm-docs@v1.14.2
GOLANGCI_CONFIG := $(CURDIR)/.golangci.yml

# RBAC refuses to render without an admin (templates/_guards.tpl): a placeholder one.
RBAC_SET     := --set features.rbac.enabled=true --set features.rbac.adminEmail=test@example.com
PLANS_SET    := --set features.protectionPlans.enabled=true

.PHONY: help build cli test lint fmt vet helm-lint helm-template helm-validate deps deps-published values-docs models-docs changelog publish-charts check

help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-14s %s\n", $$1, $$2}'

build: ## Build the Go module
	go build ./...

# Release build flags. A dev build takes its version from `git describe`, without the v.
CLI_VERSION ?= $(patsubst v%,%,$(shell git describe --tags --always --dirty))
CLI_VERSION_PKG := github.com/telark/telark/cmd/telark/internal/version

cli: ## Build the telark CLI into bin/telark, stamped with CLI_VERSION (default: git describe)
	CGO_ENABLED=0 go build -trimpath -o bin/telark \
		-ldflags "-s -w -X $(CLI_VERSION_PKG).version=$(CLI_VERSION) -X $(CLI_VERSION_PKG).gitCommit=$$(git rev-parse HEAD) -X $(CLI_VERSION_PKG).buildDate=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
		./cmd/telark

vet: ## go vet the Go module
	go vet ./...

fmt: ## Format the Go code
	gofmt -w services internal cmd

test: ## Run the Go tests
	go test -ldflags=-linkmode=internal ./...

lint: helm-lint ## Run golangci-lint per service and package, or for one with SERVICE=<name>
	@if [ -n "$(SERVICE)" ]; then \
		found=0; \
		for d in $(GO_DIRS); do \
			if [ "$${d##*/}" = "$(SERVICE)" ]; then \
				found=1; \
				echo "== lint $$d =="; \
				golangci-lint run --config "$(GOLANGCI_CONFIG)" ./$$d/... || exit 1; \
				break; \
			fi; \
		done; \
		if [ "$$found" -eq 0 ]; then \
			echo "ERROR: unknown SERVICE='$(SERVICE)'"; \
			echo "Valid names: $(GO_SERVICES) $(GO_PACKAGES) $(GO_CMDS)"; \
			exit 2; \
		fi; \
	else \
		for d in $(GO_DIRS); do \
			echo "== lint $$d =="; \
			golangci-lint run --config "$(GOLANGCI_CONFIG)" ./$$d/... || exit 1; \
		done; \
	fi

helm-lint: ## Lint both charts
	helm lint $(CRDS_DIR) -f $(CHART_DIR)/values.yaml
	helm lint $(CHART_DIR)
	helm lint $(CHART_DIR) $(RBAC_SET) $(PLANS_SET)

helm-template: ## Render the app chart with its defaults
	helm template t $(CHART_DIR)

# The published telark-crds of the pinned version can lack templates this checkout needs, so the local chart takes
# its place. Releases use deps-published.
CRDS_PIN = $(shell awk '/name: telark-crds/ { getline; gsub(/"/, "", $$2); print $$2 }' $(CHART_DIR)/Chart.yaml)

deps: deps-published ## Fetch subchart dependencies into charts/*/charts, telark-crds from this checkout (git-ignored)
	helm package $(CRDS_DIR) --version $(CRDS_PIN) --destination $(CHART_DIR)/charts

deps-published: ## Fetch every subchart as published, as a release packages them
	helm repo add valkey         https://valkey.io/valkey-helm/
	helm repo add kyverno        https://kyverno.github.io/kyverno/
	helm repo add otwld          https://helm.otwld.com/
	helm repo add metrics-server https://kubernetes-sigs.github.io/metrics-server/
	helm dependency build $(CHART_DIR)

# Kubernetes versions to validate against: the chart's kubeVersion floor through
# the newest supported release. Keep in step with Chart.yaml and the
# helm-kubeconform-validate action, which fails if the floor goes untested.
K8S_VERSIONS ?= 1.34.0 1.35.0 1.36.0 1.37.0

# The optional components the defaults leave off, so the full render validates their templates too.
OPTIONAL_SET := --set metrics-server.enabled=true --set ollama.enabled=true \
	--set services.analyzer.enabled=true --set services.registry.enabled=true --set services.scanner.enabled=true \
	--set services.registry.apiServerEndpoints={192.0.2.1:6443,[2001:db8::1]:6443} --set app.security.networkPolicy.privateRegistryCIDRs={10.20.0.0/16} \
	--set features.releases.enabled=true --set features.releases.pairingPolicy.enabled=true \
	--set features.releases.audit.ingest.enabled=true --set features.releases.audit.ingest.tls.secretName=validate \
	--set features.releases.audit.ingest.allowedCIDRs={192.0.2.1/32}

helm-validate: deps ## Schema-validate the default, rbac, plans and full renders for every supported k8s version (kubeconform)
	@mkdir -p /tmp/kubeconform-cache
	@for m in default rbac plans full; do \
	  case $$m in rbac) s='$(RBAC_SET)';; plans) s='$(PLANS_SET)';; full) s='$(RBAC_SET) $(PLANS_SET) $(OPTIONAL_SET)';; *) s=;; esac; \
	  helm template t $(CHART_DIR) $$s --set app.persistence.storageClass=validate \
	    > /tmp/rendered-$$m.yaml || exit 1; \
	  for v in $(K8S_VERSIONS); do \
	    echo "== kubeconform $$m · k8s $$v =="; \
	    kubeconform -strict -summary -ignore-missing-schemas \
	        -kubernetes-version $$v \
	        -cache /tmp/kubeconform-cache \
	        -schema-location default \
	        -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
	        < /tmp/rendered-$$m.yaml \
	      || exit 1; \
	  done; \
	done

values-docs: ## Regenerate each chart's VALUES.md index from values.yaml (helm-docs)
	$(HELM_DOCS) --chart-search-root charts --output-file VALUES.md

models-docs: ## Regenerate the model table (chart README) and the notices row from the analyzer's catalog; PYTHON = its venv
	cd services/analyzer && $(PYTHON) -c "from pathlib import Path; from core.catalog import write_docs; write_docs(Path('../../charts/telark/README.md'), Path('../../THIRD-PARTY-NOTICES.md'))"

# cliff.toml reads PR links + contributors from the GitHub API, which needs GITHUB_TOKEN;
# without one the preview runs offline and leaves them out.
changelog: ## Preview the next release's CHANGELOG.md section (git-cliff); the release workflow prepends it
	git cliff $(if $(GITHUB_TOKEN),,--offline) --unreleased

# Signed like release-charts.yaml, so a manual publish never leaves an unsigned chart in the repo.
publish-charts: deps-published ## Package, push and cosign-sign both charts (run `helm registry login ghcr.io` and `cosign login ghcr.io` first)
	rm -rf .cr-release && mkdir -p .cr-release
	helm package $(CRDS_DIR)  --destination .cr-release
	helm package $(CHART_DIR) --destination .cr-release
	@for pkg in .cr-release/*.tgz; do echo "== push $$pkg =="; \
	  helm push "$$pkg" $(REGISTRY) > .cr-release/push.log 2>&1 || { cat .cr-release/push.log; exit 1; }; \
	  cat .cr-release/push.log; \
	  digest=$$(awk '/[Dd]igest:/{print $$NF}' .cr-release/push.log); \
	  name=$$(helm show chart "$$pkg" | awk '/^name:/{print $$2}'); \
	  [ -n "$$digest" ] || { echo "no digest for $$pkg"; exit 1; }; \
	  cosign sign --yes "$(patsubst oci://%,%,$(REGISTRY))/$$name@$$digest" || exit 1; \
	done

check: lint test ## Lint and test everything
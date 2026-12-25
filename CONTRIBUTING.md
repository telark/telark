# Contributing

Thanks for contributing to Telark. Start with:

- [CONVENTIONS.md](CONVENTIONS.md): coding standards, branches, commits and pull requests.
- [docs/testing](docs/testing/README.md#make-targets): every make target and when to use it, tool versions and CI parity.
- [GOVERNANCE.md](GOVERNANCE.md): roles, the contributor ladder, who approves and merges.

## One repository

Everything lives in [`telark/telark`](https://github.com/telark/telark): services, Helm charts, CRDs, docs and the dashboard SPA in [`ui/`](ui/) (rules in [`ui/AGENTS.md`](ui/AGENTS.md)). Dashboard issues and pull requests go here too, and the rules below apply to all of it.

## Repository layout

```
services/
  auth  discovery  exporter             Go services
  analyzer                              Python / FastAPI service
internal/
  api  kcore  x-ware                    shared Go packages
cmd/
  telark                                the telark CLI
charts/
  telark        application chart
  telark-crds   custom resource definitions (a dependency of telark)
ui/             the dashboard SPA (React, TypeScript, Vite)
.github/        CI and release workflows
docs/           user guides, reference, architecture, security, testing
```

All Go code is one module (the root `go.mod`); module rules are in [CONVENTIONS.md](CONVENTIONS.md#repository-layout).

## Prerequisites

Go (the version on the `go` line of the root `go.mod`), `golangci-lint`, `helm` ≥ 3, Python 3.15 with `venv` for the analyzer, Node.js 26 for the dashboard, and Docker plus a Kubernetes cluster for end-to-end work. Pinned versions and install commands: [docs/testing](docs/testing/README.md#fresh-environment).

## Build, lint, test

```sh
make lint        # golangci-lint per Go service and package (shared root .golangci.yml) + helm lint
make test        # go test for the whole module
make helm-lint   # lint both charts
make fmt         # gofmt
```

- Lint runs with the checked-in config and must report zero issues ([rules](CONVENTIONS.md#go)).
- The analyzer uses `pytest` in a virtualenv: [commands](docs/testing/README.md#analyzer-servicesanalyzer).

## Charts

After any chart change:

```sh
make deps            # once, or after editing dependencies
make helm-lint
make helm-validate   # renders the default, RBAC, plans and full installs and schema-validates with kubeconform
helm template t ./charts/telark --set features.rbac.enabled=true --set features.rbac.adminEmail=test@example.com
```

- After changing `values.yaml`, run `make values-docs` to refresh each chart's `VALUES.md`; CI fails if it drifts.
- `CHANGELOG.md` is generated from Conventional Commits by the release workflow; preview it with `make changelog`.
- Packaging, pushing and signing the charts: [docs/PUBLISHING.md](docs/PUBLISHING.md). Chart conventions: [CONVENTIONS.md](CONVENTIONS.md#helm-charts).

## Branches, commits and pull requests

Rules: [CONVENTIONS.md](CONVENTIONS.md#commits-branches-prs). Who approves and merges: [GOVERNANCE.md](GOVERNANCE.md). Branch from `main`, open the pull request against `main`, fill in the template and get CI green.

## License

By contributing, you agree that your contributions are licensed under the [Apache License 2.0](LICENSE.md).

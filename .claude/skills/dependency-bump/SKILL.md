---
name: dependency-bump
description: Use before changing the version of any third-party dependency, whether asked directly, answering a security advisory (npm audit, govulncheck, pip-audit, SonarCloud), or reviewing a Dependabot PR. Covers Go modules and the Go toolchain, the UI's npm packages, the analyzer's pip locks and the Docker base images. Checks benefits and breaking changes before the bump, then applies it in the repo's pin style and runs every gate it touches. Not for GitHub Actions or pinned CI tools such as golangci-lint, kubeconform or helm-docs (github-actions-edit), nor Helm subcharts (helm-chart-change).
---

# Dependency bumps

Every bump chosen knowingly (what it fixes, breaks, touches in our code), applied in the repo's pin style, proven by each reached area's gates. Look every version up (remembered ones are stale). Actions and pinned CI tools: `github-actions-edit`; Helm subcharts: `helm-chart-change`.

## 1. Before the bump

1. **Current and target.** Current from manifest and lockfile (`go.mod`, `ui/package.json` and `package-lock.json`, `services/analyzer/requirements*.txt`, the `FROM` lines). Target = latest in the current major unless the request names one. Confirm it exists: `npm view <pkg> version dist-tags`, `go list -m -versions <module>`, `pip index versions <pkg>`, `crane digest <image>:<tag>`.
2. **Advisories.** `npm audit --json` in `ui/`, `govulncheck ./...` from the root, `pip-audit -r services/analyzer/requirements.txt`. Per finding: package, advisory, whether it ships (dependency, devDependency or build stage only), first fixed version.
3. **Release notes for every version in between**, not only the target: `gh api repos/<owner>/<repo>/releases` or `CHANGELOG.md` via `gh api .../contents/...` (no WebFetch here). Sort into: security and bug fixes we gain; breaking changes, removals, deprecations; changed peer or engine ranges (e.g. Vite vs `vitest` and `@vitejs/plugin-react`).
4. **Code impact.** Grep for every API, option, flag or config key a breaking change or deprecation names (`vite.config.*`, imports, Dockerfile build args): file:line per hit, or "not used".
5. **Decide.** Breaking change hitting our code, new major, or peer conflict: report options to the user before applying. Otherwise apply and report.

## 2. Apply

- Keep the manifest's pin style: exact stays exact (`npm pkg set devDependencies.vite=8.4.2` after `npm install`, which adds a caret), caret stays caret.
- **npm (`ui/`):** `npm install --ignore-scripts <pkg>@<version>`, then `npm audit fix --ignore-scripts` for transitive advisories. Never `--force`. An `overrides` entry only when no parent release takes the fix; name it in the report. Restart a running Vite (it keeps old modules in memory).
- **Go:** `go get <module>@<version>` and `go mod tidy` from the root, nothing else (no `replace`, no `go.work`, see `go-conventions` → Module). Toolchain bump: the `go` line of `go.mod` and every Go service Dockerfile's `golang:<version>-alpine<release>` build stage together, then the docs stating the version: `docs/testing/README.md`, install URL included.
- **pip (analyzer):** edit `requirements.in` or `requirements-test.in`, regenerate both hash locks with the command in their headers, runtime lock first (`services/analyzer/README.md`).
- **Docker base images:** change every Dockerfile using the base, diff old and new apk databases (`crane export <image> - | tar -x lib/apk/db/installed`, the `P:`/`V:` pairs). Same package set: only the image name changes in `THIRD-PARTY-NOTICES.md`; otherwise regenerate that section per `docs/PUBLISHING.md` (`images-and-releases` → Images).
- **Kyverno modules:** `kyverno/api`, `kyverno/sdk`, `cel-go` from the `require` lines of that release's `go.mod`, never its `replace` lines (a release can build against a fork; this module takes no `replace`). Also diff what Telark reads at runtime: the `PolicyViolation` Event message (`pkg/event/events.go`) and the vpol engine's rule name (the violations parser and reports depend on them).
- **UI toolchain shims (`ui/`)**, kept until plugins catch up: `tsc` is TypeScript 7 (`@typescript/native` in `package.json`), `typescript` the TS 6 compatibility package (typescript-eslint can't load TS 7 yet). The `overrides` entry lets eslint-plugin-react 7.37 run on ESLint 10; `eslint.config.mjs` pins its React version (`'detect'` uses an API ESLint 10 removed): once those plugins support the new majors, return to plain `typescript` and `'detect'` and drop the override. The `minimatch@^10` override lifts ESLint's and typescript-eslint's minimatch to 11 for GHSA-g3hv-75wg-m249 (they call only `minimatch()` and `Minimatch#match`): drop it once both depend on minimatch 11.
- Grep for the old version string afterward: leftovers are history (`CHANGELOG.md`) or misses.

## 3. Verify

- Gate every reached area: `go-service-change-gate` (all services for a shared module or toolchain bump), `verify-ui-change` (type check, lint, full tests, `vite build`), `analyzer-ci-gate`.
- Build every image whose base or lockfile changed, one at a time, locally only (`docker build`, nothing pushed).
- Re-run each touched area's advisory scan: no finding with a fix may remain.

## 4. Report

One line per dependency: from → to, why (advisory IDs, fixes), breaking changes checked and impact, pin style kept, gates and builds with results. List open Dependabot PRs it supersedes (`gh pr list --author app/dependabot`) so the user can close them.

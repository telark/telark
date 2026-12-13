---
name: dependency-bump
description: Use before changing the version of any third-party dependency, whether asked directly, answering a security advisory (npm audit, govulncheck, pip-audit, SonarCloud), or reviewing a Dependabot PR. Covers Go modules and the Go toolchain, the UI's npm packages, the analyzer's pip locks and the Docker base images. Checks benefits and breaking changes before the bump, then applies it in the repo's pin style and runs every gate it touches. Not for GitHub Actions or pinned CI tools such as golangci-lint, kubeconform or helm-docs (github-actions-edit), nor Helm subcharts (helm-chart-change).
---

# Dependency bumps

Goal: every bump is chosen knowingly (what it fixes, what it breaks, what in our code it touches), applied in the style the repo already uses, and proven by the gates of each area it reaches. A version remembered from training data or an old note is stale: look each one up.

Bumping a GitHub Action or a pinned CI tool follows `github-actions-edit`, and a Helm subchart follows `helm-chart-change`. This skill covers the rest.

## 1. Before the bump

1. **Current and target.** Read the current version from the manifest and the lockfile (`go.mod`, `ui/package.json` and `package-lock.json`, `services/analyzer/requirements*.txt`, the `FROM` lines). The target is the latest release within the current major, unless the request names one. Confirm that the target exists: `npm view <pkg> version dist-tags`, `go list -m -versions <module>`, `pip index versions <pkg>`, `crane digest <image>:<tag>`.
2. **Advisories.** `npm audit --json` in `ui/`, `govulncheck ./...` from the root, `pip-audit -r services/analyzer/requirements.txt`. For each finding, record the package, the advisory, whether it ships (dependency, devDependency or build stage only) and the first fixed version.
3. **Release notes for every version in between**, not only the target: `gh api repos/<owner>/<repo>/releases` or the `CHANGELOG.md` through `gh api .../contents/...` (WebFetch is unavailable here). Sort each note into:
   - security fixes and bug fixes we benefit from,
   - breaking changes, removals and deprecations,
   - changed peer or engine ranges (for example a Vite bump against `vitest` and `@vitejs/plugin-react`).
4. **Code impact.** Grep the repository for every API, option, flag or config key that a breaking change or deprecation names (`vite.config.*`, imports, Dockerfile build args). Note each hit with file:line, or "not used".
5. **Decide.** A breaking change that hits our code, a new major, or a peer conflict: report it to the user with the options before applying anything. Otherwise apply and report.

## 2. Apply

- Keep the pin style the manifest already uses: an exact pin stays exact (`npm pkg set devDependencies.vite=8.4.2` after `npm install`, which adds a caret), and a caret range stays a caret.
- **npm (`ui/`):** `npm install --ignore-scripts <pkg>@<version>`, then `npm audit fix --ignore-scripts` for advisories in transitive packages. Never use `--force`. Add an `overrides` entry only when no parent release takes the fixed version, and name it in the report. Restart a running Vite afterward, because it keeps the old modules in memory.
- **Go:** `go get <module>@<version>` and `go mod tidy` from the root, and nothing else (no `replace`, no `go.work`, see AGENTS.md). For a Go toolchain bump, change the `go` line of `go.mod` and every Go service Dockerfile's `golang:<version>-alpine<release>` build stage together. Then sweep the docs that state the version: `docs/testing/README.md`, its install URL included.
- **pip (analyzer):** edit `requirements.in` or `requirements-test.in`, then regenerate both hash locks with the command in their headers, runtime lock first (`services/analyzer/README.md`).
- **Docker base images:** change every Dockerfile that uses the base. Then compare the apk databases of the old and new images (`crane export <image> - | tar -x lib/apk/db/installed`, then diff the `P:`/`V:` pairs). If the package set is unchanged, only the image name in `THIRD-PARTY-NOTICES.md` changes. Otherwise regenerate that section as `docs/PUBLISHING.md` describes (AGENTS.md, Images).
- **Kyverno modules:** On a Kyverno bump, take `kyverno/api`, `kyverno/sdk` and `cel-go` from the `require` lines of that release's `go.mod`, never its `replace` lines (a release can build against a fork, and this module takes no `replace`). Also diff what Telark reads at runtime: the `PolicyViolation` Event message (`pkg/event/events.go`) and the vpol engine's rule name, which the violations parser and the reports depend on.
- **UI toolchain shims (`ui/`):** Two toolchain shims stay until their plugins catch up. `tsc` is TypeScript 7 (`@typescript/native` in `package.json`), while `typescript` is the TS 6 compatibility package, because typescript-eslint can't load TS 7 yet. The `overrides` entry lets eslint-plugin-react 7.37 run on ESLint 10, and `eslint.config.mjs` pins its React version because `'detect'` uses an API ESLint 10 removed. When those plugins support the new majors, go back to a plain `typescript` and `'detect'` and drop the override. The `minimatch@^10` override lifts the minimatch of ESLint and typescript-eslint to 11 for GHSA-g3hv-75wg-m249 (they call only `minimatch()` and `Minimatch#match`), so drop it once both depend on minimatch 11.
- Grep the repo for the old version string afterward: what remains is either history (`CHANGELOG.md`) or a miss.

## 3. Verify

- Run the gate of every area the bump reaches: `go-service-change-gate` (all services for a shared module or toolchain bump), `verify-ui-change` (type check, lint, the full test run and `vite build`), `analyzer-ci-gate`.
- Build every image whose base or lockfile changed, one at a time, locally only (`docker build`, nothing pushed).
- Re-run the advisory scan of each touched area: it must show no finding that has a fix.

## 4. Report

One line per dependency: from → to, why (advisory IDs, fixes), breaking changes checked and their impact on our code, the pin style kept, and the gates and builds run with their results. Also list the open Dependabot PRs that the bump supersedes (`gh pr list --author app/dependabot`) so the user can close them.

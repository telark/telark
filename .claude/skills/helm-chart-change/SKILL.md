---
name: helm-chart-change
description: Use when changing anything under charts/ (values.yaml, templates, Chart.yaml dependencies, the CRDs in telark-crds) or adding or changing a service env var or tunable. Covers the lint, render and kubeconform gate, the generated VALUES.md, and the docs that change in the same diff.
---

# Helm chart change

Done = both charts lint and validate (default and full render), the render holds exactly what you intended, docs updated in the same change. Env-var rules: `go-conventions` → Configuration. CRD schema rules: `crd-changes`. A change to `policies/` or `rbac/` also follows `auth-and-sessions`.

## Chart rules

- The CRD API group is the constant `telark.io` (version `v1alpha1`); labels, annotations and finalizers use the `telark.io/` domain, in both charts and the Go code.
- Optional components stay off by default (see the `system-map` skill, Services; `ollama.enabled`: Insights runs on its rules without a model runtime). A default that turns off a component an existing release runs comes with a carry-over in `telark upgrade`, an upgrade note for plain `helm upgrade`, and the sizes in `cmd/telark/internal/constants/check.go` re-rendered from the new defaults. A new on-by-default pod re-renders those sizes too (with their tests and `CLI.md`), or `telark check` and `install` under-count the cluster's needs.
- A NetworkPolicy rule rendered from a values list sits inside `{{- with .Values...list }}`: from an empty list, `ports:` renders empty and the rule allows every port.
- An egress rule to destinations outside the cluster (registries, model pulls) renders its `to` with `telark.outsideClusterTo`, never hand-written ipBlocks or a cluster-specific value: IPv4 and IPv6 blocks excepting every private, shared, link-local, loopback, multicast, reserved and tunnel range. Pods or nodes on other addresses (EKS IPv6 pods, public pod CIDRs) are not excepted. A rule with ports and no `to` reaches every in-cluster service on those ports. An in-cluster destination (the API server) gets its own rule to its exact addresses (`telark.apiServerEgress`).
- An admission policy refusing a DELETE lets it through in a terminating namespace (`has(namespaceObject.metadata.deletionTimestamp)`), or `kubectl delete namespace` hangs on the objects it guards; its live check deletes a namespace that still holds one.
- A ServiceAccount the chart binds to no role sets `automountServiceAccountToken: false` (SonarCloud kubernetes:S6865 rates it a vulnerability); a pod that still calls the API under it, once a cluster admin grants access, mounts its token through `kubeApiToken`.
- `.Values.app.name` (default `telark`) only prefixes object names: derive names with the `telark.name` and `telark.fullname` helpers, never a hardcoded `telark` or `.Chart.Name` (the CRD chart is `telark-crds`).
- Subchart values, least mechanism: nothing when the subchart's `values.yaml` default is right, a parent `<subchart>:` block only to override, `global.*` only when many subcharts need the value.
- Shared sizing: every service gets `app.shared.resources`; its own `resources:` holds only differing keys, merged over it. No copied shared keys or sizing template branches (copies drift and hide where values come from).
- Reuse existing chart directories and subcharts (e.g. install an existing subchart as its own release), no parallel chart folders.
- Lean `values.yaml`, like a product release: header of about a dozen lines, a one-line inline comment only for a non-obvious why, no dividers or per-key narration. Per-key docs go in the chart's `README.md`.
- A Secret a service writes is rendered by the chart (empty when its value comes later), and the service's Role grants only `get` and `update` on it by `resourceNames`, never `create` or `delete`: `create` can't be limited by name, so a compromised pod could mint any Secret, a ServiceAccount token Secret included.
- Vendored subcharts (`charts/*/charts/`) are git-ignored, rebuilt by `make deps`; `Chart.lock` is committed.

## While editing

- **Identity.** After a template edit, `grep -rn telark charts/*/templates` finds only helper names (`telark.labels`, `telark.fullname`, …) and prose in comments or `NOTES.txt`, never the literal as rendered data.
- **New env var or tunable.** `go-conventions` → Configuration: internal tuning = plain code constant, no env var, no `values.yaml` row; only operator-set values are env vars with a row. Subcharts keep their own keys and defaults.
- **New value key.** `values.schema.json` rejects unknown keys in blocks with `additionalProperties: false`: add it there; `make helm-lint` catches a miss.
- **Subchart override.** Each key under a `<subchart>:` block must change a rendered object: read the subchart template using it (one gated on another value, e.g. a PodDisruptionBudget only with replicas, is a dead value implying a feature). Render with and without the key and diff.
- **CRD field.** Schema first (`crd-changes`). The app chart renders a vendored `telark-crds` copy: `helm dependency build charts/telark` before linting or rendering again. Applying CRDs to a cluster is a user-requested deploy, not part of the code change.
- **Versions.** Leave `Chart.yaml` versions and `services.<svc>.version` alone (release workflows bump them). A change under `charts/telark-crds` (`Chart.yaml` included) reaches users only via a `release-charts` run with `chart=both` (publishes a new telark-crds, re-pins `charts/telark`, since the source now differs from the published chart of that version): say in your report the release needs that run.
- **Subchart bump.** `helm pull` old and new, diff `values.yaml` and `templates/`: removed keys, render-time `lookup` or `fail` gates, new hooks and their images, CRDs gaining `helm.sh/resource-policy: keep`. Grep the repo for the old version (comments and Known limitations included); operator actions go in the version's upgrade notes in `docs/UPGRADE.md`. Also:
  - A cluster-state gate gets notes for every source version the upgrade allows, oldest supported included.
  - A new pre-install or pre-upgrade hook gets a line in CONFIGURATION.md's GitOps section naming the value that turns it off (Argo CD runs it as PreSync on every sync).
  - A kept object stays owned by the release after uninstall: Uninstall docs say a release of another name or namespace fails to install it until it is deleted.
  - Diff nested subchart trees too (`find . -name Chart.yaml` in both pulls); update `charts/telark/THIRD-PARTY-NOTICES.md` to match.
  - A kind the new version drops: try create, update and delete of one on the upgraded cluster (a write-refusing webhook breaks operators' GitOps apps and scripts); upgrade notes say which writes still work.
- **Subchart swap** (another chart, same component). Render both, compare each object field by field: pod and container security context, resources, ServiceAccount (name, token mount), pull secrets, probes, Service ports, the config checksum that restarts pods. Carry over every old default (the new chart's differ silently). Check global values (pull secrets, registries) on a whole-chart render: another subchart can refuse a form the swapped one takes. When two subcharts read `global.imagePullSecrets` in different forms (names vs `{name: ...}`), the names one gets a telark-rendered ServiceAccount carrying the pull secrets (`templates/shared/valkey.yaml`; pods also pull with their ServiceAccount's secrets). A StatefulSet whose selector or claim templates change takes a new name (Kubernetes refuses to patch them) = new, empty storage: upgrade a live release with unchanged client images (no client restarts) and check clients recreate what the server lost (streams, consumers, keys) on their own. Upgrade notes say `--reset-then-reuse-values` or full flags, never `--reuse-values` (keeps the old chart's computed defaults, subchart keys included).
- **Guards on cluster state.** A `lookup` guard never fires in `helm template`, `helm lint` or cluster-less GitOps renders, so no render test covers it: copy it into the CLI's test chart (`cmd/telark/internal/tests/install/testdata/telark`, whose fake cluster answers lookups), say in the upgrade notes GitOps renders skip it, and check the real one with `helm upgrade --dry-run=server` in the live round.
- **Guards on old keys.** Refuse every key the new chart doesn't read (a list of the keys it reads, nested for a block both charts name), not only those the parent's `values.yaml` set: users may have set any key the old chart read. Count a value as set only when it holds a non-null leaf, not `hasKey` or a non-empty map (Helm keeps the `null` that drops a key absent from defaults, so `--set <key>.<leaf>=null` would trip it). The upgrade notes' key map has a row for every key the guard can name.
- **Kubernetes range.** `K8S_VERSIONS` in the `Makefile`, `kubeVersion` in `charts/telark/Chart.yaml` and the kubeconform action stay in step (the action fails when the floor goes untested). The floor also lives in `charts/telark-crds/Chart.yaml`, the CLI's `MinKubernetesVersion` and the two messages beside it, and every doc stating it (README badge and Compatibility, INSTALL, getting-started, CLI.md, docs/testing): a floor change edits them all. A subchart bump whose Kubernetes range starts above the floor (Kyverno's above all) moves the floor, with an upgrade note.
- **Kyverno bump.** Check whether the chart still ships `templates/validate-legacy-policies.yaml`; once gone, drop the CLI's `KyvernoLegacyKindWarning` filter and the `docs/UPGRADE.md` note on those warnings (both exist only for its lookups).

## Gate

From the repo root:

```sh
make deps            # once after a fresh clone, and after dependency or CRD changes
make helm-lint
make helm-validate   # renders the default and the full install and validates them with kubeconform
make values-docs     # regenerates VALUES.md; CI fails when it drifts
```

`make deps` missing a repository: add those in `.github/actions/helm-add-dependency-repos/action.yaml` (CI's list).

Then read the rendered output you changed, each affected optional component on:

```sh
helm template t charts/telark --set features.rbac.enabled=true --set features.rbac.adminEmail=test@example.com --set features.protectionPlans.enabled=true --set app.persistence.storageClass=validate > rendered.yaml
grep -c '^# Source:' rendered.yaml
```

A change behind a `features.*` flag renders with the flag on and off (`make helm-validate` renders the four combinations).

The placeholder class makes the render cover a named class (over one exporter replica refuses to render without one: `templates/_storage_guard.tpl`). `helm template` can't look up live objects, so the cluster-reading storage logic (`templates/_storage.tpl`) needs `helm upgrade --dry-run=server` against a release. Check the document count before trusting a grep; delete `rendered.yaml` afterwards.

## Docs in the same change

For a new or changed chart value or flag:

1. `docs/CONFIGURATION.md`: usage (the `--set` example) and non-obvious gotchas.
2. `charts/<chart>/README.md`: a value-reference row linking that CONFIGURATION section, anchor checked (GitHub lowercases the heading, spaces → hyphens, drops punctuation).
3. `VALUES.md`: `make values-docs`, never by hand.
4. Sweep `README.md`, `docs/concepts.md`, `docs/PUBLISHING.md`, `CONTRIBUTING.md`, service READMEs and the website for stale references (a changed default above all: grep the component's name, not only the key). Write them per `docs-change` → Write it: literal `telark` names, procedures as inline command blocks.

## Report

Renders made, lint and validate results, docs updated.

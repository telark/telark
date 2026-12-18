---
name: helm-chart-change
description: Use when changing anything under charts/ (values.yaml, templates, mode presets, Chart.yaml dependencies, the CRDs in telark-crds) or adding or changing a service env var or tunable. Covers the lint, render and kubeconform gate, the generated VALUES.md, and the docs that change in the same diff.
---

# Helm chart change

Goal: both charts lint and validate in every install mode, the rendered output contains exactly what you intended, and the docs describe the new behavior in the same change. The chart rules are below. `AGENTS.md` keeps the ones every change must see: the chart safety rules under "Helm chart", and the env-var and CRD-first rules under "Go services".

## Chart rules

- The CRD API group is the constant `telark.io` (version `v1alpha1`), and labels, annotations and finalizers use the `telark.io/` domain, in both charts and in the Go code. `.Values.app.name` (default `telark`) only prefixes object names: derive resource names with the `telark.name` and `telark.fullname` helpers instead of hardcoding `telark`, and don't source names from `.Chart.Name` (the CRD chart is named `telark-crds`).
- Wire subchart values with the least mechanism that works: nothing when the subchart's own `values.yaml` default is right, a `<subchart>:` block in the parent only to override a default, and `global.*` only when many subcharts need the same value.
- Sizing is shared: every service gets `app.shared.resources`, and the `app.mode` presets (`modes/minimal.yaml`, `modes/performance.yaml`; `standard` is `values.yaml` itself) resize it. Don't add per-service `resources:` blocks or template branches for them, because per-service overrides drift from the shared block and hide where values come from. If one service truly needs different sizing, change the shared value or ask.
- Reuse the existing chart directories and subcharts (for example, install an existing subchart as its own release) instead of creating parallel chart folders.
- Keep `values.yaml` lean, like a product release: a header of about a dozen lines, a one-line inline comment only for a non-obvious why, no dividers and no per-key narration. Per-key documentation goes in the chart's `README.md`.
- Vendored subcharts (`charts/*/charts/`) are git-ignored and rebuilt by `make deps`; `Chart.lock` is committed.

## While editing

- **Identity.** After a template edit, `grep -rn telark charts/*/templates` should turn up only helper identifier names (`telark.labels`, `telark.fullname`, …) and prose in comments or `NOTES.txt`, never the literal as rendered data.
- **New env var or tunable.** Follow `AGENTS.md` "Configuration": an internal tuning value is a plain constant in code with no env var and no `values.yaml` row, and only a value an operator is expected to set is an env var with a row. Subcharts don't follow `app.mode`.
- **New value key.** `values.schema.json` rejects unknown keys in several blocks: add the key there when the surrounding block sets `additionalProperties: false`; `make helm-lint` catches a missing one.
- **Subchart override.** Each key set under a `<subchart>:` block must change a rendered object: read the subchart template that reads it, since one gated on another value (a PodDisruptionBudget rendered only with replicas) is a dead value that tells readers the component has it. Render with and without the key and diff.
- **CRD field.** Schema first, per `AGENTS.md` "CRDs". The app chart renders a vendored copy of `telark-crds`, so run `helm dependency build charts/telark` before linting or rendering it again. Applying CRDs to a cluster belongs to a deploy the user asked for, not to the code change.
- **Versions.** Leave the `Chart.yaml` versions and `services.<svc>.version` alone; release workflows bump them. A change under `charts/telark-crds` (its `Chart.yaml` included) reaches users only through a `release-charts` run with `chart=both`, which publishes a new telark-crds and re-pins `charts/telark`, since the source then differs from the published chart of the same version: say in your report that the release needs that run.
- **Subchart bump.** `helm pull` the old and new versions and diff their `values.yaml` and `templates/`: removed keys, render-time `lookup` or `fail` gates, new hooks and the images they pull, CRDs that gain `helm.sh/resource-policy: keep`. Then grep the repo for the old version, comments and Known limitations included, and put what operators must do in the version's upgrade notes in `docs/UPGRADE.md`. Also:
  - A gate on cluster state gets notes for every source version the upgrade allows, the oldest supported one included, not only the previous release.
  - A new pre-install or pre-upgrade hook gets a line in CONFIGURATION.md's GitOps section, since Argo CD runs it as PreSync on every sync, naming the value that turns it off.
  - A kept object stays owned by the release after an uninstall: the Uninstall docs say that a release of another name or namespace fails to install it until it is deleted.
  - Diff the nested subchart trees too (`find . -name Chart.yaml` in both pulls) and update `charts/telark/THIRD-PARTY-NOTICES.md` to match.
  - A kind the new version stops supporting: try a create, an update and a delete of one on the upgraded cluster, since a webhook that refuses writes breaks operators' GitOps apps and scripts, and the upgrade notes say which writes still work.
- **Subchart swap** (another chart for the same component). Render both and compare each object field by field: pod and container security context, resources, the ServiceAccount (its name and token mount), pull secrets, probes, Service ports and the config checksum that restarts pods. Carry over every setting the old chart applied by default, since the new chart's defaults differ without a word. Check a global value (pull secrets, registries) on a render of the whole chart, since another subchart can refuse a form the swapped one takes. When two subcharts read `global.imagePullSecrets` in different forms (names for one, `{name: ...}` for the other), the one that takes names gets a ServiceAccount telark renders with the pull secrets on it (`templates/shared/valkey.yaml`), since a pod also pulls with its ServiceAccount's secrets. A StatefulSet whose selector or claim templates change takes a new name, because Kubernetes refuses to patch them. A new name means new, empty storage: upgrade a live release whose client images stay the same, so no client restarts, and check that the clients recreate what the server lost (streams, consumers, keys) on their own. The upgrade notes say to upgrade with `--reset-then-reuse-values` or the full flags, never `--reuse-values`, which keeps the old chart's computed defaults, its subchart's keys included.
- **Guards on cluster state.** A guard that uses `lookup` never fires in `helm template`, `helm lint` or a cluster-less GitOps render, so no render test covers it: copy it into the CLI's test chart (`cmd/telark/internal/tests/install/testdata/telark`), whose fake cluster answers lookups, say in the upgrade notes that GitOps renders skip it, and check the real one with `helm upgrade --dry-run=server` in the live round.
- **Guards on old keys.** Refuse every key the new chart doesn't read (a list of the keys it reads, nested for a block both charts name), not only the old keys the parent's `values.yaml` set: any key the old chart read is one a user may have set. Count a value as set only when it holds a non-null leaf, not with `hasKey` or a non-empty map: Helm keeps the `null` that drops a key the chart's defaults lack, so `--set <key>.<leaf>=null` would still trip it. The upgrade notes' key map has a row for every key the guard can name.
- **Kubernetes range.** `K8S_VERSIONS` in the `Makefile`, `kubeVersion` in `charts/telark/Chart.yaml` and the kubeconform action stay in step; the action fails when the floor goes untested. The floor also lives in `charts/telark-crds/Chart.yaml`, the CLI's `MinKubernetesVersion` and the two messages beside it, and every doc that states it (README badge and Compatibility, INSTALL, getting-started, CLI.md, docs/testing), so a floor change edits them all. A subchart bump whose supported Kubernetes range starts above the floor (Kyverno's, above all) moves the floor with it, with an upgrade note.
- **Kyverno bump.** Check whether the chart still ships `templates/validate-legacy-policies.yaml`. Once it is gone, drop the CLI's `KyvernoLegacyKindWarning` filter and the note on those warnings in `docs/UPGRADE.md`, which only exist for its lookups.

## Gate

From the repo root:

```sh
make deps            # once after a fresh clone, and after dependency or CRD changes
make helm-lint
make helm-validate   # renders every mode and validates it with kubeconform
make values-docs     # regenerates VALUES.md; CI fails when it drifts
```

If `make deps` reports a missing repository, add the repositories listed in `.github/actions/helm-add-dependency-repos/action.yaml` (the list CI uses).

Then read the rendered output you changed, in each mode it affects:

```sh
helm template t charts/telark --set app.auth.bootstrap.admin=test@example.com --set app.mode=<mode> --set app.persistence.storageClass=validate > rendered.yaml
grep -c '^# Source:' rendered.yaml
```

The placeholder class makes the render cover a named class; more than one exporter replica refuses to render without one (`templates/_storage_guard.tpl`). `helm template` cannot look up live objects, so the storage logic that reads the cluster (`templates/_storage.tpl`) needs a `helm upgrade --dry-run=server` against a release to check. Check the document count against what you expect before trusting a grep over the output, and delete `rendered.yaml` afterwards.

## Docs in the same change

For a new or changed chart value or flag:

1. `docs/CONFIGURATION.md`: how to use the value (the `--set` example) and its non-obvious gotchas.
2. `charts/<chart>/README.md`: a value-reference row that links to that INSTALL section. Check that the anchor resolves (GitHub lowercases the heading, turns spaces into hyphens and drops punctuation).
3. `VALUES.md`: `make values-docs`, never by hand.
4. Sweep `README.md`, `docs/concepts.md`, `docs/PUBLISHING.md`, `CONTRIBUTING.md`, the service READMEs and the website for references the change makes stale (a changed default above all: grep for the component's name, not only the key).

User docs use the literal `telark` names, with no custom-app.name caveats, and procedures are inline command blocks rather than scripts.

## Report

List the modes you rendered, the lint and validate results, and the docs you updated.

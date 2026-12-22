---
name: crd-changes
description: Use when adding, changing or removing a field, kind or subresource of a `telark.io` CRD in `charts/telark-crds`, its Go type in `internal/api`, or the exporter code that writes its spec or status.
---

# CRD changes

- One CRD group, `telark.io` `v1alpha1`, all kinds namespaced in the release namespace. The object name is the identity (no `spec.id`). Use FQ names (`applications.telark.io`) or short names (`tapp`). Kinds and fields: [docs/CRDS.md](../../../docs/CRDS.md#kinds).
- **CRD schema first.** The CRDs are strict structural schemas: a field added to a Go type before the schema declares it is pruned by the API server (the write returns 200, the data is gone, nothing is logged). Edit the CRD YAML in `charts/telark-crds/templates/crds/` first, then the Go type, and verify with a read-back, not the status code.
- Stored objects outlive releases, and rolling back one release must still work ([CRDS.md](../../../docs/CRDS.md#schema-changes-across-releases)):
  - New fields are optional. Give one a CRD `default:` when its value is fixed, and have code read a missing field as that default.
  - Never remove or rename a field in one release ("expand, then contract"): release N stops writing the old field and migrates the data, release N+1 drops it from the schema.
  - Clients send only the fields they change, never a whole stored object.
  - Data a `default:` cannot fill (a value computed from other data, a renamed field, objects to rewrite so a dropped field leaves storage) needs an idempotent exporter startup step; the exporter has no migration runner yet, so stop and report before adding the first. List every schema change and step in the version's upgrade notes in `docs/UPGRADE.md`.
- A status the exporter writes as a merge patch (`status.bootstrap`) keeps every field code can empty or reset (a list, a string in a nested object) without `omitempty`: an omitted key leaves the stored value in place, and the read-back then fails the write. A field only ever set may keep it. The test resets the field through the route and reads the stored object.
- A new CRD or subresource also goes into the exporter's Role (`charts/telark/templates/rbac/exporter.yaml`), which names each `telark.io` resource and verb, no wildcard: anything missing fails with a 403 at runtime.

Applying it to the chart (vendored copy, `chart=both`, render gate): the `helm-chart-change` skill.

---
name: system-map
description: Use when working in a telark service or cross-service flow you don't know yet, or changing what a service owns, what runs by default, or how `services/auth`, `services/discovery`, `services/exporter`, the scanner, the analyzer and Valkey talk to each other.
---

# System map

Facts to know before touching code. Linked docs hold the detail; the code wins over any doc.

## What telark is

A control plane for **protection plans** over Kubernetes workloads: it groups workloads into applications, binds policy templates to a scope (applications or namespaces) and a time window, verifies them against live cluster state, and records change history with snapshots. Plans are enforced at admission through Kyverno only when Kyverno is installed (off by default); without it they are recording only (see the `plans-and-kyverno` skill).

## Services

The default install runs 5 pods: `auth`, `discovery`, `exporter`, `ui`, `valkey`. The analyzer, Kyverno, metrics-server, scanner, registry reader and autoscaling are off; without the analyzer, nginx answers `/api/analyzer/` with 503 `{"error":"analyzer_not_installed"}`, so the UI tells "not installed" from "down".

- `exporter` (Go): owns every telark CRD and the snapshot and report volume; seeds built-in access roles, categories and the `TelarkConfig`. The only stateful service.
- `discovery` (Go): groups workloads into applications; change history and snapshots, the protection-plan lifecycle, approvals, violations, reports, Kyverno policies. Also upserts `Application` through the exporter from the updates it queues on `apps:updates`, and delivers the signed webhooks the exporter queues on `notif:events`.
- `auth` (Go): the single admin's password login (RBAC off) or passkey and Google OIDC login (RBAC on), sessions, cleanup on user, group and role deletion.
- `scanner` (Go, off by default; `services/discovery/cmd/scanner`, in discovery's image, its own pod): scans running images with Trivy from the stream `images:scan`. It parses untrusted images, so its pod mounts no Kubernetes token, its egress policy reaches only DNS, Valkey and registries on internet addresses, and it stores no registry credential: callers sign each request (`authz.SignRequest`), and the registry reader hands it one-repository pull tokens (ghcr.io's is the login itself) only for what discovery's inventory holds. Keep it so.
- `analyzer` (Python): local incident analysis. `ui` (TypeScript/React): the dashboard SPA, served by nginx.

Read the service's `README.md` first (auth: also `OIDC.md`; analyzer: `ARCHITECTURE.md`). Flows: [docs/architecture/](../../../docs/architecture/README.md).

## How it fits together

- Everything persisted goes through the **exporter's HTTP API** (`api` clients, `/api/v1/...`, port 8080). Only the exporter writes telark CRDs, except the `AuthRequest` objects people create with `telark auth enroll` or `telark auth reset` (whose status only the exporter writes).
- **discovery** queues application updates on the Valkey stream `apps:updates` (signed with the events key), pushes analysis jobs to the stream `insights:jobs`, and creates and deletes active plans' Kyverno `NamespacedValidatingPolicy` objects when Kyverno is installed.
- **auth** produces sessions; every other API service validates them through the same `x-ware` middleware (the analyzer asks auth).
- Valkey (the `valkey` subchart; env vars and client libraries keep the Redis name) is shared coordination and cache (leader locks, queues, dedup, insights, authz cache). Each service signs in as its own ACL user (`valkey.auth.aclUsers`, passwords in the chart-generated `<release>-valkey-users` Secret) limited to its own key prefixes, but Valkey stays **untrusted**: authorization cache entries are HMAC-signed.

Security model (features, sessions, service identities, route requirements, grants): the `auth-and-sessions` skill.

## Kubernetes objects

- One CRD group, `telark.io` `v1alpha1`, all kinds namespaced in the release namespace. The object name is the identity (no `spec.id`). Use FQ names (`applications.telark.io`) or short names (`tapp`). Kinds and fields: [docs/CRDS.md](../../../docs/CRDS.md#kinds).

Changing one: the `crd-changes` skill.

## Related docs

[docs/README.md](../../../docs/README.md) indexes the docs; also [CONTRIBUTING.md](../../../CONTRIBUTING.md) (setup), [docs/architecture.md](../../../docs/architecture.md) (services, flows, startup), [charts/telark/README.md](../../../charts/telark/README.md) and [SECURITY.md](../../../SECURITY.md).

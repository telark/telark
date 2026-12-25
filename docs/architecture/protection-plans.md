# Protection plans

How plans are implemented, for contributors and reviewers. [Concepts](../concepts.md#protection-plans) explains them to users. discovery owns the lifecycle and the Kyverno policies (`services/discovery/internal/core/plans/protection/`), and the exporter stores the `ProtectionPlan` CR and the reports.

## The feature flag

`features.protectionPlans.enabled` (default off) gates all of this. Off, discovery builds no plan service or controller and gives the insights index a lister that returns no plans. The plan and report routes of discovery and the exporter answer 403 `protection_plans_disabled` in the middleware, the exporter starts no reports sweep, the chart renders no discovery Kyverno rule and no plan policy, and a `ProtectionPlan` kind the API server doesn't serve counts as no references when a category is deleted. With RBAC off and plans on, approval resolves to `automatic` and the decide route answers `rbac_disabled`.

Turning plans off with a plan still running stops the exporter at start ([Switching](../CONFIGURATION.md#optional-features)).

## The resource

The Go type is in `internal/api/plans/protectionplan.go`. The plan's id is its `metadata.name`.

- `scope`: `applications` or `namespaces`, with `exclusions` (kinds for both, named resources for applications only).
- `policies`: ids and params of the [templates](../concepts.md#what-a-plan-contains).
- `mode`: `audit` or `enforce`. `timeMode`: `permanent`, `time_range` or `repeating` (weekdays, start and end, IANA time zone).
- `approvalMode`: `automatic` or `required`. `environmentRef`, `kindRef`, `tagRefs` and `participantRefs` classify the plan.
- Status: phase, reason, conditions, rendered policies, health, the approval and its history, and a repeating plan's open or next `window`.

## Lifecycle

| From | To | Trigger |
|---|---|---|
| (create) | `pending_approval` | approval required |
| (create) | `scheduled` | starts in the future, or between windows |
| (create) | `active` | otherwise, and policies deploy at once |
| `pending_approval` | `active`, `scheduled` | approved before the window ended |
| `pending_approval` | `canceled` | rejected |
| `scheduled` | `active` | window start |
| `scheduled` | `failed` | activation failed |
| `active` | `scheduled` | a repeating plan's window ended |
| `active`, `pending_approval` | `terminated` | the time range ended |
| `scheduled` | `terminated` | the whole range passed unseen, during an outage |
| `scheduled` | `pending_approval` | material edit of an approved repeating plan |
| `active`, `scheduled`, `pending_approval`, `failed` | `canceled` | user cancel |
| `canceled`, `terminated`, `failed` | re-enters | user reactivate |

`draft` exists in the API, but nothing sets it. The controller runs on the discovery leader every 31 seconds, with a timer on the next window edge.

- **Approval mode** is decided by the server. Production always requires approval. Elsewhere a client-sent `automatic` counts only from an Owner on `protection-plans`, and only an Owner relaxes the copy of a `required` plan. An edit can't move an `automatic` plan into Production.
- **Who may decide.** Nobody who created, reactivated or materially edited the spec since the last approval. A decision names the pending request it answers.
- **Locks.** A per-plan lock with a heartbeat serializes decide, update, cancel, reactivate and clear, so a slow exporter can't let it expire under its holder. Names are unique, ignoring case and whitespace (409).
- **Repeating plans.** One approval covers the series. Windows follow the zone's wall clock (RFC 5545), and one that a daylight-saving gap leaves without length doesn't run that day. A material edit is refused while a window is open.
- **Validation** rejects windows already over, duplicate templates, unknown params, `{{` or `}}` in the name or description, and targets in the release namespace or in excluded namespaces. It fails closed: a namespaces scope answers 503 until the excluded list has loaded.

## Admission policies

- **One policy per template and scope namespace**: a `NamespacedValidatingPolicy` (`policies.kyverno.io/v1`), which Kyverno evaluates only in its own namespace. `internal/api/policies/renderer.go` renders them.
- **CEL conditions** hold the scope, the exclusions, and exemptions for controllers and platform writes. Audit plans skip server dry runs, which Kyverno would record as violations. Every user or cluster string goes through one literal encoder (`cel.go`), so it can't inject CEL.
- **Kinds** are listed under their own API version, because Kyverno's report controller can't resolve a `*` version.
- **Messages** name the plan and the requester, in the denial and in the Event.
- **Apply.** Server-side apply, forced, with field manager `telark-protection-plans`. Deletion selects by the [plan label](../CRDS.md#labels-and-finalizers).
- **The bundled Kyverno fails open**: while its webhook is down, requests pass, enforcing plans included ([settings](../CONFIGURATION.md#policy-engine-fail-open)).

## Health and violations

Each tick compares the live policies with a fresh render.

- **`degraded`**: a policy isn't ready, or the cluster doesn't serve the Kyverno kind (older than 1.18), in which case nothing is repaired. It wins over drift.
- **`drifted`**: a policy is missing, unexpected, stale, hand-edited or in the wrong mode. The comparison reads the live spec, so an edit that keeps the `render-hash` annotation still shows.
- **Repair** is this pass's job alone (and once after a deploy). A stale policy is replaced whole, because server-side apply can't drop a field another manager added.
- **`GET protectionplans/{id}/status`** only computes. It repairs and stores nothing.
- **Orphans**, policies whose plan is gone or not active, are deleted after a grace period that spares a create in flight.

Violations are Kubernetes Events with reason `PolicyViolation`, which the API server keeps for about an hour.

- A write the API server retries after a conflict can show more than once: nothing in the Event tells a retry from a new request.
- `GET protectionplans/{id}/violations?window=run` lists the whole run, from the ledger and the live Events. `truncated` says the ledger dropped its oldest rows.
- Cancel, terminate and reject write the phase first and clean up after, so a failed write never leaves an "active" plan enforcing nothing. Orphan cleanup covers a failed cleanup.
- A finished plan has no live violations: its history is in the reports and the run above.

## Reports

- discovery renders HTML, Markdown, JSON or CSV. The exporter stores them under `/reports/plans/<plan id>/`, with the `ledger.json`, and keeps 10 on-demand and 100 window reports per plan.
- The leader copies Events into the ledger before they expire (`PROTECTION_PLAN_REPORT_CHECKPOINT_SEC`, 900 by default).
- A report is captured when a plan ends, is canceled or is parked by an edit, and for each window of a repeating plan.
- Deleting a plan deletes its reports, unless `keepReports=true` moves them to `/reports/kept/<plan id>/`, where they stay until someone deletes them.
- A single report is deleted with `DELETE protectionplans/{id}/reports?report=`, under the same right as the plan. The file is its only record.

## Permissions

On `protection-plans`, each action with its own deny rule:

| Level | Actions |
|---|---|
| ReadOnly | view |
| Contributor | create, edit, duplicate, cancel, reactivate, generate a report |
| Owner | decide, delete, `enforce` on a `namespaces` scope, choose `automatic` |

User writes go through discovery. The exporter serves reads and reports to users and refuses a session that touches lifecycle or spec fields, and its plan delete is Internal.

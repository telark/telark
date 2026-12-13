# Protection plans

How protection plans are implemented, for contributors and reviewers; the user-level explanation is in [Concepts](../concepts.md#protection-plans). discovery owns the lifecycle and the Kyverno policies; the exporter stores the `ProtectionPlan` CR and the reports. Paths starting `data/` are in the shared package `internal/data/`; `discovery/` is `services/discovery/internal/`.

## The resource

`ProtectionPlan` (`protectionplans.telark.io`, `v1alpha1`, namespaced, short name `tplan`; Go type in `data/plans/protectionplan.go`, schema in `charts/telark-crds/templates/crds/protectionplans.yaml`). The plan's name is its `metadata.name`; the REST view returns it as `id`, and flattens `.status` into the top level.

- `scope`: `applications` (`applicationRefs`, application names) or `namespaces`, with optional `exclusions` (kinds for both scope types, named resources for the applications scope only).
- `policies`: template ids and params; the nine [templates](../concepts.md#what-a-plan-contains) are in `data/plans/templates.go`.
- `mode`: `audit` or `enforce`. `timeMode`: `permanent`, `time_range` with `timeRange`, or `repeating` with `repeat` (weekdays, `HH:MM` start and end, an IANA time zone).
- `approvalMode`: `automatic` or `required`; `approval` (state, requester, decider, comment, history), written only by discovery.
- `environmentRef`, `kindRef`, `tagRefs` (category ids) and `participantRefs`.
- Status subresource: `phase`, `reason`, `conditions` (`Ready`, `Approved`, `PoliciesHealthy`), `observedGeneration`, `renderedPolicies`, `health`, `healthDetail`, start and termination stamps, `approval`, and a repeating plan's `window` (the open one or the next).

## Lifecycle

Phases: `draft`, `pending_approval`, `scheduled`, `active`, `terminated`, `canceled`, `failed` (`data/plans/protectionplan.go`). No code path sets `draft`.

| From | To | Trigger | Code |
|---|---|---|---|
| (create) | `pending_approval` | `approvalMode: required` | `InitialPhase`, `discovery/core/plans/protection/approval.go` |
| (create) | `scheduled` | time range starting in the future, or a repeating plan between windows | same |
| (create) | `active` | otherwise; policies deploy immediately | same |
| `pending_approval` | `active` or `scheduled` | approve (`Decide`); refused once the window has ended | `discovery/core/plans/protection/svc.go` |
| `pending_approval` | `canceled` | reject | same |
| `scheduled` | `active` | window start reached (plan controller) | `discovery/controllers/plans/protection/controller.go`, `Activate` |
| `active` | `scheduled` | a repeating plan's window ends; the next one is stamped | controller, `CloseWindow` |
| `active`, `pending_approval` | `terminated` | a time range's end reached | controller, `Terminate` |
| `scheduled` | `terminated` | a time range that passed whole before any controller pass saw it (an outage, a leadership gap), without activating | controller, `Terminate` |
| `scheduled` | `pending_approval` | a material edit of an approved repeating plan between windows | `discovery/core/plans/protection/update/orchestrator.go` |
| `active`, `scheduled`, `pending_approval`, `failed` | `canceled` | user cancel | `Cancel` (`cancellable`) |
| `canceled`, `terminated`, `failed` | re-enters the lifecycle | user reactivate | `Reactivate` (`reactivatable`) |
| `scheduled` | `failed` | activation fails (scope resolution, render or deploy) | `Activate` → `markFailedRemote` |

- **Approval mode** is derived server-side (`ResolveApprovalMode`):
  - The Production environment category is always `required`. Elsewhere the default is `automatic`, a client-sent `required` is honored, a client-sent `automatic` counts only from an Owner on `protection-plans`, and a duplicate of a `required` plan stays `required` unless an Owner relaxes it.
  - `environmentRef` must name a `plan-environments` category (unknown: 400; catalog unreadable: 503), and an edit may not move an `automatic` plan into Production.
- **Who may decide.** Nobody who put the current spec up for approval since the last approval may decide it: the creator, a reactivator and every material editor are recorded as `requested` events in the approval history (`ApprovalRequesters`, `RecordEditor`). A decision must name the pending request it answers (`ValidateDecision` in `approval.go`).
- **Per-plan lock** `lock:plan-decision:<id>` serializes decide, update, cancel, reactivate and clear. It and the name lock are held with a heartbeat (`PlanLockTTL`, twice the deploy budget, extended every third of it), so a slow exporter cannot let the lock expire under its holder.
- **Controller**: runs on the discovery leader, every `PROTECTION_PLAN_TICK_INTERVAL_SEC` (default 31 s) plus a timer armed on the next window edge.
- **Repeating plans** (`data/plans/repeat.go`): a window starts on each listed weekday at `startTime` in `timeZone` and ends at `endTime`, the next day when `endTime` is earlier.
  - **Phase.** `WindowPhase` puts a repeating plan in `active` inside a window and `scheduled` between windows, and never reports it expired: one approval covers the series. Only Go computes `status.window`; the UI formats it.
  - **Wall clock.** Windows follow the zone's wall clock: a time a daylight-saving gap skips takes the offset before the gap, and a repeated time is its first occurrence (RFC 5545). So a window that spans a change is shorter or longer, and one the skipped hour leaves with no length (02:00 to 03:00 in Paris on the spring-forward day) does not run that day. The binaries embed the zone database (`time/tzdata`), since the images are `FROM scratch`.
  - **Edits.** A material edit of an approved repeating plan is refused while a window is open and, between windows, applied and sent back for approval.
- **Names** are unique, case- and whitespace-insensitively, under a Redis lock `lock:plan-name:<name>` (409 on conflict).
- Validation rejects windows already over, targets in the release namespace or in `TelarkConfig.excludedNamespaces` (fail closed: while the excluded list has never loaded, a namespaces-scope create, edit or reactivation answers 503), duplicate templates, unknown params, and `{{` or `}}` in the name or description. `enforce` mode on a `namespaces` scope needs Owner on `protection-plans` (403 otherwise); a Contributor may create audit-mode namespace plans and enforce-mode application plans ([discovery README](../../services/discovery/README.md#responsibilities), Protect).

## Admission policies

- `Render` (`data/policies/renderer.go`) produces Kyverno `NamespacedValidatingPolicy` objects (`policies.kyverno.io/v1`, built on Kyverno's own types from `github.com/kyverno/api`) per scope namespace and template, with the plan's exclusions applied. Kyverno evaluates one only for requests in its own namespace. `matchConstraints` routes the resources and operations a template reaches, each kind under its own API version (`*` only for the any-resource rule, because Kyverno's report controller can't resolve a `*` version); CEL `matchConditions` hold the scope (names, the identity label, the controller exemption), the platform-write exemption, the exclusions and, on an audit plan, a skip for server dry runs (Kyverno would record one as a violation though nothing changed); the validations decide. Every user or cluster string reaches CEL through one literal encoder (`data/policies/cel.go`).
- Name `telark-<plan id>-<template code>-<8 hex of sha256(namespace + application ids)>`, with the [plan labels and annotations](../CRDS.md#labels-and-finalizers) (`data/policies/shared.go`).
- `validationActions` follows the plan `mode` (`Deny` or `Audit`); audit messages read "would be blocked". The message names the plan as the user wrote it, quoted on one line: Kyverno prints a CEL policy's message as written and substitutes nothing in it. Each validation's `messageExpression` appends ` (requested by "<username>")`, quoted so `strconv.Unquote` reads it back; Kyverno prints the result in the denial and in the Event.
- Applied with server-side apply, field manager `telark-protection-plans`, forced (`discovery/core/plans/protection/policies/applier.go`); mode changes are merge patches; deletion selects by the plan label (`CleanupByPlanID`).
- The bundled Kyverno runs with `forceFailurePolicyIgnore`, so when its webhook is down, requests are admitted even for enforcing plans ([security](../security/README.md#kubernetes-privileges)).

## Health and violations

- On every tick the health pass lists the managed policies once and compares each with a fresh render (`discovery/core/plans/protection/health/`). A not-ready policy makes the plan `degraded`, which wins over drift.
  - **`drifted`** covers an active plan with no rendered policies, a missing policy, validation actions that don't match the plan mode, a stale policy (a different `render-hash`, or a live `spec` that differs from the fresh render), a live policy the plan doesn't list and no longer renders, and one it renders but hasn't listed yet.
  - **The comparison.** Specs compare as Kyverno's own `ValidatingPolicySpec` with `equality.Semantic.DeepEqual`; the render sets the CRD's only two defaults (`evaluation.admission` and `evaluation.background`), so a hand edit that keeps the `render-hash` annotation still reads `drifted`.
  - **No `policies.kyverno.io` kind served** (Kyverno older than 1.18): every active plan reads `degraded`, and the pass logs why each time and repairs nothing, while 0.1.x policies keep enforcing.
  - **Repair.** Drifted policies are redeployed, only by this pass (and once after a deploy); a stale one is replaced whole by an update at the listed `resourceVersion`, since server-side apply cannot drop a field another manager added.
  - **The status route** (`GET protectionplans/{id}/status`, Read) only computes: it neither repairs nor persists health. Its `drift` object lists policy names under `missing`, `unexpected`, `mismatched`, `stale` and `added` (each omitted when empty).
- The same pass sweeps orphans: a managed policy whose plan is gone or not `active`, and older than `OrphanGracePeriod` (four deploy budgets, so a create or approval still in flight is left alone), is deleted.
- Violations are Kubernetes Events with `reason=PolicyViolation` on the plan's policies (`discovery/core/plans/protection/violations/violations.go`). Events are pruned after the API server's event TTL, so `RetentionWindow` is 1 h.
  - **Rule name.** Kyverno 1.20 names the rule of every CEL validation `validation`, where 1.19 named none.
  - **Requester.** The requester at the end of the message becomes the row's `requestedBy`, which the ledger and every report format keep; Events from before 0.2.0 have none.
  - **Retries.** A write the apiserver retries after a conflict is judged again on each attempt, and Kyverno records each one, so it can show more than once: nothing in the Event tells a retry from a new request.
  - **The whole run.** `GET protectionplans/{id}/violations?window=run` lists the plan's whole run instead, read as its report reads it: the ledger plus the live Events, with `since` (when the run started) and `truncated` (the ledger dropped its oldest rows at its cap). A plan that never started gets an empty list without `since`.
- `CleanupByPlanID` runs on cancel, terminate, a closed window, reject, clear, failed deployment and edits that withdraw policies, and the rendered-policy list is then blanked. An edit that withdraws policies or parks the plan, and a closed window, checkpoint the ledger first. Cancel, terminate and reject patch the phase first and clean up after, so a failed patch never leaves an "active" plan enforcing nothing; a failed cleanup is left to the orphan sweep. A finished plan therefore reports zero live violations; its history lives in reports and in the run window above ([AGENTS.md](../../AGENTS.md#go-services), Known pitfall).

## Reports

- discovery renders HTML, Markdown, JSON or CSV (`discovery/core/plans/protection/reports/`); the exporter stores them on the reports volume under `/reports/plans/<plan id>/`, keeping 10 on-demand reports and the newest 100 window reports per plan plus a `ledger.json` (`services/exporter/internal/utils/reports/store.go`).
- A leader checkpoint loop merges violation Events into the plan's ledger before they expire (`PROTECTION_PLAN_REPORT_CHECKPOINT_SEC`, default 900, clamped 60–1800). A final report is captured asynchronously right after a plan ends or is canceled. An edit that parks an active plan (moves its start into the future) also writes an end report for that run (`trigger=end`, reason "Plan parked by an edit."). Each window of a repeating plan is one run with one report (`trigger=window`, reason "Window ended.", or "Window closed by an edit." when an edit moves the window away).
- The exporter garbage-collects report directories whose plan no longer exists.
- Deleting a plan deletes its reports, unless the user keeps them (`keepReports=true` on discovery's clear, passed to the exporter's delete). The exporter then moves the plan's directory to `/reports/kept/<plan id>/` with a `plan.json` marker holding the plan's name, and drops the ledger. The sweep reads only `/reports/plans/`, so kept reports stay until someone deletes them, and an older release's sweep never reaches them either. `GET reports/kept` lists them and the usual download route serves them.
- Any report, kept or not, can be deleted one at a time (`DELETE protectionplans/{id}/reports?report=`, Owner with the `deleteprotectionplan` rule, since deleting the plan deletes its reports anyway). Listings read the directories, so the file is the report's only record. A kept plan's last report takes its directory with it.

## Permissions

- User actions go through discovery's plan routes (`services/discovery/internal/authz/requirements.go`, `addPlans`): viewing needs ReadOnly on `protection-plans`, create, edit, duplicate, cancel, reactivate and report generation need Contributor, and clear (delete) needs Owner; each carries its own deny rule. The decide route needs Owner and the handler applies the approve or reject rule. Two rules read the caller's level inside discovery: `enforce` on a `namespaces` scope and a client-sent `approvalMode: automatic` both need Owner. Plan request bodies are capped at 1 MiB and unknown fields are refused.
- The exporter's plan routes serve reads and reports to users, but a user request that touches lifecycle or spec fields (phase, approval, policies, scope, mode, time window, repeat rule, name, …) is refused (`GuardPlanLifecycle`, `services/exporter/internal/constants/plans.go`); only discovery, with its service token, writes them (the exporter's capability map lists no other service on those routes). Plan DELETE on the exporter is Internal; deleting one report is the user-facing route above.

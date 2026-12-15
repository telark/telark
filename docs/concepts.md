# Concepts

The ideas behind Telark: applications, protection plans, change history, Insights and access control. For step-by-step use, start with [Getting started](getting-started.md). For how the services implement them, see [Architecture](architecture.md) and the links at the end of each section.

## Applications

Telark works on applications, not on individual Kubernetes objects. The discovery service watches the cluster and groups workloads into applications by their labels, in this order:

1. `app.kubernetes.io/name`
2. `app.kubernetes.io/part-of`
3. `app.kubernetes.io/instance`, when `app.kubernetes.io/component` is also set
4. `app`

Objects with the same value form one application, across namespaces. When a Deployment, its Service, its ConfigMaps and its autoscaler all carry `app.kubernetes.io/name: checkout`, they make up one `checkout` application, so you protect and inspect `checkout` instead of each object.

Each application is stored as an `Application` resource (`applications.telark.io`) with its health, namespaces, workloads, images and change history. Namespaces excluded in **Settings** (system namespaces by default) are not discovered. An application whose objects are all gone is removed automatically.

Depth: [discovery service](../services/discovery/README.md).

## Protection plans

A protection plan blocks chosen changes to a scope for a time window. It is Telark's answer to "nobody touches checkout between 22:00 and 02:00 tonight".

### What a plan contains

| Part | Choices |
|---|---|
| Scope | **Applications** (one or more applications, in every namespace they run in) or **Namespaces** |
| Exclusions | Kinds to leave unprotected (any scope), or named resources of the selected applications (applications scope only) |
| Policies | One or more templates, listed below |
| Mode | **Audit**: record what would be blocked, block nothing. **Enforce**: refuse the change at admission |
| Schedule | **Time range** (start and end), **Repeating** (weekly windows, for example every Sunday 02:00 to 04:00, on the wall clock of a time zone you choose, daylight saving included) or **Permanent** |
| Execution | **Automatic**: deploys when the window starts. **Requires approval**: nothing deploys until an approver confirms |
| Classification | Optional kind (QA, Testing, Release, Maintenance window, or one an admin adds), environment and tags, used to filter plans. The Production environment always requires approval |

The nine policy templates:

| Template | Blocks |
|---|---|
| Creating any resource | Creating any resource in the scope |
| Updating any resource | Updating any resource in the scope |
| Deleting any resource | Deleting any resource in the scope |
| Images matching blocked patterns | Container images matching registry or name patterns you list |
| Images with blocked tags | Container images with tags you list |
| Changing replica counts | Changing the replica count of Deployments and StatefulSets (applications scope only) |
| Creating, deleting or editing storage | Creating, changing or deleting PVCs and workload volume definitions |
| Updating or deleting ConfigMaps & Secrets | Updating or deleting ConfigMaps and Secrets |
| Changing config mounts & env sources | Changing volume mounts and ConfigMap or Secret sources on workloads |

### How a plan is enforced

While a plan is active, Telark renders each template into a namespaced Kyverno policy (`NamespacedValidatingPolicy`) in every namespace of the scope, minus the exclusions. Kyverno (bundled with the chart by default, or one you already run) checks each request at admission. In audit mode the request goes through and Kyverno records a violation; in enforce mode the request is refused with a message naming the plan.

Telark checks the live cluster every 31 seconds by default and shows the result as the plan's health. A missing or not-ready policy marks the plan **Degraded**; a policy whose content differs from what the plan expects marks it **Drifted** and is redeployed.

By default the bundled Kyverno fails open: if its admission webhook is down, requests are admitted even for enforcing plans. To make enforcement fail closed, see [Policy engine fail-open](CONFIGURATION.md#policy-engine-fail-open).

### Lifecycle

| Phase | Meaning |
|---|---|
| `pending_approval` | Waiting for an approver. The person who requested it cannot approve it |
| `scheduled` | Approved or automatic, waiting for the window to start (a repeating plan, between windows) |
| `active` | Policies deployed and checked |
| `terminated` | The time range ended, or passed while Telark was down; policies removed. Time never ends a repeating plan |
| `canceled` | Canceled by a user, or rejected by an approver; policies removed |
| `failed` | Activation failed (scope, render or deploy error) |
| `draft` | Defined in the API, not used today |

A canceled, terminated or failed plan can be reactivated, and any plan can be duplicated.

A repeating plan is active during each window and scheduled between them, and one approval covers every window. A window that lies in the hour a daylight-saving change skips (02:00 to 03:00 in Paris on the spring-forward day) does not run that day. When it requires approval, a change to its scope, policies, schedule or mode waits until an open window ends, and between windows it sends the plan back for approval.

### Violations and reports

Violations come from the Kubernetes Events Kyverno writes, which the API server keeps for about an hour. Telark copies them into a per-plan ledger every 15 minutes, so a report covers the whole window. When a plan ends or is canceled, Telark captures a final report automatically, and each window of a repeating plan gets a report of its own (the newest 100 are kept); you can also generate one on demand, as HTML, Markdown, JSON or CSV. A plan's page lists every admission decision since the plan (or its window) started, from that ledger, so an ended plan keeps its list. Deleting a plan deletes its reports unless you choose to keep them, and kept reports stay under **Reports** until someone deletes them. Whoever may delete plans may also delete any single report, from the plan's page or from **Reports**.

Depth: [protection plans](architecture/protection-plans.md).

## Change history and rollback

When an application changes, discovery records the change field by field (an image, a replica count, an environment variable, a deleted object) and stores a sanitized snapshot of the manifests as they were before the change. The history and snapshots appear on the application's page.

A rollback applies a chosen snapshot back to the cluster: missing objects are created and changed ones replaced. A rollback is recorded as a change of its own, so it can be rolled back too, and an in-progress rollback can be aborted.

History names who made a change for most kinds, from annotations a chart-installed Kyverno policy adds. Secrets are not annotated, so a Secret change shows no author ([Last-modified annotations](CONFIGURATION.md#last-modified-annotations)).

Depth: [discovery rollback](../services/discovery/README.md#rollback).

## Insights

Insights helps you understand why an application is unhealthy and what to improve in its setup. It is decision support: it suggests causes and fixes, and never changes the cluster.

### Incident cards

When an application degrades, the analyzer reads its overview, recent change history, warning events and the status of the affected workloads, then writes one card per affected workload. Each card names the likely cause: out of memory, image pull failure, crash loop, scheduling, failing probes, resource pressure, a stuck rollout, or a regression that started right after a config or resource change. It lists the evidence it used and the change it followed, and it resolves on its own when the workload recovers.

Analysis runs when you select **Analyze**, or automatically on incidents and recoveries when you turn that on in **Settings**.

### Setup review

The analyzer also reviews each application against setup rules in 10 categories: reliability, resources, scaling, security, images, config, networking, change risk, protection and consistency. It lists what to fix as recommendation cards, such as a single replica with no disruption budget in production. Reviews run after every analysis and every 2 hours by default, and never use the model.

An application counts as production when a namespace, or the environment of a protection plan covering it, matches a naming pattern (by default names containing `prod`, `production` or `prd`). Production raises the severity of some rules.

### How findings are produced

Deterministic rules decide every finding: its cause, its evidence and its severity. A small open-weight model (by default `granite4:350m-h`) then rewrites the title and summary of incident cards to read more naturally. Telark discards any rewrite that drops a fact from the rule's text or adds one, and keeps the rule's text instead. Recommendation cards are never rewritten.

The model runs in your cluster through Ollama, which the chart installs on request (`ollama.enabled=true`, off by default); without it the cards keep the rule text. No data leaves the cluster, no API key is needed, and it works air-gapped once the model is loaded.

### Limits

- A card is a starting point. It can be wrong or incomplete, so check the evidence it cites.
- A run writes at most three incident cards.
- On the default CPU sizing, the model's rewrite takes several seconds per card. If the model is missing or slow, the cards keep the rule text.
- Usage rules need metrics-server data collected over at least 12 hours.
- Insights is on by default and optional: turn it off in **Settings** and the rest of Telark works as before.

Depth: [how the analyzer works](../services/analyzer/ARCHITECTURE.md), [analyzer service](../services/analyzer/README.md).

## Access control

### Signing in

People sign in with a passkey or with Google SSO; there are no passwords. The bootstrap admin enrolls with a one-time link from `telark auth enroll`. Admins create other accounts on **Members** and send each owner a one-time enrollment link. Once the bootstrap admin turns them on in **Settings**, Google SSO and passkey self-registration let people create their own ReadOnly account. Admins then grant roles. See [First admin](INSTALL.md#2-first-admin) and [Login and SSO](../services/auth/OIDC.md).

### Roles, levels and deny rules

Permissions are managed under **Administration**, with users, groups and roles.

A role grants a level on one or more areas, such as `applications`, `protection-plans`, `insights`, `images`, `users` or `settings`, or on `ALL` areas. The levels, from lowest to highest:

| Level | Typical use |
|---|---|
| ReadOnly | View |
| Contributor | Create and edit, for example create plans or run an analysis |
| Owner | Manage, for example approve plans, enforce a plan on whole namespaces, manage users |
| Admin | Everything, including sign-in settings |

A user's permissions combine their own roles and the roles of their groups. Only active users and active, unexpired roles count.

A role can also carry deny rules for single actions. A deny rule wins over any level, so you can grant Owner on protection plans and still deny approving them. Nobody can grant a role above their own level or change their own roles.

Depth: [security model](security/README.md).

# Concepts

New here? Start with [Getting started](getting-started.md). For the implementation, see [Architecture](architecture.md).

## Applications

Telark groups Kubernetes objects into applications, across namespaces, by the first of these labels it finds:

1. `app.kubernetes.io/name`
2. `app.kubernetes.io/part-of`
3. `app.kubernetes.io/instance`, when `app.kubernetes.io/component` is also set
4. `app`

Namespaces excluded in **Settings** (system namespaces by default) are skipped, and an application whose objects are all gone is removed. Details: [discovery](../services/discovery/README.md).

## Protection plans

A protection plan blocks chosen changes to a scope for a time window, such as `checkout` between 22:00 and 02:00 tonight.

### What a plan contains

| Part | Choices |
|---|---|
| Scope | **Applications**, in every namespace they run in, or **Namespaces** |
| Exclusions | Kinds, or named resources (applications scope only) |
| Policies | One or more templates, listed below |
| Mode | **Audit** records what would be blocked. **Enforce** refuses the change |
| Schedule | **Time range**, **Repeating** (weekly windows in a time zone you choose) or **Permanent** |
| Execution | **Automatic**, or **Requires approval** before anything deploys. The Production environment always requires it |
| Classification | Optional kind, environment and tags, to filter plans |

| Template | Blocks |
|---|---|
| Creating, updating or deleting any resource (three templates) | That operation, on anything in the scope |
| Images matching blocked patterns, images with blocked tags | Images by registry, name or tag |
| Changing replica counts | Scaling Deployments and StatefulSets (applications scope only) |
| Creating, deleting or editing storage | Changes to PVCs and workload volumes |
| Updating or deleting ConfigMaps & Secrets | Those two operations |
| Changing config mounts & env sources | Where workloads mount or read config from |

### How a plan is enforced

While a plan is active, Telark deploys each template as a Kyverno policy in every namespace of the scope, and Kyverno checks each request at admission. In enforce mode, the refusal names the plan.

Telark checks those policies about every 30 seconds. One that isn't ready makes the plan **Degraded**. A missing or altered one makes it **Drifted** and is redeployed.

The bundled Kyverno fails open by default: while its webhook is down, requests pass, enforcing plans included ([how to change it](CONFIGURATION.md#policy-engine-fail-open)).

### Lifecycle

| Phase | Meaning |
|---|---|
| `pending_approval` | Waiting for an approver, who can't be the person who requested it |
| `scheduled` | Waiting for its window, or between windows |
| `active` | Policies deployed and checked |
| `terminated` | The time range ended, policies removed |
| `canceled` | Canceled, or rejected by an approver, policies removed |
| `failed` | Activation failed |

Canceled, terminated or failed plans can be reactivated, and any plan duplicated.

One approval covers every window of a repeating plan. A change to its scope, policies, schedule or mode waits for an open window to end and needs a new approval.

### Violations and reports

A plan's page lists every admission decision since the plan, or its current window, started. Telark captures a report when a plan ends or is canceled and after each window of a repeating plan, and you can generate one at any time as HTML, Markdown, JSON or CSV. Deleting a plan deletes its reports unless you choose to keep them.

Details: [protection plans](architecture/protection-plans.md).

## Change history and rollback

For each change, Telark records which fields changed and keeps a sanitized snapshot of the manifests from before it. A rollback applies one: missing objects are created and changed ones replaced. It is recorded as a change, so it can be rolled back too.

History names who made a change for most kinds, but not for Secrets ([last-modified annotations](CONFIGURATION.md#last-modified-annotations)). Details: [rollback](../services/discovery/README.md#rollback).

## Insights

Insights explains why an application is unhealthy and what to improve in its setup. It never changes the cluster. Turn it off in **Settings**.

### Incident cards

When an application degrades, the analyzer writes a card per affected workload (at most three per run). It names the likely cause, such as out of memory, an image pull failure or a recent config change, with its evidence.

Analysis runs when you select **Analyze**, or on every incident and recovery once you turn that on in **Settings**.

### Setup review

Every 2 hours by default, and after each analysis, the analyzer checks each application against setup rules such as reliability, scaling, security and networking. Each recommendation card says what to fix.

Some rules are stricter in production, meaning a namespace or plan environment named with `prod`, `production` or `prd` by default.

### How findings are produced

Deterministic rules decide each finding's cause, evidence and severity. With the optional Ollama runtime, a small local model rewords incident cards, and Telark discards any rewording that drops or adds a fact. Nothing leaves the cluster.

### Limits

- Cards can be wrong: check the evidence.
- Usage rules need at least 12 hours of metrics-server data.
- Without the model, cards keep the rule text.

Details: [how the analyzer works](../services/analyzer/ARCHITECTURE.md).

## Access control

By default one built-in `admin` signs in with a password ([single admin](CONFIGURATION.md#single-admin)). With `features.rbac.enabled`, people sign in with a passkey or Google SSO, the roles below apply. The bootstrap admin enrolls with a one-time link from `telark auth enroll`, and admins send everyone else theirs. Google SSO and self-registration are off until the bootstrap admin turns them on, and both create ReadOnly accounts ([first admin](INSTALL.md#2-first-admin), [SSO](../services/auth/OIDC.md)).

A role grants a level on areas such as `applications` or `protection-plans`, or on `ALL`:

| Level | Typical use |
|---|---|
| ReadOnly | View |
| Contributor | Create and edit, such as creating plans or running an analysis |
| Owner | Manage, such as approving plans, enforcing on whole namespaces or managing users |
| Admin | Everything, sign-in settings included |

Permissions combine a user's own roles and their groups' roles. A deny rule for one action wins over any level: grant Owner on plans and still deny approving them. Nobody can grant a role above their own level.

Details: [security model](security/README.md).

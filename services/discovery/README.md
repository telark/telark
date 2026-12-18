# discovery service

Discovery watches the cluster, groups workloads into applications, records each change with a snapshot of the manifests, and runs rollbacks. It also drives protection plans, collects the image inventory, serves the Insights lists and delivers webhooks. Replicas share the work over Valkey.

It stores everything through the [exporter](../exporter), application updates included: it queues them on Valkey and its own apply workers persist them. The one direct write is `applications/status`, patched by the rollback controller.

## Architecture

```mermaid
flowchart LR
  K[(Kubernetes API)] -->|watch| D[derive, diff, snapshot]
  D -->|manifests| E[exporter]
  D -->|apps:updates| V[(Valkey)]
  V --> A[apply workers] -->|Application| E
  D -->|insights:jobs| V
  E -->|notif:events| V
  V --> W[webhook delivery] --> T[targets]
  P[plan controller] -->|Kyverno policies| K
  I[image loops] -->|images:*| V
```

## Responsibilities

- **Discover.** Groups workloads by their identity labels, across namespaces. The label value names the `Application`, lowercased with `_` as `-`, and one that still isn't a DNS name is skipped. The release namespace is hidden unless [self-monitoring](../../docs/CONFIGURATION.md#self-monitoring) is on, and plans can never target it.
- **Record changes.** Compares the live application with the stored one ([How change detection works](#how-change-detection-works)) and snapshots the manifests from before the change, as audit trail and rollback target.
- **Apply.** Updates are signed on the stream, and an entry that doesn't verify is dropped, because Valkey is untrusted. Each application has one worker at a time, and an older update never follows a newer one. Failures retry for up to 24 h.
- **Deliver webhooks.** One consumer group per target, so a slow target holds back no other and a new one gets no backlog. Deliveries survive a restart ([Webhooks](../../docs/CONFIGURATION.md#webhooks)).
- **Trigger analysis.** Queues a job on `insights:jobs` for each authored incident or recovery. Best effort, so the analyzer can be absent.
- **Protect.** Owns the plan lifecycle, approval, Kyverno policies, health repair, violations and reports. Phases, validation and rules: [protection plans](../../docs/architecture/protection-plans.md).
- **Roll back.** Puts a snapshot back ([Rollback](#rollback)).
- **Clean up.** Resets an application whose objects are gone (`DISCOVERY_AUTO_CLEANUP_*`).

## How change detection works

Overlapping signals collapse into one `changeClass`:

| Class | Trigger |
|---|---|
| `topology` | Objects added or removed |
| `deployment` | Image reference changed |
| `scaling` | Replica count changed |
| `resources` | CPU or memory requests or limits changed |
| `config` | Env-var keys or ports changed |
| `incident` | Health degraded or down |
| `recovery` | Health restored |
| `rollback` | A snapshot was applied |
| `drift` | Several of these in one window |

- The author comes from the `telark.io/last-modified-*` annotations, and only when they changed with the write. A `/scale` write or a health change has no author.
- A periodic tick catches what the informers missed. It waits two ticks first, so that the informer flush, which holds the old object, can record the change.
- An application already down when first seen gets an incident entry, so it is analyzed and its recovery recorded.

## Distributed coordination

- **The leader** (a Valkey lease) runs the informer flush, the tick, the plan and rollback controllers, the report checkpoint and the image loops.
- **Every replica** runs informers, apply workers and webhook delivery, and serves the API. One that receives an application reset forwards it to the leader, only after the Kubernetes API confirms that pod's address, because the address in Valkey can be forged.
- **A rebuild** lists every namespace that holds an object of the application, so a multi-namespace application is never rebuilt from part of it.

## Rollback

A client adds a pending rollback to the `Application`, and the controller replaces each object with the snapshot's. It is a full replace, so fields that other managers added later go away too.

- A rollback is one history entry, with its own snapshot, so it can itself be rolled back.
- Retention (`snapshots.maxPerApp`) keeps whole generations. One that misses a namespace of the application is refused as a target.
- The caller is notified of the outcome: success, failure or abort.

## Dependencies

- **Shared packages:** `data`, `kcore`, `rest`, `x-ware`.
- **Peers:** the exporter, the scanner, the registry reader, metrics-server and the kubelets.
- **Valkey:** the streams `apps:updates`, `insights:jobs` and `images:scan`, and the [`images:*` keys](#image-inventory). It reads `notif:events`, `analyzer:*` and `images:vuln`. Coordination keys: [Valkey keys](../../docs/architecture/README.md#valkey-keys).

## Configuration

Every variable: [chart README](../../charts/telark/README.md#servicesdiscoveryenv). Size a cluster with the [install mode](../../docs/CONFIGURATION.md#sizing-modes) first.

| Variable | Default | Description |
|---|---|---|
| `SELF_MONITORING_ENABLED` | `false` | Show the release namespace |
| `APPLICATION_APPLY_WORKERS` | `8` | Apply workers per replica |
| `DISCOVERY_K8S_CLIENT_QPS`, `DISCOVERY_K8S_CLIENT_BURST` | `100`, `200` | Kubernetes client limits |
| `DISCOVERY_AUTO_CLEANUP_ENABLED`, `DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED` | `true` | Detect empty applications, and reset them (`false` only logs) |
| `PROTECTION_PLAN_REPORT_MAX_VIOLATIONS` | `5000` | Violations kept per plan |
| `PROTECTION_PLAN_REPORT_CHECKPOINT_SEC` | `900` | How often violations are saved. Kubernetes drops the Events after an hour |
| `DISCOVERY_SCANNER_ENABLED` | `services.scanner.enabled` | Queue scan jobs |
| `DISCOVERY_IMAGES_INTERVAL_SEC`, `DISCOVERY_IMAGES_RETENTION_HOURS` | `300`, `168` | [Image inventory](../../docs/IMAGES.md#image-inventory) |
| `DISCOVERY_IMAGES_USAGE_SAMPLE_SEC`, `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS`, `DISCOVERY_IMAGES_USAGE_DAILY_DAYS`, `DISCOVERY_IMAGES_USAGE_MAX_SERIES` | `60`, `14`, `90`, `2000` | [Image usage](../../docs/IMAGES.md#image-usage-and-version-comparison) |
| `REGISTRY_READER_INTERVAL_SEC`, `REGISTRY_READER_DOCKER_HUB_GAP_SEC` | `30`, `600` | [Registry reader](../../docs/IMAGES.md#registry-metadata) |

Valkey access: [users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls).

## API

Under `/api/v1/`. Read, Write and Owner are levels on the scope, and the name after them is the action its deny rule takes (`<scope>.<action>.deny`). Internal routes answer only the registry reader.

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `cluster/namespaces` | Read on `applications` or `insights` | Namespace filter |
| `GET` | `cluster/namespaces/{namespace}/workloads`, `cluster/namespaces/{namespace}/resources` | Read | A namespace's objects |
| `GET` | `discovery/status` | Read | Discovery state |
| `POST` | `applications/{name}/reset` | Owner, `deleteapplication` | Delete and rediscover |
| `POST` | `applications/{name}/rollbacks`, `applications/{name}/rollbacks/{rollbackId}/abort` | Write, `rollbackapplication` | Start, abort a rollback |
| `GET` | `insights` | Read | All insight cards |
| `GET` | `insights/applications` | Read | Cards of up to 100 applications |
| `GET` | `policytemplates` | Read, `viewprotectionplans` | Template catalog |
| `POST` | `protectionplans/prepare` | Write, `createprotectionplan` | Create |
| `POST` | `protectionplans/{id}/revise` | Write, `editprotectionplan` | Edit |
| `POST` | `protectionplans/{id}/duplicate` | Write, `duplicateprotectionplan` | Copy |
| `POST` | `protectionplans/{id}/cancel` | Write, `cancelprotectionplan` | Cancel |
| `POST` | `protectionplans/{id}/reactivate` | Write, `reactivateprotectionplan` | Run again |
| `POST` | `protectionplans/{id}/decision` | Owner, `approveprotectionplan` or `rejectprotectionplan` | Approve or reject |
| `DELETE` | `protectionplans/{id}/clear` | Owner, `deleteprotectionplan` | Delete (`keepReports=true` keeps its reports) |
| `GET` | `protectionplans/{id}/status` | Read, `viewprotectionplans` | Policy health |
| `GET` | `protectionplans/{id}/violations` | Read, `viewprotectionplanviolations` | Violations |
| `POST` | `protectionplans/{id}/reports` | Write, `generateprotectionplanreport` | Render a report |
| `GET` | `inventory`, `inventory/repository`, `inventory/application` | Read on `images` | Images, by repository or application |
| `GET` | `inventory/repository/compare` | Read on `images` | Compare two versions |
| `POST` | `inventory/scan` | Write on `images` | Scan one version again |
| `GET` | `inventory/scan/findings`, `inventory/scan/diff` | Read on `images` | Scanner results |
| `GET` | `inventory/registry` | Read on `settings` | Registry access state |
| `GET` | `inventory/registry/work`, `inventory/registry/pulls` | Internal | Versions to read, tokens to fetch |
| `POST` | `inventory/registry/results` | Internal | Registry metadata |
| `GET` | `status/live`, `status/ready` | Public | Probes |

- A new plan route must carry a deny rule (`TestEveryPlanRouteIsDenyable`). Reports include admission decisions, so withholding violations alone doesn't hide them.
- Excluded namespaces never appear in a read. While the list can't be loaded, those reads answer 503 rather than leak one.

### Insights list

`GET insights` is served from an index in each replica's memory, refreshed from `analyzer:index` every 15 s, so a request never reads Valkey.

- An open card not seen for 24 h reads as `stale`. Nothing stores that state.
- `fresh=true` refreshes the index first. The dashboard sends it after its own writes, which would otherwise not show yet.
- Filters: `category`, `kind`, `severity`, `state`, `namespace`, `triage`, `environment`, `q`, `id`, `app`, with `page` and `pageSize`. The order is fixed: most severe, then most recent.
- `namespace` filters on the workload's namespace, which can differ from the document's in a multi-namespace application. Triage addresses use the document's.
- Users who can read insights are notified once per Critical incident. The latch `insights:notified:<id>` makes one replica send it.

### Image inventory

The leader reads the digests of Running pods into Valkey. What each read shows, the settings and the bounds: [IMAGES.md](../../docs/IMAGES.md).

| Key | Holds |
|---|---|
| `images:sum`, `images:repo:<repository>` | repositories, and the versions of one |
| `images:wc:<ns>/<kind>/<name>` | each container's current and previous digest |
| `images:hist:<repository>`, `images:moved` | digest changes, and tags that moved in the last 24 hours |
| `images:meta` | the last pass, and whether it was complete |
| `images:reg`, `images:regaccess`, `images:regissued` | registry metadata, Secret access, versions handed to the reader |
| `images:scanconf` | settings for the scanner ([contract](../scanner/README.md#contract)) |
| `images:ru:*` | usage rollups, health scores and the last sample |
| `images:cmp:<ns>/<kind>/<name>` | before-and-after verdicts the analyzer reads |

- Only a complete pass deletes anything, so a failed listing never looks like removed workloads.
- A container's digest is the one most of its pods run, so a rollout counts as a change once the new digest has the majority. The same tag on a new digest is a moved tag.
- **The registry reader** (`cmd/registry-reader`) is a second binary of this image with its own ServiceAccount and no Valkey user, so the process that holds registry credentials reaches little else. Discovery accepts results only for the versions it last handed out ([security](../../docs/security/README.md#registry-credentials)).
- **Kubelet reads** use a separate ServiceAccount, so a kubelet never sees discovery's own token ([security](../../docs/security/README.md#kubelet-reads)).

## Build & run

From the repository root, since the image includes `internal/`:

```sh
go build -o /tmp/discovery ./services/discovery
go test -race ./services/discovery/...
docker build -f services/discovery/Dockerfile -t ghcr.io/telark/discovery:<version> .
```

Runs in-cluster through the [telark chart](../../charts/telark) ([install](../../docs/INSTALL.md), [contribute](../../CONTRIBUTING.md)).

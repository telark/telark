# CRD reference

The `telark-crds` chart defines ten CRDs, all in group **`telark.io`**, version **`v1alpha1`** (fixed, whatever `app.name`), namespaced in the release namespace and kept on uninstall ([full teardown](INSTALL.md#full-teardown) removes them). Six install always; the rest follow the [optional features](CONFIGURATION.md#optional-features), through the app chart's `crds.enabled` or the CRD chart's own `features.*.enabled` flags, which carry the same names. Turning a flag off deletes no CRD.

`kubectl get telark -n telark` lists every kind but the `telark-auth` category. Some plurals collide (Argo CD's `applications`): use full or short names.

## Kinds

| Kind (plural `.telark.io`) | Short | `/status` | Installed | Purpose |
|---|---|---|---|---|
| `Application` (`applications`) | `tapp` | yes | always | Discovered workloads grouped into one unit; a plan scope target |
| `ProtectionPlan` (`protectionplans`) | `tplan` | yes | `features.protectionPlans.enabled` | Policy templates bound to a scope and a time window |
| `TelarkConfig` (`telarkconfigs`) | `tcfg` | yes | always | Cluster settings; singleton named `default` |
| `Category` (`categories`) | `tcat` | no | always | Classification items; one object named `categories` |
| `User` (`users`) | `tuser` | no | always | A user in the role model |
| `Group` (`groups`) | `tgroup` | no | `features.rbac.enabled` | An access group |
| `AccessRole` (`accessroles`) | `trole` | no | always | Granted scopes and denials, at a level |
| `Passkey` (`passkeys`) | `tpk` | no | `features.rbac.enabled` | A WebAuthn credential (category `telark-auth`) |
| `Session` (`sessions`) | `tsess` | no | always | An authenticated session (`telark-auth`) |
| `AuthRequest` (`authrequests`) | `tauth` | yes | `features.rbac.enabled` | A bootstrap enrollment request from `telark auth enroll` or `reset` (`telark-auth`) |

## Identity

`metadata.name` is the identity; the exporter's REST view adds it as `id` on reads and strips `id` on writes. References hold names (`roleRefs`, `groupRefs`, `userRefs`, `participantRefs`, `scope.applicationRefs`); `categoryRef`, `environmentRef` and `tagRefs` name items (`cat-…`) of the `categories` object.

## Spec and status

- **`Application`**: spec `name`, `displayName`, `description`, `managed`. Status holds the discovered resources, health, metrics, snapshots, rollbacks, history and condition `Published` (`Pending`, `Created` or `Failed`).
- **`ProtectionPlan`**: spec `scope` (`type`, `namespaces` or `applicationRefs`, `exclusions` by kind or, for applications, named resource), `policies`, `mode` (`audit` | `enforce`), `timeMode` (`permanent` | `time_range` | `repeating`, which requires `repeat`: `days`, `startTime`, `endTime`, `timeZone`), `approvalMode` (`automatic` default, `required`; Production requires it), `environmentRef`, `kindRef`, up to 20 `tagRefs` and descriptive fields. Status: `phase` (`draft`, `pending_approval`, `scheduled`, `active`, `terminated`, `canceled`, `failed`), `reason`, conditions `Ready`, `Approved`, `PoliciesHealthy`, rendered policies, health, timestamps and, written only by discovery, `approval` (with up to 20 history events) and `window` (a repeating plan's current or next window).
- **`TelarkConfig`**: spec `excludedNamespaces`, `ai` (`enabled`, `model` default `granite4:350m-h`, `autoAnalyze`), `snapshots`, `images` (`registrySecret` reference for the registry reader; `scanning`: `enabled` on, `rescanIntervalHours` 1–168 default 24, `skipRegistries`), and, written only by auth for the bootstrap admin, `oidc` (`enabled`, `googleClientID`, `egressAllowed`), `selfRegistration` (off) and `authAlerts.notifyAdmins` (on). Status, written only by the exporter and hidden from the REST view: `cluster.version` and `bootstrap`: the pinned account (`userID`, `email`, `pinnedAt`), the trusted passkey anchor (`passkeys` with `credentialId`, `publicKey`, `addedAt`, `addedBy`, `backupEligible`), a `generation` raised by each freeze, recovery and reset, the last `freeze`, and the newest 20 `requests` (kind `recover` | `replace`, state, reason, requester, timestamps), updated by compare-and-swap.
- **`Category`**: `categories[]` with `id`, `name`, `scope` (`groups`, `roles`, `plan-environments`, `plan-tags`, `plan-kinds`), `type`.
- **`User`**: `username`, `fullname`, `email`, `roleRefs`, `groupRefs`, `bootstrap`, `identities`, `avatar`, `settings` (`timezone`, `region`, `theme`, `imagesView`), and lifecycle in `spec.status` (`phase` `active` | `inactive` | `suspended`, `lastLoginAt`, and the auth-written `invite` and `inviteAcceptedAt` of enrollment links). With RBAC off, the exporter seeds one `User` named `admin` (built-in Admin on `ALL`, no `bootstrap` marker).
- **`Group`**: `userRefs`, `roleRefs`, `categoryRef`. **`AccessRole`**: `version`, `priority`, `categoryRef`, `scopesAndPermissions`, `protection`, `validity`, lifecycle in `spec.status`.
- **`Passkey`**: `userId`, `credentialId` (≤ 2 048 characters), `publicKey` (≤ 4 096), device fields, `backupEligible`, `backupState`.
- **`Session`**: `userId`, timestamps, `ipAddress`, `deviceMetadata`, and `proof` (≤ 8 192, the bootstrap account's sign-in assertion, [verified](security/README.md#sessions) on use). Named `session-<sha256(token)>`; the token is never stored.
- **`AuthRequest`**: immutable spec `email`, `requestedBy`, `recipientKey` (one-time X25519 key) and `reset` (admitted only from a caller allowed `authrequests/reset`). Status, written only by the exporter: `phase` ([phases](CONFIGURATION.md#authrequest-objects)), `reason`, `requestId`, `approvalUrl`, `completesAt`, `sealedLink` (NaCl anonymous box to `recipientKey`), `linkExpiresAt`, `resetAt`.

The schemas cap typed fields with the exporter's own limits ([Input validation](security/README.md#input-validation)). Writers send status to `/status`; the REST view flattens `.status` into the object. A new CRD or subresource also goes into the exporter's Role (`charts/telark/templates/rbac/exporter.yaml`), or the exporter gets 403.

## OIDC trust anchor

With `features.rbac.enabled`, the optional Google JWK set lives in the Secret `telark-oidc-trust-secret` (key `googleJwkJson`), not `TelarkConfig`: the exporter writes it, auth reads it as a file, and `GET /api/v1/config` merges it into `oidc.googleJwkJson`. For [cluster-less renders](CONFIGURATION.md#gitops-cluster-less-renders), set `features.rbac.oidc.existingSecret`.

## Labels and finalizers

- Plan policies carry `telark.io/protection-plan=<plan id>`, `telark.io/template-id`, `app.kubernetes.io/managed-by=telark` and the annotations `telark.io/plan-name`, `telark.io/created-by`, `telark.io/render-hash`.
- Users, groups and roles carry `telark.io/user-cleanup`, `group-cleanup` and `role-cleanup` finalizers, cleared by auth.

## Ownership

The exporter owns every `telark.io` resource, the OIDC trust Secret (RBAC on) and the admin credential Secrets (RBAC off); discovery also patches `applications/status`. The [CRD write guard](CONFIGURATION.md#crd-write-guard) keeps direct writes to those accounts. People create only `AuthRequest`s, which the policy `telark-auth-request` ties to the creator's username; the exporter alone updates them and deletes them after 30 days.

## Schema changes across releases

Stored objects outlive releases and rollbacks:

- **New fields are optional.** Fixed values get a CRD `default:`, which code also assumes when missing. Defaults apply only inside an existing parent, so a new object field needs `default: {}`.
- **Expand, then contract.** Release N stops writing a field and migrates its data; N+1 drops it. One release back always works.
- **Clients send only changed fields.** Bodies decode strictly, so an unknown stored field gets the request refused.

### Migrations

The exporter runs no data migrations yet. The first change whose data a `default:` can't fill brings its own idempotent startup step, and the [upgrade notes](UPGRADE.md#upgrade-notes) list it with each minor version's schema changes.

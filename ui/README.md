# Telark dashboard UI

The web dashboard of [Telark](https://github.com/telark/telark), a protection gate for Kubernetes applications. Services, chart, CRDs and product docs live in the rest of the repository ([docs.telark.io](https://docs.telark.io)); to run Telark, see [getting started](https://github.com/telark/telark/blob/main/docs/getting-started.md).

## What is in the dashboard

- **Applications**: discovered apps and workloads, their plans, change history, rollback, Insights.
- **Protection plans** (only with `features.protectionPlans.enabled`): create, schedule, approve, cancel, reactivate; health, admission decisions, reports (download, delete, keep on plan deletion); weekly windows; kinds, environments, tags.
- **Insights**: live incident cards and setup recommendations.
- **Administration**: members, groups, access roles, categories.
- **Settings**: profile, appearance, security, authentication (Google SSO, self-registration, bootstrap auth requests), AI runtime, discovery scope, storage.
- **Single admin** (RBAC off): a password form on the login page and a password change in Settings > Profile. The access screens show only with `features.rbac.enabled`; the UI reads both features from `capabilities` in `GET auth/config`.
- **Auth request approval**: `/auth/request#request=<id>`, printed by `telark auth enroll`; the bootstrap account approves or denies with a passkey, without signing in.

Every action is permission-gated (deny rules included), and the backend enforces the same checks. Stack: React 19, TypeScript 7, Vite 8, Redux Toolkit, Ant Design 6.

## How it talks to Telark

It calls four services over HTTP, never Kubernetes or Valkey:

| Service | Port | Used for |
|---|--:|---|
| `auth` | `8006` | Passkey and Google sign-in, sessions, permissions |
| `discovery` | `8004` | Applications, workloads, plan actions, Insights reads |
| `exporter` | `8002` | Resources, snapshots, rollback history, notifications, categories, reports |
| `analyzer` | `8007` | Analysis, live Insights events, AI runtime, models |

Discovery events reach the exporter's notifications through Valkey. A cluster build calls `/api/<service>/api/v1/...` on its own origin through the bundled nginx; development calls `http://localhost:<port>` (`src/constants/rest/urls.ts`).

## Develop

Needs Node.js 26 and a Telark install whose services allow the `http://localhost:3000` origin ([CORS](https://github.com/telark/telark/blob/main/docs/CONFIGURATION.md#cors)):

```sh
kubectl port-forward -n telark svc/telark-exporter-service 8002:8080 &
kubectl port-forward -n telark svc/telark-discovery-service 8004:8080 &
kubectl port-forward -n telark svc/telark-auth-service 8006:8080 &
kubectl port-forward -n telark svc/telark-analyzer-service 8007:8080 &
cd ui && npm install && npm run dev   # http://localhost:3000
```

Use `localhost`, not `127.0.0.1`: the session is an HttpOnly, `Secure` cookie for `localhost`, which Chrome, Edge and Firefox accept over http (Safari needs https). Cookies ignore ports: every `localhost` server receives it while you are signed in.

Scripts (`npm run <name>`): `build`, `build:cluster` (Docker image), `build:analyze` (bundle report), `serve` (preview), `lint:f`, `format`, `test`, `test:watch`, `test:coverage` (enforces the floor), `check:duplication` (fails above 0.5%), `check-all` (type-check, lint), `check-all-and-build` (all checks plus build: the CI gate).

Lint enforces no `console.*` outside `src/logging/**`, constants in `constants/` folders, and colors only from `DEFAULT_COLORS`; add no `any`. Full rules: [AGENTS.md](./AGENTS.md).

## Build and release

The `ui` job of [`ci.yaml`](../.github/workflows/ci.yaml) runs once per `ui/` state on pull requests and `main` pushes: `npm ci --ignore-scripts` and `check-all-and-build` via [`ui-gate`](../.github/actions/ui-gate/action.yaml), then a Codecov upload.

- [`build-images.yaml`](../.github/workflows/build-images.yaml), with `ui` ticked, runs `ui-gate`, bumps the [`package.json`](./package.json) version (the UI's only version record, copied to the chart's `services.ui.version`, no git tag), then builds, cosign-signs and pushes the [`Dockerfile`](./Dockerfile) image.
- [`release-charts.yaml`](../.github/workflows/release-charts.yaml) publishes the signed `telark` and `telark-crds` charts to `oci://ghcr.io/telark/charts`.
- Manual test releases: [`docs/PUBLISHING.md`](../docs/PUBLISHING.md).

## Security

`nginx/nginx.conf` sets CSP, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy` and `Permissions-Policy`, strips browser-supplied service identity headers, and returns `404` for `/api/<service>/api/v1/internal/...`. nginx serves plain HTTP on `8080`: set HSTS where TLS terminates.

## Contributing

Follow the [contribution guide](../CONTRIBUTING.md#branches-commits-and-pull-requests); open an issue first for anything beyond a small fix. Before a pull request:

- [ ] `npm run check-all-and-build` passes
- [ ] Visible changes include before and after screenshots
- [ ] Tested against the relevant backend services
- [ ] No new `any`, `console.*` or inline literals that belong in `constants/`

Report vulnerabilities privately per the [security policy](../SECURITY.md). Licensed under [Apache 2.0](./LICENSE.md); third-party software keeps its own license ([`THIRD-PARTY-NOTICES.md`](./THIRD-PARTY-NOTICES.md)).

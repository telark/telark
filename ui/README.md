# Telark dashboard UI

The web dashboard of [Telark](https://github.com/telark/telark), a protection gate for your Kubernetes applications. It is where operators see their applications, run protection plans, read Insights, and manage access.

This folder (`ui/` in [telark/telark](https://github.com/telark/telark)) holds the dashboard SPA. The services it calls, the Helm chart, the CRDs and the product docs live in the rest of the repository, and the docs are published at [docs.telark.io](https://docs.telark.io). To run Telark, follow the [getting started guide](https://github.com/telark/telark/blob/main/docs/getting-started.md).

## What is in the dashboard

| Area | What operators do there |
|---|---|
| Applications | Browse discovered applications and their workloads, the plans that cover them, change history and rollback, and Insights for each app |
| Protection plans | Create, schedule, approve, cancel, and reactivate plans; see health, admission decisions, and reports (download or delete any report, and keep a plan's reports when deleting it); run them in repeating weekly windows; organize kinds, environments and tags |
| Insights | Incident cards and setup recommendations, updated live |
| Administration | Members, groups, access roles, and the categories that organize groups, roles and plans |
| Settings | Profile, appearance, security, authentication (Google SSO, self-registration and the bootstrap account's auth requests), Insights and the local AI runtime, discovery scope, and snapshot and report storage |
| Auth request approval | `/auth/request#request=<id>`, the link `telark auth enroll` prints: the bootstrap account approves or denies a request with a passkey, without signing in |

Every action is gated by the signed-in user's permissions, including deny rules. The backend enforces the same checks.

**Stack:** React 19, TypeScript 7, Vite 8, Redux Toolkit, Ant Design 6.

## How it talks to Telark

The dashboard never talks to Kubernetes or Valkey directly. It calls four Telark services over HTTP:

| Service | Local port | Used for |
|---|--:|---|
| `auth` | `8006` | Passkey and Google sign-in, sessions, and permissions |
| `discovery` | `8004` | Applications, workloads, protection-plan actions, and Insights reads |
| `exporter` | `8002` | Stored resources, snapshots, rollback history, notifications, categories, and reports |
| `analyzer` | `8007` | Analysis, live Insights events, AI runtime status, and model installation |

```mermaid
flowchart LR

  Browser(["Operator's browser"]) -->|loads SPA| UI["dashboard UI<br/>(ui/)"]

  UI -->|passkey / Google OIDC login,<br/>sessions, roles| AUTH(auth)

  UI -->|apps, workloads,<br/>protection plans| DISC(discovery)

  UI -->|snapshots, rollback history,<br/>notifications feed| EXP(exporter)

  UI -->|analyze, live events,<br/>runtime| ANL(analyzer)

  DISC -.->|publish events| VK[(Valkey)] -.-> NTF(notifier) -.->|persist CR| EXP

  classDef svc fill:#eef2ff,stroke:#6366f1,color:#312e81;
  classDef peer fill:#f1f5f9,stroke:#94a3b8,color:#334155;

  class AUTH,DISC,EXP,ANL,NTF svc;
  class Browser,UI peer;
```

A cluster build (`vite build --mode cluster`) calls `/api/<service>/api/v1/...` on its own origin, and the bundled nginx proxies those paths to the services. In development, the app calls `http://localhost:<port>` directly. Service URLs are set in `src/constants/rest/urls.ts`.

## Develop

You need Node.js 26 and a Telark install whose API services allow the `http://localhost:3000` origin ([CORS](https://github.com/telark/telark/blob/main/docs/CONFIGURATION.md#cors)). Forward the services to the ports above:

```sh
kubectl port-forward -n telark svc/telark-exporter-service 8002:8080 &
kubectl port-forward -n telark svc/telark-discovery-service 8004:8080 &
kubectl port-forward -n telark svc/telark-auth-service 8006:8080 &
kubectl port-forward -n telark svc/telark-analyzer-service 8007:8080 &
```

Then, in `ui/`:

```sh
npm install
npm run dev          # http://localhost:3000
```

Open the dashboard at `http://localhost:3000`, not `127.0.0.1`: the session is an HttpOnly cookie that auth sets for `localhost`, and the services allow only that origin. The cookie is `Secure`, which Chrome, Edge and Firefox accept on `http://localhost`; Safari drops it there, so use one of those browsers or serve the dashboard over https. Cookies aren't scoped to a port: while you are signed in, every server you run on `localhost`, on any port, receives the session cookie, not just the dashboard and the forwarded services.

| Script                        | Purpose                                       |
| ----------------------------- | --------------------------------------------- |
| `npm run build`               | Production build                              |
| `npm run build:cluster`       | In-cluster build used by the Docker image     |
| `npm run build:analyze`       | Build with a bundle-size report               |
| `npm run serve`               | Preview a build                               |
| `npm run lint:f`              | Autofix lint issues                           |
| `npm run format`              | Format the codebase                           |
| `npm test`                    | Run the tests once                            |
| `npm run test:watch`          | Run the tests in watch mode                   |
| `npm run test:coverage`       | Run the tests and enforce the coverage floor  |
| `npm run check:duplication`   | Fail above 0.5% duplicated lines              |
| `npm run check-all`           | Type-check and lint                           |
| `npm run check-all-and-build` | Full validation used by CI and the UI build pipeline |

### Code conventions

`eslint.config.mjs` enforces these. The full rules are in [`AGENTS.md`](./AGENTS.md).

* No `console.*` outside `src/logging/**`. Use the project logger.
* Constants belong in `src/constants/**` or a feature's `constants/` folder, not inline.
* Colors come only from `DEFAULT_COLORS` in `src/constants/shared/colors.ts`. Color literals elsewhere fail lint.
* No new `any` types.

## Build and release

The `ui` job of [`ci.yaml`](../.github/workflows/ci.yaml) runs on pull requests that change `ui/` and on pushes to `main`, once per state of `ui/` (a run whose `ui/` already passed skips it): `npm ci --ignore-scripts` and `npm run check-all-and-build`, through the shared [`ui-gate`](../.github/actions/ui-gate/action.yaml) action, then it uploads the coverage to Codecov. Images and Helm charts are built and released by the repository's workflows:

* [`build-images.yaml`](../.github/workflows/build-images.yaml) ("Build · Release Images"), with `ui` ticked, runs the same `ui-gate` action on a selected branch (default `main`). It then bumps the version in [`package.json`](./package.json), the UI's one version record (copied to the chart's `services.ui.version`; no git tag), builds the image from this folder's [`Dockerfile`](./Dockerfile) (Node 26 build stage, nginx serving stage), signs it with cosign and pushes it.
* [`release-charts.yaml`](../.github/workflows/release-charts.yaml) ("Release · Publish Charts") packages, signs and pushes the `telark` and `telark-crds` charts to `oci://ghcr.io/telark/charts`, with release notes that list the dashboard's commits beside the rest.
* [`docs/PUBLISHING.md`](../docs/PUBLISHING.md) covers manual publishing for testing a chart or image release.

## Security

The production image's `nginx/nginx.conf` sets browser security headers (`Content-Security-Policy`, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`). It also strips browser-supplied service identity headers before proxying, and returns `404` for `/api/<service>/api/v1/internal/...` so internal service routes are not reachable from the browser.

nginx serves plain HTTP on port `8080`, so `Strict-Transport-Security` is not set here. Add HSTS where TLS terminates, such as the ingress or load balancer.

## Contributing

Contributions follow the [Telark contribution guide](../CONTRIBUTING.md#branches-commits-and-pull-requests): branch names, Conventional Commits, and pull requests against `main`. Dashboard code, copy, the nginx config and the Dockerfile change in `ui/`, and services, APIs, charts, CRDs and product docs in the rest of the repository.

CI runs the same gate on every pull request that changes `ui/`. Before opening one, check that:

* [ ] `npm run check-all-and-build` passes (it runs `check-all` first)
* [ ] A visible change comes with before and after screenshots
* [ ] You exercised the change against the relevant backend services
* [ ] No new `any` types, `console.*` statements, or inline literals that belong in `constants/`

Open or pick an issue first for anything bigger than a small fix. Report vulnerabilities privately as described in the [security policy](../SECURITY.md).

The dashboard is open source under the [Apache License 2.0](./LICENSE.md), like the rest of Telark. Third-party software in the dashboard and its image stays under its own license: see [`THIRD-PARTY-NOTICES.md`](./THIRD-PARTY-NOTICES.md).

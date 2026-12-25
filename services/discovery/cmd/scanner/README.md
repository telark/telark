# scanner service

The scanner checks the images that run in the cluster for known vulnerabilities with [Trivy](https://trivy.dev). It pulls each version once, keeps its SBOM, and matches it again when Trivy's database changes. Optional, off by default. Operator settings: [IMAGES.md](../../../../docs/IMAGES.md#image-vulnerability-scanning).

It parses images anyone can publish, so it runs alone: no Kubernetes token, no stored credential, one replica, and a NetworkPolicy that admits only discovery and the registry reader. Keep it so.

## Responsibilities

1. Take one job at a time from `images:scan`, and drop one whose version discovery's inventory doesn't hold.
2. Write the version's SBOM, pulling anonymously first and with a [pull token](#pull-tokens) when refused.
3. Match the SBOM. Findings go to the volume, the summary to Valkey.
4. Every `rescanIntervalHours`, update the databases and match every SBOM again if they changed.

Trivy runs as a child process with an allowlisted environment, so it never sees the Valkey password or the signing key. An image that twice ends the container (out of memory) is recorded as `too_large`, so it can't loop.

## Dependencies

- **Shared packages:** `data`, `rest`, `x-ware`.
- **Peers:** discovery (queues jobs, reads results) and the registry reader (pull tokens).

## Configuration

The `SCANNER_*` limits and database mirrors: [chart README](../../../../charts/telark/README.md#servicesscannerenv). The chart also sets `TELARK_SCANNER_SIGNING_KEY` and `REDIS_*`.

## Contract

Types: [`internal/api/images/scan.go`](../../../../internal/api/images/scan.go). Client: `internal/api/clients/scanner`.

### Valkey

| Key | Writer | Holds |
|---|---|---|
| `images:scan` (stream, group `scanner`) | discovery, scanner | jobs: `repository`, `digest` |
| `images:vuln` (hash by digest) | scanner | summaries. No field means pending |
| `images:scanmeta` (hash) | scanner | engine and database state |
| `images:scanconf` (string) | discovery | `spec.images.scanning`. A missing key means enabled, every 24 hours |

A version is `scanned`, `failed` (with a `reason`) or `unsupported` (no package list, so no findings, never 0). `enabled: false` pauses the scanner and keeps the queue. `skipRegistries` is applied by whoever queues a job, not here. Data of a version that left the inventory is deleted at the next refresh.

### Routes

Under `/api/v1/`. Every route but the probes needs `X-Scanner-Signature` (`authz.SignRequest`), which covers the method, path, query, body, time and a nonce, so a call can't be altered or replayed.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `scans/{digest}/findings` | Findings, worst first (`offset`, `limit`, `severity`) |
| `GET` | `scans/diff` | Introduced, resolved and unchanged between versions `a` and `b` |
| `POST` | `scans` | Queue one version again |
| `GET` | `pulls` | Repositories waiting for a token |
| `POST` | `pulls` | Hand over a token. An empty one means none |
| `GET` | `status/live`, `status/ready` | Probes |

### Pull tokens

The registry reader polls `GET pulls`, has the registry issue a pull-only token for that repository, and posts it back. The scanner never calls the reader.

- The token stays in memory and reaches only the Trivy run that needs it.
- ghcr.io answers the login itself as its token, so there the scanner receives the credential ([why it matters](../../../../docs/security/README.md#registry-credentials)).
- A registry without a token service gives none, so its private images fail with `authentication`.

## Build & run

```sh
docker build -f services/discovery/Dockerfile .   # from the repository root
go test -race ./services/discovery/internal/tests/scanner/...   # a fake Trivy, no network
```

Before a Trivy bump, check the release's cosign signature and advisories (`0.69.4` was compromised). Then change the digest in the `Dockerfile`, `TrivyName` in `internal/scanner/constants`, `THIRD-PARTY-NOTICES.md`, and check the error texts in `internal/scanner/engine/failure.go` that tell failures apart.

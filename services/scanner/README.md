# scanner service

The scanner checks the images that run in the cluster for known vulnerabilities. It takes jobs from a Valkey stream,
pulls each image version once with [Trivy](https://trivy.dev), keeps its SBOM on its volume, and matches the SBOM again
whenever Trivy's database changes, without another pull. It is optional and off by default (`services.scanner.enabled`):
what an operator sets is in [CONFIGURATION.md](../../docs/CONFIGURATION.md#image-vulnerability-scanning).

It parses images anyone can publish, so it runs alone: no Kubernetes token, no credential, one replica, and a
NetworkPolicy that lets only discovery and the registry reader in.

## How a scan runs

1. The worker reads one job at a time from `images:scan` and drops one whose version discovery's inventory doesn't hold.
2. Trivy writes the version's SBOM by digest (`trivy image --format cyclonedx`), anonymously first. A refused or
   rate-limited pull waits up to 45 seconds for a token from the registry reader ([Pull tokens](#pull-tokens)) and runs again.
   An SBOM already on the volume skips this step.
3. Trivy matches the SBOM with its database (`trivy sbom`). The findings go to the volume, the summary to `images:vuln`.
4. Once per `rescanIntervalHours` the scanner updates the databases and, when they changed, matches every SBOM again.
   Queued jobs go first. A failed version is pulled again at each refresh, except one that is too large.

A finding that a later database brings to a version already scanned counts in `findings.new`, with `newAt`.

Trivy is its release binary, pinned by digest in the `Dockerfile`, run as a child process with a timeout and an
allowlisted environment that holds neither the Valkey password nor the signing key. A scan that ends the container twice
(out of memory) is recorded as `too_large`, from the attempt counter on the volume. The scanner reads the image of its
own node's architecture.

## Contract

Types are in [`internal/data/images/scan.go`](../../internal/data/images/scan.go). The client the registry reader uses,
and discovery will, is `internal/rest/clients/scanner`.

### Valkey

| Key | Writer | Holds |
|---|---|---|
| `images:scan` (stream, group `scanner`, about 5,000 entries) | discovery, scanner | one job per entry: `repository` (full name, `docker.io/library/nginx`) and `digest` (`sha256:…`). A finished job is acknowledged and deleted |
| `images:vuln` (hash, a field per digest) | scanner | the version's summary, as JSON. No field means pending |
| `images:scanmeta` (hash) | scanner | `engine`, `dbState` (`ok` or a reason), `dbUpdatedAt`, `dbCheckedAt` (Unix seconds), `versions` |
| `images:scanconf` (string) | discovery | `TelarkConfig` `spec.images.scanning` as JSON. A missing key means enabled, every 24 hours |

```json
{
  "repository": "docker.io/library/nginx", "state": "scanned", "os": "debian 12.11", "osEndOfLife": true,
  "firstScannedAt": 1797232227, "scannedAt": 1797318627, "dbUpdatedAt": 1797310000,
  "findings": {
    "total": 3, "counts": {"critical": 0, "high": 2, "medium": 1, "low": 0, "unknown": 0},
    "fixable": {"critical": 0, "high": 1, "medium": 0, "low": 0, "unknown": 0},
    "new": {"critical": 0, "high": 1, "medium": 0, "low": 0, "unknown": 0}, "newAt": 1797318627
  }
}
```

| State | Means |
|---|---|
| `scanned` | `findings` is there; a total of 0 is a clean image |
| `failed` | `reason` says why: `authentication`, `not_found`, `unreachable`, `too_large`, `timeout`, `platform`, `database` or `error` |
| `unsupported` | no OS and no package list Trivy knows; `findings` is absent, never 0 |

`enabled: false` in `images:scanconf` pauses the scanner: jobs wait and the databases stay as they are. The writer of
`images:scan` applies `skipRegistries`; the scanner doesn't. Once discovery finished a pass (`images:meta` `complete`), a
refresh deletes the SBOM, findings and summary of every version the inventory no longer holds.

### Routes

All under `/api/v1/` on port 8080, in the usual envelope (`data`). Every route but the probes needs
`X-Scanner-Signature`, which `authz.SignRequest` (`internal/x-ware/authz`) makes from `TELARK_SCANNER_SIGNING_KEY`, the
method, the path with its query, the body and the time. It is good for 2 minutes, and anything else answers 401.

| Route | Answers |
|---|---|
| `GET scans/{digest}/findings?offset=&limit=&severity=` | `digest`, `summary`, `total`, `offset` and `items`, the worst first. `limit` is 100 unless set, at most 500. `severity` is one of `CRITICAL`, `HIGH`, `MEDIUM`, `LOW`, `UNKNOWN`. 404 when the version has no findings file |
| `GET scans/diff?a=<digest>&b=<digest>` | `a`, `b`, and the groups `introduced` (in b, not in a), `resolved` (in a, not in b) and `unchanged`, each with `total`, `counts`, `fixable` and at most 500 `items`. 404 unless both are scanned |
| `POST scans` with `repository`, `digest` | 202 once queued, 404 when the inventory doesn't hold the version, 409 while scanning is paused |
| `GET pulls` | `repositories` a waiting scan needs a token for |
| `POST pulls` with `repository`, `token` | 200, or 409 when no scan waits for that repository. An empty token says there is none |
| `GET status/live`, `GET status/ready` | the probes; ready once Valkey answers |

A finding holds `id`, `package`, `version`, `fixedVersion`, `severity`, `severitySource`, `score`, `status`,
`title`, `url`, `type`, `firstSeenAt` and, for an application's dependency, the file it was found in (`target`).
`score` is the CVSS base score of the source that rated the severity, else NVD's, else the highest one, and is absent
when nobody scored it.

### Pull tokens

The scanner holds no registry credential. The registry reader asks `GET pulls` every 5 seconds, has the registry mint its
own short-lived token for `repository:<name>:pull`, with the same checks as its own reads, and posts it back. The token
stays in memory and reaches only the Trivy run that pulls that image. The reader listens to nobody, so it stays
unreachable from the scanner. A registry without a token service (Basic only) gives no token, and its private images fail
with `authentication`.

## Configuration

`REDIS_*` as in the other services, `TELARK_SCANNER_SIGNING_KEY`, and the `SCANNER_*` variables of the
[chart README](../../charts/telark/README.md#servicesscannerenv).

## Build and test

```sh
docker build -f services/scanner/Dockerfile .                 # from the repository root
go test -race ./services/scanner/...                          # a fake Trivy, no network
```

Trivy's project was compromised in March 2026, through its release `0.69.4` and its action's moved tags. A bump takes a
release that has been public for weeks, checks its cosign signature and its advisories, pins the index digest in the
`Dockerfile`, and changes `TrivyName` in `internal/constants`, `THIRD-PARTY-NOTICES.md` and the error texts in
`internal/engine/constants.go` that tell failures apart.

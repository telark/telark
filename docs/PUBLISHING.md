# Publishing the Helm charts and the CLI

`telark` and `telark-crds` ship as public OCI charts at `oci://ghcr.io/telark/charts`, the `telark` CLI with the app chart ([The CLI](#the-cli)). Run the [upgrade test](#upgrade-test) before each release.

1. **Images:** *Build · Release Images* (`build-images.yaml`) builds each ticked image from one `branch` with one `build_type`, one at a time after every gate passes, and commits its version bump (`services.<name>.version`; `ui/package.json`, copied to `services.ui.version`), tagging nothing. Run it from the release branch: a manual workflow appears only once it is on `main`.
2. **Charts:** run *Release · Publish Charts* ([`release-charts.yaml`](../.github/workflows/release-charts.yaml)) with `chart` (`both`, `telark`, `telark-crds`), `bump` (`patch`, `minor`, `major`) and `release_type` (`auto`: pre-release for a suffix such as `-rc.1`), leaving `Chart.yaml` versions alone. It bumps, packages, pushes, **cosign-signs** telark-crds and commits, failing before any push if a version is already in the registry.
3. **Manual:** the steps below.

- The run tags telark `v<version>`, drafts the release and starts a run on the tag, which pushes and signs telark, builds the CLI and publishes the release. Rerun a failed tag run: `gh workflow run release-charts.yaml --ref v<version> -f chart=telark` (plus the first run's `release_type` unless `auto`).
- Bump runs queue one at a time (a third cancels the one waiting). Only they create `v*` tags; a tag run fails when its tag differs from telark's version. The signature names the tag (`…/release-charts.yaml@refs/tags/v<version>`), the only one `telark install` and `telark upgrade` accept.
- `chart=both` gives telark-crds telark's `appVersion` and moves telark's `telark-crds` dependency and `Chart.lock` to it.
- [`cliff.toml`](../cliff.toml) builds the notes and the new `CHANGELOG.md` section. Entries link their pull request, so open it first. [`.cliffignore`](../.cliffignore) drops imported histories.

## Prerequisites

`helm` ≥ 3.8, `cosign`, `oras`, and a classic GitHub PAT with `write:packages` and `read:packages` as `CR_PAT`.

## 1. Log in to the registry

```sh
echo "$CR_PAT" | helm registry login ghcr.io -u <your-gh-user> --password-stdin
echo "$CR_PAT" | cosign login ghcr.io -u <your-gh-user> --password-stdin
```

## 2. Package + push

```sh
make publish-charts   # make deps, package both charts, push to $REGISTRY, cosign-sign each
```

Signing is keyless (your OIDC identity, browser login), hence the cosign login. For a key, see step 5.

## 3. Verify the publish

```sh
helm show chart oci://ghcr.io/telark/charts/telark --version <version>
helm pull       oci://ghcr.io/telark/charts/telark --version <version>
helm template t oci://ghcr.io/telark/charts/telark --version <version> \
  --set app.auth.bootstrap.admin=test@example.com
```

## 4. Deploy from the registry

Install as in [INSTALL.md](INSTALL.md) with `--version <version>` and `oci://ghcr.io/telark/charts/telark`. The chart bundles the CRDs, and the exporter's volume uses the default StorageClass ([Exporter storage](CONFIGURATION.md#exporter-storage)).

## 5. Sign with cosign

To sign a manual push with a key (CI signs keyless):

```sh
cosign generate-key-pair
DIGEST=sha256:...                       # from the `helm push` output
cosign sign   --key cosign.key ghcr.io/telark/charts/telark@$DIGEST
cosign verify --key cosign.pub ghcr.io/telark/charts/telark@$DIGEST
```

Verify a CI signature (telark: the tag run, telark-crds: the release-branch run):

```sh
cosign verify ghcr.io/telark/charts/telark@$DIGEST \
  --certificate-identity "https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
cosign verify ghcr.io/telark/charts/telark-crds@$DIGEST \
  --certificate-identity-regexp '^https://github\.com/telark/telark/\.github/workflows/release-charts\.yaml@refs/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## 6. Register on ArtifactHub

Each OCI chart is its own repository with its own ID. Add `oci://ghcr.io/telark/charts/telark` (**Control Panel → Repositories → Add**, **Helm charts**), copy the new ID into `repositoryID` in [`charts/artifacthub-repo.yml`](../charts/artifacthub-repo.yml), then push the file:

```sh
oras push ghcr.io/telark/charts/telark:artifacthub.io \
  --config /dev/null:application/vnd.cncf.artifacthub.config.v1+yaml \
  charts/artifacthub-repo.yml:application/vnd.cncf.artifacthub.repository-metadata.layer.v1.yaml
```

`telark-crds` is optional: repeat with its own ID, pushed to `ghcr.io/telark/charts/telark-crds:artifacthub.io`.

## Upgrade test

Proves stored data still reads and saves after the upgrade, a rollback and a second upgrade. Run it from the release branch, after the images are built and before the charts are published, on a test cluster where you are cluster-admin (kind works). The [upgrade notes](UPGRADE.md#upgrade-notes) list the migration steps to expect.

1. Install the previous release with sample data:

   ```sh
   helm install telark oci://ghcr.io/telark/charts/telark --version <previous version> -n telark --create-namespace \
     --set app.auth.bootstrap.admin=test@example.com --wait --timeout 15m
   kubectl create namespace upgrade-demo
   kubectl create deployment web -n upgrade-demo --image=nginx   # discovery turns it into an application
   ```

   Sign in ([First admin](INSTALL.md#2-first-admin)), create one each of a user, group, role, category, a started protection plan on `upgrade-demo` and a settings change, then list what is stored:

   ```sh
   kubectl get telark,telark-auth -n telark -o custom-columns=KIND:.kind,NAME:.metadata.name --no-headers | sort > before.txt
   ```

2. Upgrade to the branch, replacing the registry copy of `telark-crds` with the branch's:

   ```sh
   helm dependency build charts/telark
   helm package charts/telark-crds --destination charts/telark/charts
   helm upgrade telark charts/telark -n telark --set app.auth.bootstrap.admin=test@example.com --wait --timeout 15m
   ```

3. Check that every object reads and saves:

   ```sh
   kubectl logs -n telark deploy/telark-exporter-service | grep 'migration step'
   kubectl get telark,telark-auth -n telark -o custom-columns=KIND:.kind,NAME:.metadata.name --no-headers | sort | diff before.txt -
   kubectl get telark,telark-auth -n telark -o json |
     kubectl replace --dry-run=server --as=system:serviceaccount:telark:telark-exporter-service-sa -f - > /dev/null &&
     echo every object saves
   ```

   Expect: the log shows each upgrade-notes step, then the current one; the diff is empty but for sessions; the dry run passes (`Conflict`: rerun); every dashboard page lists its objects, and one of each kind edits and saves.

4. Roll back one release, run any rollback step from the upgrade notes, then repeat step 3:

   ```sh
   helm rollback telark -n telark
   kubectl rollout status deploy/telark-exporter-service -n telark --timeout=5m
   ```

   After a migration step, the previous exporter logs `lowered the record to step <n>` and starts.

5. After a migration step, repeat step 2's `helm upgrade` and step 3: the log names the release's steps again.

## The CLI

The tag run's `cli` job calls the reusable `release-cli.yaml`, which builds `./cmd/telark` with [GoReleaser](https://goreleaser.com) and attaches `telark_<version>_<os>_<arch>.tar.gz` (`.zip` on windows) to the draft release. [`.goreleaser.yaml`](../.goreleaser.yaml) defines the targets (linux, darwin, windows on amd64 and arm64), the reproducible build (`CGO_ENABLED=0`, `-trimpath`, stamped version, commit and date), the bundled `LICENSE.md`, `THIRD-PARTY-NOTICES.md` and `licenses/go-modules.txt`, `checksums.txt`, the SPDX SBOMs (syft) and the cask `Casks/telark.rb` for [`telark/homebrew-tap`](https://github.com/telark/homebrew-tap) (skipped for a suffix such as `-rc.1`; its post-install step clears macOS's quarantine flag until the binary is notarized). `release-cli.yaml` adds a [build provenance](#build-provenance) attestation per archive, then the `publish-cli` job signs `checksums.txt` keyless (bundle `checksums.txt.sigstore.json`, identity `release-charts.yaml` on the tag) and publishes the release. Users verify as in [Verifying downloads](CLI.md#verifying-downloads).

If the job fails, the chart is published and the release stays a draft: rerun the failed job (a new tag run stops at the chart). The cask is written before the attestation and publish steps, so after a failure there the tap names a release nobody can download yet: rerun soon. CI runs `goreleaser release --snapshot --clean --skip=sbom` (v2.20.3) on each pull request; run it locally to check `.goreleaser.yaml`.

## Corresponding source images

The analyzer and ui images contain GPL, LGPL and MPL Alpine packages. Every build of either pushes `ghcr.io/telark/<image>:<tag>-source` with [`publish-sources.sh`](../.github/scripts/images/publish-sources.sh): an `abuild srcpkg` bundle per such package and `index.txt`. Go images are `FROM scratch` and get none. Delete a `-source` tag only with its image tag. If the step fails, rerun it after `docker login ghcr.io`:

```sh
.github/scripts/images/publish-sources.sh ghcr.io/telark/analyzer:<tag> ghcr.io/telark/analyzer:<tag>-source --push
```

## Notices of the Alpine packages and Rust crates

The analyzer's and dashboard's `THIRD-PARTY-NOTICES.md` hold the notices of the permissive Alpine packages in their base image ("Alpine package notices") and, for the analyzer, of pydantic-core's Rust crates ("pydantic-core's Rust crates"). Regenerate a section when its input changes:

- **Base image bump:** `ctr=$(docker create <image>) && docker cp "$ctr:/lib/apk/db/installed" . && docker rm "$ctr"` lists each package's name (`P:`), version (`V:`), license (`L:`) and origin (`o:`). Take each permissive package's license and copyright files from its source archive (`-doc` packages lack them): `source=` of `main/<origin>/APKBUILD` in aports, mirrored at `https://distfiles.alpinelinux.org/distfiles/v<release>/`.
- **pydantic-core bump:** the `required` components of `pydantic_core-<version>.dist-info/sboms/pydantic-core.cyclonedx.json` are the crates. Take their licenses from `https://static.crates.io/crates/<name>/<name>-<version>.crate` (MIT where offered), one copy per distinct text.

## Build provenance

Every released artifact has a SLSA v1.0 Build Level 3 provenance attestation, signed by GitHub inside the reusable workflow that builds it, so the calling workflow can't forge it ([GitHub's setup](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-and-reusable-workflows-to-achieve-slsa-v1-build-level-3)).

| Artifact | Reusable workflow | Called by |
|---|---|---|
| Service images | `build-image.yaml` | `build-images.yaml` |
| `telark` and `telark-crds` charts | `build-charts.yaml` | `release-charts.yaml` |
| CLI archives, SBOMs and `checksums.txt` | `release-cli.yaml` | `release-charts.yaml`, on the tag |

```sh
gh attestation verify oci://ghcr.io/telark/exporter:$VERSION --owner telark \
  --signer-workflow telark/telark/.github/workflows/build-image.yaml
gh attestation verify oci://ghcr.io/telark/charts/telark:$VERSION --owner telark \
  --signer-workflow telark/telark/.github/workflows/build-charts.yaml
gh attestation verify telark_${VERSION}_linux_amd64.tar.gz --owner telark \
  --signer-workflow telark/telark/.github/workflows/release-cli.yaml
```

The cosign signatures of the charts and `checksums.txt` come from jobs in `release-charts.yaml`, so they keep the identity `telark install` checks.

## Repository settings the workflows rely on

The workflows push bump commits and hold `GITHUB_TOKEN` with `packages: write` and `id-token: write`; no GitHub environments exist, so nothing asks for approval. Set:

- **Protect `main`:** require CI checks and a CODEOWNERS review, block force pushes and deletion, and let `github-actions[bot]` bypass the pull-request rule (bumps use `GITHUB_TOKEN`) or bump through a bot branch.
- **Protect the release tags:** a ruleset on `refs/tags/v*` blocking moving and deleting, maintainers only as bypass (*Release · Publish Charts* fails first without it). Creation can't be restricted (the bump run pushes tags, and GitHub refuses the Actions app as bypass actor), so keep write access with maintainers: whoever creates a `v*` tag can make it sign a chart the CLI trusts. Create it once, with your user id from `gh api user --jq .id`:

  ```sh
  gh api -X POST repos/telark/telark/rulesets --input - <<'EOF'
  {"name": "RELEASE_TAGS", "target": "tag", "enforcement": "active",
   "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
   "rules": [{"type": "update"}, {"type": "deletion"}],
   "bypass_actors": [{"actor_id": <your user id>, "actor_type": "User", "bypass_mode": "always"}]}
  EOF
  ```
- **Workflow runs:** `workflow_dispatch` runs with the repository's secrets from any branch a writer names. For an approval per run, use an environment (for example `release`) with required reviewers and `environment: release` on the build and release jobs.
- **`HOMEBREW_TAP_TOKEN`:** an Actions secret, a fine-grained token on `telark/homebrew-tap` only, contents read and write. Without it the `cli` job fails and the release stays a draft.

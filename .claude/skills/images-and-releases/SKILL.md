---
name: images-and-releases
description: Use when changing a `Dockerfile`, `.dockerignore` or the UI's `nginx/`, or when a task touches branches, version fields, image builds, chart publishing, commits or a release.
---

# Images, versions and releases

## Images

- Each service `Dockerfile` copies its files root-owned and read-only (`COPY` without `--chown`) and runs as a non-root `USER`; the analyzer's `pip install` reads only the hash lock (`--require-hashes`). SonarCloud rates a copied file the runtime user can write (docker:S6504) and an install without hashes (S8544) as vulnerabilities. The UI's `npm ci` runs with `--ignore-scripts` (S6505).
- A final stage copies the folders it needs from a build stage by name (`COPY --from=build /usr /usr`), never `/` or `.`: SonarCloud rates that critical (docker:S6470), and it ships build leftovers (the apk log, the lock file). `tests/test_dockerfile_cov.py` pins the analyzer's list.
- Changing an image's base or what it links updates, in the same change, the docs listing its contents: the image's `THIRD-PARTY-NOTICES.md`, the source-image and notices sections of `docs/PUBLISHING.md`, and the service lists and coverage floors in `docs/testing/README.md`.
- The Go service images build from the repository root, so its `.dockerignore` decides what every build sends; a new top-level folder they don't compile (`ui/`) gets its line there in the same change.
- An nginx location with `add_header` repeats the server's full header set and serves its file without a `try_files` redirect.

## Releases and versions

- `main` is the stable trunk; PRs target it. Check the current branch before editing or building: an old feature branch can lag main's version bumps, so a build from it pushes a stale tag while the cluster keeps the newer one, and the deploy silently does nothing. Not on `main` and the task names no branch: ask. Don't merge, rebase or switch branches on the user's behalf.
- Humans own git: don't commit, push or tag unless asked.
- Don't edit `services.<svc>.version` in `charts/telark/values.yaml`, the `ui/package.json` version or `Chart.yaml` versions; the build and release workflows bump them. Builds create no git tag; only a Telark release is tagged (`v<version>`). Don't build or push images, publish charts or apply changes to a cluster unless asked: "fix the bug" means code, chart values and docs. When a change needs a new image to take effect, or live verification you weren't asked to deploy for, say so in your report.
- Third-party dependency updates (for example `go-redis`) are ordinary work when the user asks. Every version change of a dependency, the Go toolchain or a Docker base image starts with the `dependency-bump` skill.
- Commit messages follow Conventional Commits ([CONVENTIONS.md](../../../CONVENTIONS.md#commits-branches-prs)).

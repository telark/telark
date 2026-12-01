# Contributing to the dashboard UI

Thanks for helping. The dashboard UI is the web dashboard of [Telark](https://github.com/telark/telark). This folder (`ui/`) holds the dashboard SPA: the backend services, Helm chart, CRDs and product docs live in the rest of the repository. Read the [Telark contributing guide](../CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md) first.

## Before you start

- Open or pick an issue for anything bigger than a small fix, so the approach is agreed before you write code.
- Security issues go through the private channel in [SECURITY.md](SECURITY.md), never a public issue.

## Development

Setup, ports and scripts are in the [README](README.md#develop). Rules for code structure, constants and styling are in [AGENTS.md](AGENTS.md). Reuse existing components and color tokens instead of adding new ones.

## Pull requests

Branch names, commit messages and pull requests follow the [Telark contribution guide](../CONTRIBUTING.md#branches-commits-and-pull-requests). For the dashboard:

- `npm run check-all-and-build` passes (it runs `check-all` first). CI's `ui` job runs the same checks on every pull request that changes `ui/`, and [`build-ui.yaml`](../.github/workflows/build-ui.yaml) when it builds the image.
- Include before/after screenshots for visible UI changes.

By contributing you agree that your contribution is licensed under the [Elastic License 2.0](LICENSE.md).

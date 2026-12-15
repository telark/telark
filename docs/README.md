# Telark documentation

Telark is a protection gate for your Kubernetes applications: you decide what can change an app, and when.

## Get started

- [Getting started](getting-started.md): install, sign in, protect a first application and see a violation, in about 10 minutes.

## Concepts

- [Concepts](concepts.md): applications, protection plans, change history and rollback, Insights, and access control.

## Install and configure

- [Install](INSTALL.md): installing with the CLI or Helm, the first admin, exposing the dashboard, uninstall.
- [Configure](CONFIGURATION.md): the bootstrap account, storage, sizing, the analyzer, images, webhooks, network and security settings, GitOps.
- [Upgrade](UPGRADE.md): the procedure, backups and the notes of each version.
- [Chart README](../charts/telark/README.md): chart values explained, analyzer runtime profiles and air-gapped models.
- [CRD chart](../charts/telark-crds/README.md): installing the CRDs on their own.
- [Login and SSO](../services/auth/OIDC.md): turning on Google sign-in.
- [The telark CLI](CLI.md): `telark version`, `telark check` before and after an install, `telark install` and `telark upgrade` with their checks, `telark uninstall`, `telark auth` for the first admin and account resets, `telark insights` for the model runtime, `telark scan` for the image vulnerability scanner, and `telark completion`.

## Reference

- [Chart values](../charts/telark/VALUES.md): every value, generated from `values.yaml`.
- [Custom resources](CRDS.md): the `telark.io/v1alpha1` kinds, fields, labels and finalizers.
- [Security policy](../SECURITY.md): reporting vulnerabilities, supported versions, hardening notes.

## Internals

For contributors and reviewers. Start with [CONTRIBUTING.md](../CONTRIBUTING.md).

- [Architecture](architecture.md): services, data flow and subcharts on one page.
  - [Components and flows](architecture/README.md): call graph, Redis and NATS usage, startup and cross-service flows.
  - [Protection plans](architecture/protection-plans.md): lifecycle, Kyverno policies, health, violations and reports.
- [Security model](security/README.md): authentication, authorization, RBAC, trust boundaries and invariants.
- [Testing and validation](testing/README.md): tool versions, make targets, build and test commands, CI parity and cluster checks.
- [Publishing](PUBLISHING.md): packaging, signing and pushing the Helm charts.
- Service READMEs: [discovery](../services/discovery/README.md), [exporter](../services/exporter/README.md), [auth](../services/auth/README.md), [notifier](../services/notifier/README.md), [scanner](../services/scanner/README.md), [analyzer](../services/analyzer/README.md) and [how the analyzer works](../services/analyzer/ARCHITECTURE.md).

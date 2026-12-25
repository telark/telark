# Telark documentation

## Use Telark

- [Getting started](getting-started.md): install, sign in and protect a first application.
- [Concepts](concepts.md): applications, protection plans, change history, Insights and access control.
- [Restore from a snapshot](restore-from-snapshot.md): download one, and restore through Git or `kubectl`.
- [Install](INSTALL.md): CLI or Helm, the first admin, exposing the dashboard, uninstall.
- [Configure](CONFIGURATION.md): settings by topic.
- [Login and SSO](../services/auth/OIDC.md): Google sign-in.
- [Images](IMAGES.md): inventory, registry metadata and vulnerability scanning.
- [Upgrade](UPGRADE.md): procedure, backups and version notes.
- [Lost release key](lost-release-key.md): restore one, what its loss costs, and how to back both up.

## Reference

- [CLI](CLI.md): every `telark` command.
- Chart: [guide](../charts/telark/README.md), [all values](../charts/telark/VALUES.md) and the [CRD chart](../charts/telark-crds/README.md).
- [Custom resources](CRDS.md): kinds, fields, labels and finalizers.
- [Security policy](../SECURITY.md): reporting a vulnerability, supported versions, hardening.

## Internals

Start with [CONTRIBUTING.md](../CONTRIBUTING.md).

- [Architecture](architecture.md), [components and flows](architecture/README.md), [protection plans](architecture/protection-plans.md).
- [Security model](security/README.md): authentication, authorization, RBAC and known limits.
- [Testing](testing/README.md) and [publishing](PUBLISHING.md).
- Services: [discovery](../services/discovery/README.md), [exporter](../services/exporter/README.md), [auth](../services/auth/README.md), [scanner](../services/discovery/cmd/scanner/README.md), [analyzer](../services/analyzer/README.md) ([how it works](../services/analyzer/ARCHITECTURE.md)).

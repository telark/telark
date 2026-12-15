# Security policy

## Reporting a vulnerability

Report security issues privately. Do not open a public issue for anything exploitable.

- Preferred: [GitHub private vulnerability reporting](https://github.com/telark/telark/security/advisories/new).
- Or email: **contact@telark.io** with subject `SECURITY: <summary>`.

Include the affected component and version, a description, reproduction steps or a proof of concept, and the impact. We aim to acknowledge reports within 3 business days and to agree on a disclosure timeline once the issue is confirmed.

## Supported versions

Telark is pre-1.0. Only the latest released chart/app version receives security fixes.

## Credential storage

- **Session tokens are never stored.** A token is 32 bytes from `crypto/rand`; only its SHA-256 digest reaches the cluster, as the `Session` resource name (`session-<digest>`). An etcd snapshot therefore yields no usable session credential.
- **Encrypt Secrets at rest.** Kubernetes does not encrypt etcd by default. No cloud KMS is needed: an `EncryptionConfiguration` with the local `aesgcm` provider and a key file on the control plane covers every Secret in the cluster. It is the most valuable hardening step for a Telark install and needs no Telark configuration.
- **Valkey holds no credentials**, only cached authorization grants and the short-lived entries that decide who registers a passkey (enrollment-token digests, registration ceremonies, pending self-registrations).
  - **Users.** Each Telark service signs in to Valkey as its own user, limited to its own keys and barred from administrative commands, with a password generated into `telark-valkey-users` (or a Secret you name in `valkey.auth.usersExistingSecret`). The chart refuses to render with `valkey.auth.enabled=false`.
  - **Network.** A NetworkPolicy (`valkey.networkPolicy.allowExternal: false`) admits only pods labeled `<release>-valkey-client` in Valkey's namespace, if your CNI enforces NetworkPolicy (Calico and Cilium do; some setups ignore it without warning).
  - **Still untrusted.** Every entry that drives an authorization decision is HMAC-signed with its signer's own key (which never enters Valkey) and bound to its key, so a planted, edited or moved entry is rejected ([security model](docs/security/README.md#valkey)).
  - **Encryption.** Traffic to Valkey is encrypted only when you turn on `valkey.tls.enabled` ([Valkey users and TLS](docs/CONFIGURATION.md#valkey-users-and-tls)).

## Scope notes

- Images are public and pull anonymously; the chart ships no registry credentials. For a private registry or mirror, set `app.image.pullSecrets` or `global.imagePullSecrets`.
- The CRD write guard (`app.security.crdGuard`) is on and enforcing by default. Telark's custom resources are its authorization data, so the guard is the boundary between namespace edit rights and telark Admin: keep it enforcing, and put emergency-access identities in `app.security.crdGuard.extraAllowedUsers` rather than turning it off.
- Anyone with `helm upgrade`, `pods/exec` (which `app.security.exec.allowedUsers` limits), the create of pods, Secret read with a way into Valkey, or a CRD-guard allowlist entry on the release namespace can act as any Telark user. Keep those rights to cluster operators and audit-log that namespace ([Trust boundaries](docs/security/README.md#trust-boundaries)).
- The chart renders ingress NetworkPolicies for the Telark services and NATS (`app.security.networkPolicy.enabled`); they too need a CNI that enforces NetworkPolicy.
- The chart ships no bootstrap admin and no self-registration: set `app.auth.bootstrap.admin` to your own address at install and enroll it right away ([First admin](docs/INSTALL.md#2-first-admin)).

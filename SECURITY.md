# Security policy

## Reporting a vulnerability

Don't open a public issue for anything exploitable. Use [GitHub private vulnerability reporting](https://github.com/telark/telark/security/advisories/new), or email **contact@telark.io** with subject `SECURITY: <summary>`.

Include the component and version, steps to reproduce and the impact. We aim to acknowledge reports within 3 business days, and agree on a disclosure timeline once the issue is confirmed.

## Supported versions

Telark is pre-1.0. Only the latest release receives security fixes.

## Hardening

The [security model](docs/security/README.md) has the full detail and the [known limits](docs/security/README.md#not-provided-by-the-code).

- **Encrypt Secrets at rest.** Kubernetes doesn't by default. An `EncryptionConfiguration` with the local `aesgcm` provider needs no cloud KMS, and is the most valuable step you can take.
- **Restrict the release namespace.** Anyone with `helm upgrade`, `pods/exec`, the create of pods, or Secret read with a way into Valkey can act as any Telark user. Keep those rights to cluster operators, and audit-log the namespace ([trust boundaries](docs/security/README.md#trust-boundaries)).
- **Keep the CRD write guard enforcing** (`crds.guard`, the default). Telark's custom resources are its authorization data. Put emergency identities in `extraAllowedUsers`, which lets them act as any Telark user, rather than turning it off.
- **Use a CNI that enforces NetworkPolicy**, such as Calico or Cilium. Others ignore the chart's policies without warning.
- **Turn on Valkey TLS** (`valkey.tls.enabled`) if traffic in the namespace must be encrypted: it is off by default ([settings](docs/CONFIGURATION.md#valkey-users-and-tls)).
- **Change the generated admin password right away.** The default install has one `admin` account, whose generated password stays in a Secret until the first change ([single admin](docs/CONFIGURATION.md#single-admin)). With RBAC on (`features.rbac.enabled`), enroll the bootstrap admin instead ([first admin](docs/INSTALL.md#2-first-admin)). Self-registration is off.

## What is stored

- **Session tokens never are.** The cluster holds only their SHA-256 digest, so an etcd snapshot yields no usable session.
- **Valkey holds no credentials**, only cached grants and short-lived sign-in entries. Entries that drive an authorization decision are signed, so a planted or edited one is rejected. Each service has its own user, limited to its own keys ([Valkey](docs/security/README.md#valkey)).
- **The chart ships no registry credentials.** For a private mirror, set `global.imagePullSecrets`.

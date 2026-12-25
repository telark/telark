# Login and single sign-on

How Google sign-in works, for admins who set it up and for contributors. It exists only with `features.rbac.enabled`: with RBAC off, the SSO routes answer 403 `rbac_disabled`. Passkeys and the first admin: [INSTALL.md](../../docs/INSTALL.md#2-first-admin).

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as auth
  participant G as Google
  participant E as exporter
  B->>A: sign-in options, nonce
  B->>G: sign in
  G-->>B: ID token
  B->>A: ID token
  A->>A: verify against Google's keys
  A->>E: find or create the user, create the session
  A-->>B: session cookie
```

## Turning SSO on

1. In the Google OAuth client, register `https://<host>/auth/google/callback` as an authorized redirect URI.
2. Signed in as the bootstrap admin, open Settings → Single Sign-On and enter the client ID. Everyone else sees the page read-only.
3. Choose how auth gets Google's public keys:
   - **`egressAllowed: true`**: auth fetches and refreshes them.
   - **`egressAllowed: false`** (air-gapped): paste the key set. Auth trusts only those keys, so paste the new set when Google rotates them.

Auth refuses settings that could sign nobody in. A change needs no restart.

## Who gets in

- **Known Google account**: matched by the token's subject, never by email.
- **First login**: attached to the one user with that email, if the account has no other way in, else refused (409). With no match, a new ReadOnly user is created, whatever the self-registration setting.
- **Bootstrap admin**: always refused (403), because it signs in with a passkey only.
- **Suspended or deleted user**: refused (403).

SSO never grants Admin. Token checks: [security model](../../docs/security/README.md#oidc-google).

## Notes for developers

- **Storage.** The settings are `spec.oidc` of the `TelarkConfig` named `default`. The pasted keys are the trust anchor, so they live apart in the Secret `telark-oidc-trust-secret` (or `features.rbac.oidc.existingSecret`), which its own admission policy guards. Auth reads them from the mounted `OIDC_TRUST_FILE`, so other replicas follow after the kubelet sync, about a minute.
- **Clearing the keys.** Send `"googleJwkJson": ""` to `PATCH auth/oidc/config`. Omitting the field keeps the stored set.
- **Authorization.** The exporter takes the `oidc` block only from auth, so auth's bootstrap check is the one that counts.
- **Public config.** `GET auth/config` shows the client ID, which is no secret, only while SSO is usable.

Routes: [auth README](README.md#api).

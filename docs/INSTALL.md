# Install and configure

This guide installs Telark with the defaults, then covers exposure, sizing, the bundled subcharts and the settings most installs never change. For a guided first run, see [Getting started](getting-started.md). Every value is listed in [`charts/telark/VALUES.md`](../charts/telark/VALUES.md).

## Prerequisites

- Kubernetes 1.34 or newer, the oldest release the bundled Kyverno 1.20 supports. The chart's `kubeVersion` enforces the floor ([compatibility](../README.md#compatibility)).
- Helm 3.
- A default StorageClass (managed clusters, kind, minikube and k3d have one) for the exporter's two claims ([Exporter storage](#exporter-storage)).

## 1. Install

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com
```

- Replace `test@example.com` with your own email. The chart ships no admin and requires one ([First admin](#2-first-admin)).
- By default the chart installs everything, CRDs included. The CRDs are cluster-scoped and kept on uninstall (`resource-policy: keep`). If you manage CRDs out of band (a GitOps tool applies them first), add `--set crds.enabled=false`.
- From a checkout, `./charts/telark` works in place of the OCI reference.
- With the [telark CLI](CLI.md#telark-install), `telark install --bootstrap-admin test@example.com` installs the same release after its pre-install checks.

**Already running Kyverno?** Install with the bundled Kyverno disabled and Telark uses yours:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com \
  --set kyverno.enabled=false
```

Telark is tested with Kyverno v1.20.0, the version the chart bundles. Your own Kyverno must be 1.18 or later, serve the `policies.kyverno.io` CRDs (plan policies are `NamespacedValidatingPolicy` objects; without them every active plan reads Degraded and discovery logs why) and keep its `PolicyViolation` Events, as its default `omitEvents` does: the plan's admission decisions come from them. Upgrade Telark to 0.2.0 before you move Kyverno to 1.20 ([Upgrade notes](#upgrade-notes)). With your own Kyverno, change history names no author, because the chart installs the policy that records authors only with the bundled Kyverno.

The examples below leave out the admin flag. Keep it on every command.

## 2. First admin

Telark has exactly one bootstrap admin: the email in `app.auth.bootstrap.admin`. Only the bootstrap admin can turn on SSO or passkey self-registration, so the value is required: without it the chart fails the render and the auth service refuses to start.

The bootstrap admin holds the built-in Admin role (Admin on `ALL`) and nothing more. Only `telark auth enroll` creates or recovers it ([the telark CLI](CLI.md)). The command creates an `AuthRequest` object through the Kubernetes API, as the user in your kubeconfig, and the auth service acts on it ([AuthRequest objects](#authrequest-objects)). It prints an [enrollment link](#enrollment-links) for that account, in the form the Members dialog builds: open it in a browser that is not signed in to Telark, such as a private window. Register a passkey with it within 10 minutes: an auth request's link always lives 10 minutes, whatever the enrollment link lifetime is set to.

```sh
telark auth enroll -n telark --email test@example.com
# prints https://<dashboard-host>/register#enroll=<token>&email=test%40example.com
```

The link starts with `app.auth.passkey.origin`. When that is empty, as with the default port-forward, it starts with `<dashboard-url>`: replace that with the address you open the dashboard at, `http://localhost:3000` with the port-forward. The token is the link's `enroll=` value, after the `#`, so the browser never sends it to a server or an access log, and the registration page has no field for it. Whoever opens the link first gets the passkey, so it travels sealed: auth seals it to a one-time key the command keeps in memory, and whoever reads the object, an etcd backup or an audit log sees only ciphertext. Run the command from your own terminal, not from CI or a recorded session, and open the link only in your own browser. Auth waits for the passkey until the link expires. Until the account's first passkey is stored, running the command again gets a new token, which replaces the previous one, and an existing account with that email becomes the bootstrap admin. That first passkey pins the account: after it, `telark auth enroll` opens a request instead of acting ([Recovery requests](#recovery-requests)). Any other email is refused without creating or changing an account; other users get an [enrollment link](#enrollment-links).

A second passkey for the bootstrap admin is recommended, not required: kept on another device, a security key or in a password manager, it signs you in when one device is lost, without an auth request. Once signed in, open Settings → Security → Passkeys and choose "Add on another device". Once the account has a passkey, a new one is saved only after a passkey it already has confirms it: right after the new passkey's prompt, the dashboard asks for an existing one ("Confirm with a passkey you already have"), and canceling saves nothing. On another device, through your own enrollment link, choose your phone (QR code) or a security key that holds an existing passkey; a canceled or failed confirmation there uses up the link, so create a new one. The [security model](security/README.md#users-groups-roles-and-the-bootstrap-admin) explains why. Passkeys are bound to the relying-party ID (`app.auth.passkey.id`, the auth service's `RP_ID`), so changing it means registering every passkey again, the bootstrap admin's through `telark auth enroll` ([Passkeys and HTTPS](#passkeys-and-https)).

Google SSO and passkey self-registration never grant Admin: a new account always starts as ReadOnly, even with the bootstrap email, and the login page refuses to register the bootstrap email.

Next, give at least two regular users the Admin role (directly or through a group), so the platform never depends on one person. Create their accounts on the Members page and send each an [enrollment link](#enrollment-links), or let them sign up through SSO or self-registration, then grant them Admin there. For Google SSO, register `https://<dashboard-host>/auth/google/callback` as an authorized redirect URI of your Google OAuth client ([Login and SSO](../services/auth/OIDC.md)). Any Admin on `ALL` can suspend, demote or delete a regular admin, but the API refuses a change that would leave no active Admin (409), and nobody can delete their own account.

Self-registration is a Settings toggle next to Single Sign-On, off by default; everyone but the bootstrap admin, Admins on `ALL` included, sees both read-only. With self-registration on, anyone who reaches the dashboard can create a ReadOnly account with a passkey, so leave it off unless only people you trust can reach the dashboard. It is a `TelarkConfig` setting, not a chart value, and applies within a few seconds without a restart.

The bootstrap account belongs to the chart. The API refuses to delete or suspend it, only it may edit its own record, and no dashboard user can give its email to another account or change it (the exporter receives the same email as `BOOTSTRAP_ADMIN`). Non-administrators never see administrator accounts. Administrators see the bootstrap account only as "Bootstrap account", with no username, full name or email, in member pickers, group lists, history, notifications and Settings → Authentication, and the Members page doesn't list it. Only the account itself sees its own details. Whether Admins on `ALL` hear of auth requests is its choice too ([Recovery requests](#recovery-requests)).

### AuthRequest objects

`telark auth enroll` needs no Telark login. It creates an `AuthRequest` object (`authrequests.telark.io`, short name `tauth`) in the release namespace, holding the email, your Kubernetes username (`spec.requestedBy`) and a one-time public key (`spec.recipientKey`), and watches its status. The exporter serves the object to auth, auth runs it, and the exporter writes each step to `status.phase`, with one sentence in `status.reason`:

| Phase | Meaning |
|---|---|
| `Pending`, or none | Not picked up yet. Auth looks every 5 seconds and runs one object at a time |
| `WaitingForApproval` | A request is open in `TelarkConfig` and its wait runs: `status.approvalUrl` is its page and `status.completesAt` the time it completes on its own ([Recovery requests](#recovery-requests)). The object rests there |
| `Recovering` | A recovery freezes the account and ends its sessions |
| `LinkReady` | `status.sealedLink` holds the enrollment link, sealed to your key, and `status.linkExpiresAt` its expiry. Auth waits for the passkey |
| `Completed` | The passkey is registered, or a replacement moved the bootstrap role to an account that already had one |
| `Denied` | The email isn't the bootstrap admin's, or another request is open |
| `Canceled` | A sign-in or a deny ended the request while the link waited |
| `Expired` | Nobody used the link. Run the command again |
| `Failed` | A step failed, and `reason` says which, or auth stopped while the object ran. Run the command again |

Keep the command running until it prints the link: only it holds the key that opens `status.sealedLink`. `kubectl get tauth -n telark` lists the objects with the email, who asked and the phase. The exporter deletes the ones older than 30 days (`--set services.exporter.env.AUTH_REQUEST_RETENTION_DAYS=90` keeps them longer), so the cluster keeps a readable history next to the audit log. `telark auth status` prints the pinned account and the newest request, and changes nothing.

**Who may ask.** The chart ships a ClusterRole, `telark-auth`: create, get, list and watch on `authrequests`, and get on `telarkconfigs`. A RoleBinding of the same name binds it in the release namespace only to the users and groups in `app.auth.request.subjects`. The list is empty by default, so only a cluster admin, who can create the object without the role, can ask until you grant it. The role has no aggregation label, so the built-in `admin` and `edit` roles never include it. Grant it before you need it:

```sh
--set 'app.auth.request.subjects[0].kind=User' \
--set 'app.auth.request.subjects[0].name=ops-admin'
```

`kind` is `User` or `Group`, and `name` is the name your cluster's authentication gives them. An admission policy, `telark-auth-request`, refuses a create whose `spec.requestedBy` isn't the caller's own username, and lets only the exporter update or delete an object, its status included, so nobody asks in someone else's name or rewrites what happened. Only in a terminating namespace may anyone delete one, so `kubectl delete namespace` completes. It is always on, whatever `app.security.crdGuard` says, and `spec` never changes after the create. The policy also admits an object with `spec.reset` (`telark auth reset`) only from someone who may `create` `authrequests/reset` in the namespace: a cluster admin, or whoever you bind the ClusterRole `telark-auth-reset` to by hand ([Recovery requests](#recovery-requests)). `app.auth.request.subjects` never grants it.

**Audit.** A Kubernetes audit log records who created each object, but clusters log nothing by default. Add this rule to the API server's audit policy:

```yaml
- level: Metadata
  resources:
    - group: telark.io
      resources: ["authrequests"]
```

`Metadata` is enough to name the user and the time. `RequestResponse` would also log the object, where the link is still only ciphertext.

### Recovery requests

Once the bootstrap account is pinned (`TelarkConfig` `status.bootstrap`), only a completed request moves the bootstrap role, and changing `app.auth.bootstrap.admin` makes no second bootstrap account:

- `telark auth enroll` opens a request, or continues the open one, and prints its id, the request's page (`https://<dashboard-host>/auth/request#request=<id>&kind=<recover|replace>`, where `kind` only picks what the page shows first) and when it completes on its own. Its `AuthRequest` object rests at `WaitingForApproval` with the same three. The request records the Kubernetes user who opened it (`requestedBy`). The bootstrap account is notified, and so is every Admin on `ALL` while auth alerts are on, and the notice names that Kubernetes user. The request stays in `TelarkConfig`, which no account can clear, and Settings → Authentication lists it.
- A recovery, for the pinned account's own email, can't be approved: it completes on its own once the wait (24 hours by default, `app.auth.request.waitHours`) has passed since it opened, unless the bootstrap account signs in first or denies it on that page, signed in or not. A replacement completes when the bootstrap account approves it on that page with a passkey, or after the same wait. A sign-in by the bootstrap account cancels either, so whoever asked can't wait out an owner who is around.
- Run the command again after the wait, or a replacement's approval, to complete the request: it creates a new `AuthRequest` object that continues the same request. A longer wait gives an owner who is away more time to cancel, a shorter one gets a locked-out owner back sooner: `--set app.auth.request.waitHours=48`. A change applies to open requests too, since each run measures from when the request opened. Auth runs one object at a time: another one stays `Pending` until the run before it ends.
- A recovery goes link first, wipe after. Auth freezes the account, removes its sessions, enrollment links and open sign-ins and registrations (`Recovering`), removes any passkey a stopped run's link saved unless the account has no other, and issues a 10-minute link (`LinkReady`). The account keeps its passkeys. Auth then waits for a passkey registered with that link, up to about 11 minutes. Meanwhile the account can't sign in or deny the request, and only the link's registration gets through. Once that passkey is saved, auth removes every session, passkey sign-in and other passkey of the account, the passkeys last, so a run that fails before them leaves them all. It then completes the request and thaws the account (`Completed`). If the link expires unused, the account keeps its passkeys, the request stays open, and the object ends `Expired`: run the command again for a new link. If the request ends while auth waits (a sign-in that began before the run cancels it), auth stops waiting, and the object ends `Canceled`, or `Failed` when the link had registered a passkey, which is then removed. Either way auth freezes the account again first, so a registration still in flight counts.
- When auth stops while it waits, the account stays frozen until the link's window ends, and the object ends `Failed`: run the command again. A passkey the link saved can't sign in while the request is open, and the next run removes it before it issues a new link. A sign-in, a deny or the expiry removes it too, unless the account has no other passkey, before the request's end is recorded: if that fails, the request stays open, and the next cancel or expiry tries again.
- A replacement, after `app.auth.bootstrap.admin` changed, creates or promotes the account with the new email and, once completed, moves the bootstrap role to it. The previous account keeps its roles, so the new bootstrap admin can demote it, and neither account loses a passkey. For 24 hours after it completed, until the new account has a passkey, each run issues a new token without a new request, and each one is notified.
- `telark auth status` prints the pinned account and the newest request, and changes nothing.

Auth alerts are a switch in Settings → Authentication, on by default, that only the bootstrap account sees and can change (`PATCH auth/alerts` with `{"notifyAdmins": false}`; 403 for everyone else, Admins on `ALL` included). Admins on `ALL` see only an Auth requests card there, without the pinned account, the switch or the Approve and Deny buttons, and only while the switch is on. Turned off, the opened and canceled notices go to the bootstrap account alone, and so do the requests. A link an auth request is issuing and a completed request still reach every active Admin on `ALL`, since either can mean the account changed hands. Turned back on, they see the requests again, with no notices for what happened meanwhile. It is a `TelarkConfig` setting (`spec.authAlerts.notifyAdmins`), not a chart value.

Someone else holding a passkey of the bootstrap account cancels each request with every sign-in, so the owner can't recover through a request. The cluster owner then runs [`telark auth reset`](CLI.md#telark-auth-reset), with no request, wait or approval: it removes every passkey, passkey sign-in and session of the bootstrap account at once, keeps the pin, and prints a 10-minute link for the account's new passkey. Every Admin on `ALL` is notified, whatever the auth alerts say. It needs `create` on `authrequests/reset` in the release namespace besides `telark-auth`: a cluster admin has it, and the chart ships the ClusterRole `telark-auth-reset` for it, bound to nobody. To let someone else reset, bind it by hand next to `telark-auth`:

```sh
kubectl create rolebinding telark-auth-reset -n telark --clusterrole=telark-auth-reset --user=ops-admin
```

The `kubectl patch` of `status.bootstrap.pinnedAt` that 0.2.x documented here is refused from 0.3.0: only the exporter changes `status.bootstrap` (the admission policy `telark-bootstrap-anchor`).

### Enrollment links

An enrollment link lets someone register a passkey on an account an admin created for them (Members, row action "Create enrollment link"). The dashboard shows the link once. It registers one passkey, for that account only, fills in the account's email on the register page, and expires after an hour by default. A canceled or failed passkey prompt doesn't use it up: the link stays valid until a passkey is saved with it or it expires. A new link revokes the previous one, and the same row can revoke it. Members shows the account as "Invite pending", "Invite expired" or, once a passkey closed the link, "Enrolled". An auth request's link always lives 10 minutes. Change the lifetime of the others, in seconds, with:

```sh
--set services.auth.env.ENROLL_INVITE_TTL_SEC=86400
```

Who may create one: a user with Owner on users, for an account whose permissions, direct and through its groups, are all within their own on every scope. Nobody creates one for themselves (use "Add on another device"), for the bootstrap admin (`telark auth enroll` only) or for a suspended or deleted account. A link for an account that already has a passkey is an account recovery: only the bootstrap admin or an Admin on `ALL` can create it, and the account owner is notified when it is created and when it is used.

### Device-bound bootstrap passkeys

A synced passkey (iCloud Keychain, Google Password Manager, most password managers) lives wherever its cloud account does, so whoever takes over that cloud account holds the bootstrap account too. To keep the bootstrap account to passkeys that never leave their device:

```sh
--set app.auth.bootstrap.deviceBoundOnly=true
```

The exporter then takes no passkey that can be synced or backed up (its `backupEligible` flag) for the bootstrap account: registering one answers "the bootstrap account takes only device-bound passkeys: this one can be synced or backed up", an existing one stops signing in, approving and confirming a new passkey, and its sessions end at once. Other accounts keep their synced passkeys.

- **Cost.** iCloud Keychain and Google Password Manager passkeys are always backup-eligible, so on Apple devices you need a hardware security key. Windows Hello works. A lost device means a [recovery](#recovery-requests), which waits 24 hours by default, so register two keys.
- **Before you turn it on,** register a device-bound passkey on the bootstrap account. Turned on while every passkey of the account is synced, it locks the account out until a recovery with a device-bound key (`telark auth enroll`, after its wait) or a [`telark auth reset`](CLI.md#telark-auth-reset).
- **A confirmed add** of a synced passkey is refused only after its confirmation, and starts over.
- **A replacement** whose target account has only synced passkeys leaves that account pinned with none it can use: it needs a recovery.
- **Turning it off** makes the synced passkeys work again, with their unexpired sessions. A synced passkey left out of the anchor while it was on (the copy of the account's passkeys at the first 0.3.0 start, for one) stays out: delete it and add it again.
- **Limit.** Telark asks for no attestation, so the flag is the authenticator's own word: the setting keeps a synced copy out, not a registrant who lies about it.

The value reaches the exporter alone, as `BOOTSTRAP_DEVICE_BOUND_ONLY`; empty there is off, and a value that isn't a boolean stops the exporter at start. A `--reuse-values` upgrade from 0.2.x has no such key and leaves it off.

## 3. Verify

```sh
kubectl get pods -n telark -l app.kubernetes.io/instance=telark
```

## Access the dashboard

The dashboard (the `ui` service) runs behind a ClusterIP Service on port 8080, reachable only inside the cluster. The chart bundles no ingress or gateway controller; it uses the one your cluster already runs.

| Method | Use it for | Needs |
|---|---|---|
| [Port-forward](#port-forward) (default) | Trying Telark, development | Nothing |
| [NodePort](#nodeport) | Lab clusters | Firewall access to a node port, TLS in front |
| [LoadBalancer](#loadbalancer) | Cloud clusters without an ingress controller | A cloud load balancer or MetalLB, TLS in front |
| [Ingress](#ingress) | Production | An ingress controller |
| [Gateway API](#gateway-api) | Production on Gateway API | A Gateway and a controller that implements `HTTPRoute` v1 |

### Passkeys and HTTPS

- **Passkeys need HTTPS.** Browsers enable WebAuthn only on `https://` or `http://localhost`, so port-forward works without TLS. On a NodePort, LoadBalancer or Ingress host, the dashboard shows a warning and passkey sign-in and registration stay disabled until the host serves a certificate the browser trusts. NodePort and LoadBalancer expose the plain-HTTP `ui` service, so terminate TLS in front of them; the Ingress can get a certificate from [cert-manager](#tls-with-cert-manager).
- **Passkeys are bound to a host.** By default the WebAuthn relying party follows the request host, so a passkey registered on `localhost:3000` is not accepted on the NodePort or Ingress hostname; register again there.
- **Pin the relying party in production.** Set `app.auth.passkey.id=<domain>` and `app.auth.passkey.origin=https://<domain>` so it never follows client-supplied `Host` or `Origin` headers. With `ingress.enabled` or `gateway.enabled` the chart refuses to render until both are set; pin them yourself for NodePort and LoadBalancer.
- **The session is a `Secure` cookie.** Sign-in sets `telark_session` (HttpOnly, Secure, SameSite=Strict), so the dashboard needs `https://`, or `http://localhost` in Chrome, Edge or Firefox. When every `app.auth.passkey.origin` entry is `https://`, the cookie is `__Host-telark_session` instead, which the browser takes only from the dashboard's own host, so a sibling subdomain can't plant one. Changing the origins between http and https later signs everyone out once. Safari drops `Secure` cookies on `http://localhost`: there, use one of those browsers or https. Open a port-forwarded dashboard at `localhost`, not `127.0.0.1`. A cookie isn't scoped to a port, so every server on `localhost`, on any port, receives it while you are signed in through a port-forward.
- **Signing in on a second host.** While signed in, open Settings → Security → Passkeys, choose "Add on another device", and open the one-time link it shows (valid for 10 minutes) on the other host.

### Port-forward

Maps local port 3000 to the service's 8080:

```sh
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
# open http://localhost:3000
```

### NodePort

Opens the same port on every node:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set services.ui.serviceType=NodePort \
  --set services.ui.nodePort=30080
# open http://<any-node-ip>:30080
```

Leave `services.ui.nodePort` unset and Kubernetes allocates one from 30000–32767 (`kubectl get svc -n telark telark-ui-service`). Allow the port inbound in the nodes' firewall or cloud security group.

### LoadBalancer

Needs a cloud load balancer (EKS, GKE, AKS) or MetalLB on bare metal:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set services.ui.serviceType=LoadBalancer
kubectl get svc -n telark telark-ui-service   # EXTERNAL-IP
```

### Ingress

Needs an ingress controller. If you have none, install ingress-nginx:

```sh
helm upgrade --install ingress-nginx ingress-nginx \
  --repo https://kubernetes.github.io/ingress-nginx \
  --namespace ingress-nginx --create-namespace
```

Then enable the chart's Ingress for your hostname:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.host=telark.example.com \
  --set app.auth.passkey.id=telark.example.com \
  --set app.auth.passkey.origin=https://telark.example.com
```

Without `ingress.tls` the Ingress serves plain HTTP, session tokens included, and the install notes print a warning. Add TLS as below or terminate it in front of the controller.

The notification bell and the insights pages hold server-sent event streams (`text/event-stream`) open. A controller or load balancer in front must not buffer them and must allow more than 15 s of idle time, since the services ping every 15 s. ingress-nginx honors the `X-Accel-Buffering: no` header the services send, and its default 60 s read timeout is enough. Behind a proxy that buffers, the bell falls back to polling every 30 s.

| Flag | Default | Description |
|---|---|---|
| `ingress.enabled` | `false` | Create an Ingress for the dashboard |
| `ingress.className` | `""` | IngressClass (for example `nginx`) |
| `ingress.host` | `""` | Hostname (`""` matches any host) |
| `ingress.service` | `ui` | Which `services.<key>` to route to |
| `ingress.path` / `ingress.pathType` | `/` / `Prefix` | Route path and match type |
| `ingress.tls` | `[]` | TLS blocks, for example `[{secretName: telark-tls, hosts: [telark.example.com]}]` |
| `ingress.annotations` | `{}` | Controller annotations (cert-manager and others) |

#### TLS with cert-manager

Install cert-manager with its CRDs, create a Let's Encrypt `ClusterIssuer` that solves HTTP-01 challenges through the nginx class, then point the chart's Ingress at it.

- The DNS name must already resolve to the ingress controller's load balancer (`kubectl get svc -n ingress-nginx ingress-nginx-controller` shows its `EXTERNAL-IP`), or the challenge cannot pass.
- A self-signed certificate is not enough: Chrome also disables WebAuthn on pages with certificate errors.
- Replace `admin@example.com` with the address Let's Encrypt should notify about expiring certificates.

```sh
helm upgrade --install cert-manager cert-manager \
  --repo https://charts.jetstack.io \
  --namespace cert-manager --create-namespace \
  --set crds.enabled=true
```

```sh
kubectl apply -f - <<'EOF'
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: admin@example.com
    privateKeySecretRef:
      name: letsencrypt
    solvers:
      - http01:
          ingress:
            ingressClassName: nginx
EOF
```

```sh
helm upgrade --install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.host=telark.example.com \
  --set ingress.tls[0].secretName=telark-tls \
  --set ingress.tls[0].hosts[0]=telark.example.com \
  --set ingress.annotations."cert-manager\.io/cluster-issuer"=letsencrypt \
  --set app.auth.passkey.id=telark.example.com \
  --set app.auth.passkey.origin=https://telark.example.com
# open https://telark.example.com
```

### Gateway API

Instead of an Ingress, the chart can render an `HTTPRoute` (`gateway.networking.k8s.io/v1`) attached to a Gateway you already run. It needs Gateway API v1.0+ CRDs and a controller that implements `HTTPRoute` v1: Envoy Gateway, NGINX Gateway Fabric, Cilium or Istio. ingress-nginx does **not** implement Gateway API.

Install the CRDs (standard channel) if the cluster has none:

```sh
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.6.2/standard-install.yaml
```

Then attach the route to your Gateway:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set gateway.enabled=true \
  --set gateway.parentRefs[0].name=<gateway> \
  --set gateway.hostnames[0]=telark.example.com \
  --set app.auth.passkey.id=telark.example.com \
  --set app.auth.passkey.origin=https://telark.example.com
```

| Flag | Default | Description |
|---|---|---|
| `gateway.enabled` | `false` | Create an HTTPRoute for the dashboard |
| `gateway.parentRefs` | `[]` | Gateways to attach to; entries take `name`, `namespace`, `sectionName` |
| `gateway.hostnames` | `[]` | Hostnames the route matches (`[]` matches any host) |
| `gateway.service` | `ui` | Which `services.<key>` to route to |
| `gateway.annotations` | `{}` | HTTPRoute annotations |

## Sizing modes

`app.mode` sizes every Telark service (replicas, resources, client rate limits and disruption budgets) from one flag. The default is `standard`:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.mode=performance
```

| Mode | For |
|---|---|
| `minimal` | Development, demos, evaluation. Single replica, no autoscaling, no PDBs |
| `standard` (default) | Small and mid-size production. Every service starts at 1 replica and scales on CPU up to 3 (HPA), except the exporter ([Exporter storage](#exporter-storage)). Add `--set vpa.enabled=true` for vertical scaling |
| `performance` | Large clusters. As `standard`, with an HPA ceiling of 5, disruption budgets that let a drain take one pod at a time, larger requests and limits, and 2 GiB exporter volumes |

The mode sizes Telark's own services only. Helm resolves subchart values before the mode is known, so Valkey, NATS, Kyverno, metrics-server and Ollama have the same defaults in every mode. On large installs, size Valkey ([Subcharts](#subcharts)).

Ephemeral storage is the same in every mode. Each Telark service container requests `50Mi` for its logs (the kubelet keeps five 10Mi files by default) and may use up to `2Gi`, which leaves room for the disk-backed emptyDir volumes: the dashboard's nginx temp files and the exporter's data [without persistence](#exporter-storage). The kubelet evicts a pod that goes above its limit. To raise it in any mode, pass `--set app.shared.resources.limits.ephemeral-storage=4Gi`.

## Exporter storage

The exporter keeps snapshots and protection plan reports on two claims, `telark-exporter-snapshots-pvc` and `telark-exporter-reports-pvc`. By default it runs one replica on ReadWriteOnce claims from the cluster's default StorageClass, so an install needs no storage flag. The chart names that class in the claims it creates, so every revision carries it and rolls back cleanly (older installs: [Upgrade](#upgrade)).

A second exporter replica keeps it available through node failures and rolling upgrades. Both replicas share the claims, so they need a ReadWriteMany class (`efs-sc` on EKS with the EFS CSI driver):

```sh
--set services.exporter.replicas=2 \
--set app.persistence.storageClass=efs-sc
```

More than one replica without a class fails the render, and so does a class the cluster doesn't have. `minimal` always runs one replica. [Recovery requests](#recovery-requests) are serialized inside one exporter, so scale back to one replica before a recovery: with two, a rare race can leave the bootstrap account with no passkey until the next `telark auth enroll`.

Kubernetes never changes a claim's class or access mode, so upgrades keep the claims as they are:

- An empty `app.persistence.storageClass` keeps the class the claims already use, so forgetting the flag on an upgrade changes nothing.
- Sizes (`app.persistence.snapshotsSize`, `app.persistence.reportsSize`, also set by the mode) only grow, and only when the class allows volume expansion; a smaller value keeps the current size.

**Changing the class.** Name the new class (and the replica count) on `telark upgrade`. The chart names new claims after it (`telark-exporter-snapshots-pvc-efs-sc-rwx`) and mounts them. Before it upgrades, `telark upgrade` creates those claims, stops the exporter, copies the snapshots and reports with a one-off Job and only then upgrades, so the exporter never writes during the copy ([CLI](CLI.md#moving-the-exporters-data)). The upgrade's notes list the old claims, which are kept; delete them after the next upgrade:

```sh
kubectl delete pvc -n telark telark-exporter-snapshots-pvc telark-exporter-reports-pvc
```

A plain `helm upgrade` copies nothing: the exporter starts on the new, empty claims and the data stays on the old ones. Copy it afterward, with the exporter stopped. Set the image to the exporter's (`kubectl get deploy -n telark telark-exporter-service -o jsonpath='{.spec.template.spec.containers[0].image}'`, 0.3.0 or later), the four claim names to the ones the upgrade's notes list, and the last line's replica count to yours:

```sh
kubectl scale deployment telark-exporter-service -n telark --replicas=0
kubectl wait --for=delete pod -n telark -l app.kubernetes.io/component=exporter-service --timeout=120s
kubectl apply -n telark -f - <<'YAML'
apiVersion: batch/v1
kind: Job
metadata:
  name: telark-storage-copy
spec:
  backoffLimit: 2
  template:
    spec:
      restartPolicy: Never
      automountServiceAccountToken: false
      securityContext:
        runAsNonRoot: true
        runAsUser: 1001
        runAsGroup: 1001
        fsGroup: 1001
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: copy
          image: ghcr.io/telark/exporter:<version>
          command: ["/app/copy-tree"]
          args: ["/previous/snapshots", "/snapshots", "/previous/reports", "/reports"]
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
          volumeMounts:
            - { name: previous-snapshots, mountPath: /previous/snapshots, readOnly: true }
            - { name: previous-reports, mountPath: /previous/reports, readOnly: true }
            - { name: snapshots, mountPath: /snapshots }
            - { name: reports, mountPath: /reports }
      volumes:
        - { name: previous-snapshots, persistentVolumeClaim: { claimName: telark-exporter-snapshots-pvc, readOnly: true } }
        - { name: previous-reports, persistentVolumeClaim: { claimName: telark-exporter-reports-pvc, readOnly: true } }
        - { name: snapshots, persistentVolumeClaim: { claimName: telark-exporter-snapshots-pvc-efs-sc-rwx } }
        - { name: reports, persistentVolumeClaim: { claimName: telark-exporter-reports-pvc-efs-sc-rwx } }
YAML
kubectl wait --for=condition=complete job/telark-storage-copy -n telark --timeout=30m
kubectl delete job telark-storage-copy -n telark
kubectl scale deployment telark-exporter-service -n telark --replicas=<replicas>
```

For each file the newer copy wins, so what the exporter wrote to the new claims before the copy is kept, and running the Job twice is safe. Apply the Job only once no pod mounts any of the four claims, the pod of an earlier copy that is still ending included: `kubectl describe pvc -n telark <claim>` shows `Used By: <none>`. `kubectl wait` doesn't end on a pull error: when the Job's pod (`kubectl get pods -n telark -l job-name=telark-storage-copy`) shows `ImagePullBackOff` or `ErrImagePull`, delete the Job, fix the image or its registry access, and apply it again. `telark upgrade` does both itself.

- `helm rollback telark -n telark` returns the exporter to the old claims as they were at the change, for example when the new claims stay `Pending` (a class that cannot serve the access mode, such as ReadWriteMany on block storage). A later `telark upgrade` back to the new class copies over what the exporter wrote in between; for each file, the newer copy wins.
- Uninstall keeps the claims, and a reinstall picks up the ones named after its storage settings, else the original ones. An install copies nothing, so a reinstall with another class starts on empty claims: copy the kept ones with the Job above. After a class change, reinstall with the same settings, or the original claims come back as they were at the change.
- Cluster-less renders ([GitOps](#gitops-cluster-less-renders)) cannot read the live claims, so they always render the original names and the requested class: keep the class you installed with.

**Without persistence.** `--set app.persistence.enabled=false` renders no claims, and the exporter keeps snapshots and reports in emptyDir volumes that are lost whenever its pod goes and that count against its `2Gi` ephemeral-storage limit ([Sizing modes](#sizing-modes)). A claim that already exists (kept by an earlier install, or created by hand) stays mounted instead. Cluster-less renders cannot see it, so they always render the emptyDir.

## Install-time flags

Set values with `--set key=value`, and pass the same flags on every [upgrade](#upgrade).

### App

| Flag | Default | Description |
|---|---|---|
| `app.mode` | `standard` | Size every Telark service: `minimal` \| `standard` \| `performance` ([Sizing modes](#sizing-modes)) |
| `app.name` | `telark` | Resource-name prefix. The CRD group is always `telark.io` ([ADR 0003](adr/0003-constant-api-group-telark-io.md)) |
| `app.namespace` | `telark` | Install namespace. Must match the release namespace (`-n`): the subcharts follow `-n`, so a mismatch splits Redis and NATS away from the services that address them by bare name. Any namespace works when the two match, since the services read and write Telark's objects in their own pods' namespace |
| `app.image.registry` | `ghcr.io/telark` | Registry and organization hosting the service images |
| `app.image.pullPolicy` | `Always` | Image pull policy |
| `app.image.pullSecrets` | `[]` | Image pull secrets for a private registry |
| `app.persistence.snapshotsSize` | `512Mi` | Exporter snapshots PVC size (`performance` 2Gi); only grows |
| `app.persistence.reportsSize` | `512Mi` | Exporter reports PVC size (`performance` 2Gi); only grows |
| `app.persistence.storageClass` | `""` | Class for both exporter PVCs ([Exporter storage](#exporter-storage)) |
| `services.exporter.replicas` | `1` | More than one needs a ReadWriteMany `app.persistence.storageClass` |
| `app.security.crdGuard.enabled` | `true` | Admission guard: only the owning service accounts may write Telark CRs ([CRD write guard](#crd-write-guard)) |
| `app.security.crdGuard.enforce` | `true` | With the guard on, `false` audits and `true` rejects |
| `app.auth.bootstrap.admin` | `""` | The one bootstrap admin's email, enrolled with `telark auth enroll`; required. Once that account is pinned, a change only lets `telark auth enroll` open a replacement request ([First admin](#2-first-admin)) |
| `app.auth.passkey.id` / `origin` | `""` | WebAuthn relying party; required with `ingress.enabled` or `gateway.enabled` ([Passkeys and HTTPS](#passkeys-and-https)) |
| `app.selfMonitoring.enabled` | `false` | `true` shows Telark's own namespace under Applications ([Self-monitoring](#self-monitoring)) |
| `app.security.networkPolicy.enabled` | `true` | Ingress NetworkPolicies for the Telark pods and NATS ([Network policies](#network-policies)) |
| `app.security.signingKeys.auth` / `events` | `""` / `""` | Secrets (key `key`) you manage instead of the generated signing keys ([GitOps](#gitops-cluster-less-renders)) |
| `app.security.exec.allowedUsers` | `[]` | The only usernames that may exec into, attach to or debug a pod of the release namespace ([Exec into Telark pods](#exec-into-telark-pods)) |
| `app.webhooks.targets` / `existingSecret` | `[]` / `""` | Endpoints that receive signed events, or a Secret you manage holding them ([Webhooks](#webhooks)) |
| `services.<svc>.env.CORS_ALLOWED_ORIGINS` | `""` | Comma-separated browser origins the exporter, discovery, auth and analyzer answer with CORS headers ([CORS](#cors)) |
| `services.auth.env.ENROLL_INVITE_TTL_SEC` | `"3600"` | Lifetime in seconds of an enrollment link created from Members; an auth request's link always lives 10 minutes ([Enrollment links](#enrollment-links)) |

### Subcharts

You rarely touch these. The table lists the on/off switches and the values the chart pins; any other upstream key works the same way (`--set <subchart>.<path>`), with the full options in each dependency's own chart (the official Valkey and NATS charts, plus Kyverno, metrics-server and Ollama). Under `nats`, a key of Bitnami's chart from 0.2.x, or any top-level key the official chart doesn't read, fails the render and is named, and so does any key left under `redis`, which `valkey` replaces ([0.3.0 notes](#upgrade-notes)).

| Flag | Default | Description |
|---|---|---|
| `crds.enabled` | `true` | Install the CRDs (the telark-crds subchart); `false` to manage them out of band |
| `kyverno.enabled` | `true` | Install Kyverno, the policy engine; `false` uses a Kyverno you already run ([Install](#1-install)) |
| `kyverno.features.forceFailurePolicyIgnore.enabled` | `true` | Admission fails open while Kyverno is down ([Policy engine fail-open](#policy-engine-fail-open)) |
| `ollama.enabled` | `false` | Install Ollama, the local model runtime that words the analyzer's insights ([Analyzer runtime](#analyzer-runtime)) |
| `app.ollama.autoPull` | `true` | Let the analyzer pull a missing model; `false` for air-gapped installs |
| `app.ollama.runtimeUrl` | `""` | Ollama-API endpoint you run yourself (URL only, no key); empty uses the bundled runtime |
| `metrics-server.enabled` | `true` | Install metrics-server; `false` if the cluster already has one |
| `valkey.persistence.size` | `2Gi` | Valkey PVC size, kept on uninstall. Never shrinks ([Upgrade](#upgrade)) |
| `valkey.resources.limits.memory` | `512Mi` | Valkey memory limit (requests `100m` / `128Mi`); see the note below |
| `valkey.auth.usersExistingSecret` | `<release>-valkey-users` | Secret with one password per Valkey user (keys `default`, `auth`, `discovery`, `exporter`, `notifier`, `analyzer`), generated on install and read back on upgrade; name your own for cluster-less renders ([GitOps](#gitops-cluster-less-renders)). Valkey always requires them: `valkey.auth.enabled=false`, an inline `password` or `valkey.auth.aclConfig` fails the render |
| `valkey.auth.aclUsers.<service>.permissions` | one user per service | What each service's Valkey user may run and on which keys ([Valkey users and TLS](#valkey-users-and-tls)) |
| `valkey.tls.enabled` / `valkey.tls.existingSecret` | `false` / `""` | Serve Valkey over TLS from the Secret you name ([Valkey users and TLS](#valkey-users-and-tls)) |
| `app.security.valkeyTLS.certManager.enabled` | `false` | Have cert-manager issue and renew that Secret ([Valkey users and TLS](#valkey-users-and-tls)) |
| `app.upgrade.startValkeyEmpty` | `false` | `true` lets an upgrade from 0.2.x start Valkey empty instead of copying Redis' keys ([0.3.0 notes](#upgrade-notes)) |
| `nats.config.jetstream.fileStore.pvc.size` | `1Gi` | NATS JetStream PVC size; fixed once installed ([Upgrade](#upgrade)) |
| `nats.existingSecrets.publisher` / `consumer` | `""` | Secrets (keys `username`, `password`) you manage instead of the generated NATS users ([GitOps](#gitops-cluster-less-renders)) |
| `kyverno.admissionController.replicas` | `2` | Kyverno admission replicas |
| `kyverno.admissionController.container.extraArgs.clientRateLimitQPS` | `50` | Kyverno API QPS |
| `metrics-server.resources.limits.memory` | `400Mi` | metrics-server memory limit |
| `metrics-server.args` | kubelet TLS verified | Add `--kubelet-insecure-tls` only where kubelet certificates are self-signed ([metrics-server kubelet TLS](#metrics-server-kubelet-tls)) |
| `services.discovery.env.DISCOVERY_KUBELET_INSECURE_TLS` | `"false"` | `"true"` only where kubelet certificates are self-signed, for the image usage reads; weaker ([Kubelet reads](#kubelet-reads)) |
| `ollama.persistentVolume.size` | `6Gi` | Model storage (when enabled), kept on uninstall: the default model plus any one catalog model, since a model switch deletes the other catalog models. Never shrinks ([Upgrade](#upgrade)) |

**Sizing Valkey for large installs.** Valkey keeps everything in memory and never evicts, so at its memory limit the pod is OOM-killed. The analyzer's documents are the largest part and grow with the number of applications, so raise the limit in proportion, for example `--set valkey.resources.limits.memory=1Gi`.

## Analyzer runtime

Insights needs no model runtime: rules decide every insight, and a model, when one is installed, rewords its title and summary. Ollama, the bundled in-cluster runtime, keeps analysis data in the cluster and is off by default, so a first install brings no model: turn it on with `telark insights enable` or `ollama.enabled=true`, the commands Settings → Insights shows. A fresh install turns the analyzer on with `granite4:350m-h`, which answers in seconds on 2 vCPU, and leaves automatic analysis off. Change either, or turn the analyzer off, in Settings; upgrades keep the existing settings.

The runtime has the same size in every mode ([Sizing modes](#sizing-modes)): requests `250m` CPU and `1536Mi` memory, a 2-CPU limit and no memory limit. That fits `granite4:350m-h`, and `minimal` still fits one 2 vCPU / 8 GiB node. Models live on a 6Gi volume kept on uninstall, so they survive restarts and reinstalls.

| Setup | Flags | Behavior |
|---|---|---|
| Connected | `ollama.enabled=true` | The analyzer pulls the chosen model right after start when the runtime lacks it (366 MB for `granite4:350m-h`), and the Ollama pod gets HTTPS egress for it, outside the pod and service CIDRs in `services.registry.clusterCIDRs` ([Registry metadata](#registry-metadata): set your cluster's). Until the pull finishes, an analysis shows the rule text without the model's rewording; **Install model** in Settings starts the pull right away |
| Air-gapped | `ollama.enabled=true`, `app.ollama.autoPull=false` | Nothing is pulled and the Ollama pod gets no HTTPS egress. Pre-load the model on a seeded volume or a baked image |
| Your own runtime | `app.ollama.runtimeUrl=http://<host>:11434` | The analyzer uses an Ollama-API endpoint you run (URL only, no key) |

On a running release, `telark insights enable` turns the bundled runtime on and `telark insights disable` off, at the installed chart version with only `ollama.enabled` changed, and `telark insights status` shows it ([telark insights](CLI.md#telark-insights)). Settings → Insights shows that command first and Helm as the alternative. With Helm, pass the installed version so nothing else changes: `helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark --version <installed version> --reset-then-reuse-values --set ollama.enabled=true`. `telark insights enable --profile cpu4` (or `tiny`, `cpu8`, `gpu`) also resizes the runtime for a bigger model, and Settings → Insights shows the command when the picked model doesn't fit.

Larger profiles (4 vCPU CPU, GPU and deep mode), model licenses and the air-gapped procedure are in the chart README, [Analyzer runtime (ollama)](../charts/telark/README.md#analyzer-runtime-ollama).

**Recommendations.** The analyzer also reviews each app's setup and shows [recommendation cards](concepts.md#setup-review) on the [Insights page](../charts/telark/README.md#insights-page) ([details](../charts/telark/README.md#recommendations)).

- A sweep re-reviews every app every 2 hours (`services.analyzer.env.ANALYZER_REVIEW_INTERVAL_SEC`, `0` disables it) at 20 apps per minute (10 in `minimal`, 60 in `performance`).
- The chart grants the analyzer ClusterRole the read-only access the reviews need (`get`, `list` on Services, PodDisruptionBudgets, HorizontalPodAutoscalers and NetworkPolicies).
- Apps count as production when a namespace or a covering plan's environment matches `services.analyzer.env.ANALYZER_PRODUCTION_PATTERN` (default `(^|[-_.])(prod|production|prd)($|[-_.])`, case-insensitive), for example `--set-string 'services.analyzer.env.ANALYZER_PRODUCTION_PATTERN=^live-'`.
- Per-workload rules (single replica, missing disruption budget, image digest pinning) judge each workload by its own namespace, so the dev namespace of a multi-namespace app is not held to production rules.

## Autoscaling (HPA)

The stateless services (auth, discovery, notifier, ui) can run behind a HorizontalPodAutoscaler (`autoscaling/v2`, CPU-based). HPAs need metrics-server, which ships with the chart.

- The exporter ([Exporter storage](#exporter-storage)) and the analyzer (one worker bound to one runtime slot) never autoscale.
- `standard` and `performance` turn autoscaling on (start at 1, maximum 3 and 5); `minimal` keeps it off.
- With `vpa.enabled=true`, the VPA sizes only memory on the services the HPA scales, because the HPA measures CPU against the request; on the exporter and the analyzer it sizes both. Turning it on with an upgrade needs its CRDs first ([Upgrade](#upgrade)).

In any mode you can enable, disable or tune it per service:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set services.discovery.autoscaling.enabled=true \
  --set services.discovery.autoscaling.minReplicas=2 \
  --set services.discovery.autoscaling.maxReplicas=8 \
  --set services.discovery.autoscaling.targetCPUUtilizationPercentage=70
```

| Key | Default | Description |
|---|---|---|
| `services.<svc>.autoscaling.enabled` | mode | Turn the HPA on or off for that service |
| `services.<svc>.autoscaling.minReplicas` | `1` | Replica floor |
| `services.<svc>.autoscaling.maxReplicas` | `3` | Replica ceiling |
| `services.<svc>.autoscaling.targetCPUUtilizationPercentage` | `80` | Scale-up CPU target |
| `services.<svc>.autoscaling.targetMemoryUtilizationPercentage` | _(unset)_ | Optional memory target |

Set the same keys under `app.serviceDefaults.autoscaling` to change the default for every service at once. When a service autoscales, the chart omits `spec.replicas` so Helm and the HPA don't conflict.

## Self-monitoring

By default, discovery skips the release namespace, so Telark's own components (the Telark services, Valkey, NATS, Ollama, Kyverno and metrics-server) never show under Applications. To discover and show them like any application:

```sh
--set app.selfMonitoring.enabled=true
```

- The value maps to discovery's `SELF_MONITORING_ENABLED` env var.
- While it is off, auto-cleanup removes Application CRs already created in that namespace (for example while it was on). That needs `DISCOVERY_AUTO_CLEANUP_ENABLED` and `DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED` (both `"true"` in the chart by default) and takes about two cleanup cycles.
- Protection plans can never target the release namespace, whatever the value.

## Image inventory

The Images page lists every image the cluster's Running pods use, by the digest the container runtime reports, with the tags, workloads and digest changes of each. Discovery's leader collects it every five minutes and keeps it in Valkey. Excluded namespaces are left out, and so is the release namespace unless [self-monitoring](#self-monitoring) is on.

```sh
--set-string services.discovery.env.DISCOVERY_IMAGES_INTERVAL_SEC=600 \
--set-string services.discovery.env.DISCOVERY_IMAGES_RETENTION_HOURS=72
```

- `DISCOVERY_IMAGES_INTERVAL_SEC` (default 300) is the time between two passes, held between 60 and 3600. `0` turns the inventory off: the page says so, and the two image insights that read it stop firing.
- `DISCOVERY_IMAGES_RETENTION_HOURS` (default 168) is how long a version no pod runs any more stays listed, held between 1 and 720.
- The inventory is bounded: 1000 repositories, 32 versions per repository and 20,000 workload containers. Past a bound it keeps the entries with the most pods and the page shows a warning.
- After a change of the excluded namespaces (or of self-monitoring), the page is empty until the next pass, which rebuilds the inventory without them: versions no pod runs any more are dropped at that point.
- Reading it needs the `images` scope, which the built-in roles hold.
- Each repository names the applications whose workloads run it, and each workload the names of the pull secrets its pods carry, never their contents. An application's page lists the image of each of its containers.
- Each running version shows its containers' CPU and memory at the last pass against their requests and limits, read from metrics-server in the same pass (absent without it), how many newer versions it trails when its tags sort, and when it was first seen.

## Registry metadata

Each version also shows what its registry says of it: the build date, the compressed size, the OS and architecture, and the `org.opencontainers.image.source`, `org.opencontainers.image.revision` and `org.opencontainers.image.authors` labels. A small pod, the registry reader (`services.registry`, a second binary of the discovery image), reads them from the image's manifest and config, at most one image per registry each cycle, and hands them to discovery. A repository's link to its registry's web page is derived from its name, with no call.

```sh
--set services.registry.enabled=false                   # air-gapped, or no registry egress wanted
--set 'services.registry.egressPorts={443,6443,5000}'    # a private registry on port 5000
--set 'services.registry.clusterCIDRs={10.0.0.0/16,172.20.0.0/16}'   # your cluster's pod and service CIDRs
```

- Public images need no setup. For a private registry, an admin names a `kubernetes.io/dockerconfigjson` Secret, by namespace and name, in Settings > Images. Telark reads it where it is: nothing is copied into the Telark namespace, and no credential goes into the install values. Settings Owner and Admin may set or change the reference, and the exporter logs each change with who made it.
- The chart grants the reader no Secret read: the reader gets that Secret only once a cluster admin grants it `get` on it, by name. This grant limits the reader, not Telark: discovery's ClusterRole already reads every Secret, for snapshots and rollback ([Kubernetes privileges](security/README.md#kubernetes-privileges)). Settings shows the commands for the reference you set, for example:

  ```sh
  kubectl create role telark-registry-read -n team-a --verb=get --resource=secrets --resource-name=regcred
  kubectl create rolebinding telark-registry-read -n team-a --role=telark-registry-read --serviceaccount=telark:telark-registry-reader-sa
  ```

  Until then Settings shows "access not granted", and that registry's private images show "failed: authentication". Deleting the RoleBinding revokes the access. A registry that signs in only through the node's cloud identity (ECR through IAM, for one) needs such a Secret holding a token you rotate.
- The reader's ServiceAccount has `automountServiceAccountToken: false`. Its API token, the cluster CA and the namespace come from a projected volume the chart declares (`services.registry.kubeApiToken`), the same files at the same path, so a policy that requires automount to be off passes and the reader still reads its granted Secret.
- The reader sends a credential only to the registry host its `auths` key names and to that registry's own token service, over https, and never along a redirect to another host. It dials no loopback or link-local address (the cloud metadata service included), caps every answer, and checks each manifest and config against its digest, so a registry can't describe another image than the one that runs. Nothing it reads leaves the cluster. The [security model](security/README.md#registry-credentials) has the detail.
- `REGISTRY_READER_INTERVAL_SEC` (default 30, held between 10 and 3600) is the time between two cycles. Docker Hub counts every manifest read against the pull quota your nodes share, so the reader reads one Docker Hub image every `REGISTRY_READER_DOCKER_HUB_GAP_SEC` (default 600, at most 86400). A version whose read failed is tried again after an hour, and one that failed to authenticate at once when the Secret reference or its access changes.
- With `app.security.networkPolicy.enabled` (the default) the reader reaches only DNS, discovery, and the TCP ports in `services.registry.egressPorts`: 443 for the registries and 6443 for the API server. Add your API server's port when it listens on another one (8443 on minikube), or Settings shows "error" for the reference, and the port of a registry that doesn't serve 443. The reader has no Valkey or NATS access.
- Those ports are open only outside `services.registry.clusterCIDRs`, so a registry that redirects the reader to an in-cluster address reaches no Telark or other in-cluster service. The default, `10.244.0.0/16` and `10.96.0.0/12`, is the pod and service CIDRs of kubeadm, kind and minikube: set your cluster's (EKS, GKE and AKS differ), and never one that holds the API server's endpoint address (`kubectl get endpointslices -n default -l kubernetes.io/service-name=kubernetes`), or Settings shows "error". A registry inside the cluster is then out of reach: read it through an address outside those CIDRs. An empty list keeps no address out. The same list bounds the Ollama pod's HTTPS egress for model pulls ([Analyzer runtime](#analyzer-runtime)).

## Image usage and version comparison

Discovery's leader also samples every container of a Deployment, StatefulSet or DaemonSet once a minute: CPU and memory from metrics-server, and network, storage and CPU throttling from each node's kubelet ([Kubelet reads](#kubelet-reads)). It keeps hourly and daily rollups per version (one container of one workload on one image digest) in Valkey. The compare view of an image puts two versions side by side from these rollups, and the analyzer's usage and version-change insights read them.

```sh
--set-string services.discovery.env.DISCOVERY_IMAGES_USAGE_SAMPLE_SEC=120 \
--set-string services.discovery.env.DISCOVERY_IMAGES_USAGE_MAX_SERIES=5000
```

- `DISCOVERY_IMAGES_USAGE_SAMPLE_SEC` (default 60) is the time between two samples, held between 30 and 600. `0` turns the sampler off: the compare view says so, and the usage insights (near limit, over- and under-provisioned, sustained load) and the three version-change insights stop firing.
- `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS` (default 14, held between 2 and 21) and `DISCOVERY_IMAGES_USAGE_DAILY_DAYS` (default 90, held between 7 and 365) are how long the hourly and daily rollups are kept. A version no pod has run for the hourly retention is dropped with all its rollups.
- `DISCOVERY_IMAGES_USAGE_MAX_SERIES` (default 2000, held between 100 and 20000) bounds the versions kept. One takes about 20 KB in Valkey at full retention, and up to 20 KB more for its kubelet readings. Past the bound new versions are not sampled, and the compare view says so.
- A verdict is given only for two versions the same workload ran: before and after a change, or side by side when both ran together for at least a day. It needs 24 hours of data on each side, reports a difference of at least 10% that is wider than the spread inside each version, and says "observed with", never "caused by". Its confidence drops when requests or limits, the replica count, a ConfigMap or Secret reference or an autoscaler also changed. Versions that only different workloads ran are shown as data, with no verdict.
- The first 10 minutes of a pod are left out. Without metrics-server the rollups hold restarts and OOM kills only.
- From the kubelets, per replica: bytes and packets received and sent per second and their ratio, network errors and drops, ephemeral and claim storage in use, read and write IOPS, the share of CPU periods throttled (containers with a CPU limit), and the page cache beside the working set. A hostNetwork pod is left out of the network numbers, since it would show its node's traffic. Where the runtime reports no IO operations, the compare view says "not reported by the runtime".
- From pod status and the kubelet's Events: the time from a pod's creation to its containers' start and to Ready, image pull times and sizes, and failed probes per pod-hour. From the rollups: the memory trend (a steady rise flags a likely leak), the hours of a rollout, whether it stalled and each return to the older version, and a right-sizing suggestion (requests from the p95 plus 20%, limits with 50%, and the idle cores and GiB it would free).
- Each version gets a health score from 0 to 100 over its last day, which the Images list (the lowest of a repository's versions), the image detail and the compare view show with the reasons that lowered it: OOM kills, restarts, memory near its limit or rising steadily, CPU throttling, failed probes, network errors, a slow start, ephemeral storage growth, a stalled rollout, requests far above use, and a regression a comparison observed, weighed by its confidence. A version needs 6 hours of samples for a score.
- The kubelet reads need `get` on `nodes/stats` and `nodes/metrics`, which the chart grants the ServiceAccount `telark-kubelet-reader-sa`, not discovery ([Kubelet reads](#kubelet-reads)). The rest reads what the inventory and the application metrics already read.

### Kubelet reads

Discovery reads `/stats/summary` and `/metrics/cadvisor` from each node's kubelet on port 10250, at the node address in the pod status. It never sends its own ServiceAccount token, which carries its cluster-wide rights: it requests a 10-minute token of `telark-kubelet-reader-sa`, a ServiceAccount whose only rights are `get` on `nodes/stats` and `nodes/metrics`, renews it before it expires, and sends only that (discovery's Role allows `create` on `serviceaccounts/token` for that one name). The kubelet checks that token for `get` on `nodes/stats` or `nodes/metrics`. Nothing gets `nodes/proxy`, and no read goes through the API server's node proxy. Discovery verifies each kubelet's serving certificate against the cluster CA, follows no redirect, caps every answer, gives up on a request after 10 seconds and on the whole round after half the sample interval, and leaves a node that fails out of that sample. The [security model](security/README.md#kubelet-reads) has the detail.

Where kubelets serve self-signed certificates (minikube, kind, kubeadm without `serverTLSBootstrap`), the reads fail and the compare view says the kubelet data is missing. There, and only there, turn the check off:

```sh
--set-string services.discovery.env.DISCOVERY_KUBELET_INSECURE_TLS=true
```

This is weaker: the kubelet reader's token then goes to whatever answers on a node's address, so anyone who can intercept that traffic can read every node's stats and metrics for up to 10 minutes. Prefer kubelet serving certificates the cluster CA signs (`serverTLSBootstrap: true` in the kubelet configuration, with their CSRs approved). Discovery logs a warning at start while the check is off.

The chart's NetworkPolicies restrict discovery's ingress only, so its egress to port 10250 needs no rule. A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.

## Monitoring (Prometheus)

No Telark service serves a Prometheus `/metrics` endpoint, so keep the ServiceMonitor off: it would scrape nothing. The chart can create one (Prometheus Operator) if the Prometheus Operator CRDs are already in the cluster (for example from kube-prometheus-stack):

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set monitoring.serviceMonitor.enabled=true \
  --set monitoring.serviceMonitor.labels.release=kube-prometheus-stack
```

Prometheus only picks up a ServiceMonitor whose labels match its `serviceMonitorSelector`, which is `release: <your-release>` for kube-prometheus-stack. Set `monitoring.serviceMonitor.labels.release` to your Prometheus release name, or Prometheus ignores the monitor without any error.

| Key | Default | Description |
|---|---|---|
| `monitoring.serviceMonitor.enabled` | `false` | Create the ServiceMonitor |
| `monitoring.serviceMonitor.labels` | `{}` | Labels matching Prometheus's `serviceMonitorSelector` (usually `release: <name>`) |
| `monitoring.serviceMonitor.path` | `/metrics` | Scrape path |
| `monitoring.serviceMonitor.interval` | `30s` | Scrape interval |

The monitor selects every Telark service (`app.kubernetes.io/part-of: telark`) on the `http` port. With [network policies](#network-policies) on, a Prometheus outside the namespace also needs an allow rule.

## Webhooks

The notifier sends events to endpoints you name, signed the [Standard Webhooks](https://www.standardwebhooks.com/) way: `rollback.completed`, `plan.approval.requested`, `plan.approval.decided` and `incident.critical` (a new Critical incident). Each event goes once to every target that lists its type, however many users see it in the bell. Role, group and enroll-link notifications stay in the bell, because they speak to one person and show account activity: a target that lists them fails the render.

```yaml
# webhooks.yaml, passed with -f on install and on every upgrade
app:
  webhooks:
    targets:
      - name: ops                        # [a-z0-9-], unique, shown in the notifier log
        url: https://hooks.example.com/telark
        secret: whsec_REPLACE_ME         # echo "whsec_$(openssl rand -base64 32)"
        events: [rollback.completed, plan.approval.requested, plan.approval.decided, incident.critical]
```

| Key | Description |
|---|---|
| `name` | Lowercase letters, digits and `-`, unique |
| `url` | `https` only, with no user or password in it |
| `secret` | `whsec_` and at least 32 base64 characters (24 random bytes); signs every delivery |
| `previousSecret` | Optional, while receivers move to a new `secret`: each delivery then carries a second signature |
| `events` | One or more of the four types above |
| `allowPrivate` | `true` lets the target be a private or cluster address (`*.svc`, `*.cluster.local`, single-label names, the private ranges below) and use `http` |

The chart renders the list into the Secret `telark-webhooks`. The notifier mounts it and re-reads it about a minute after a change, with no restart. A URL like Slack's is itself a credential, so keep targets out of values files in Git. For Argo CD, Flux or any cluster-less render, create the Secret yourself, key `targets.json` holding the same list as JSON:

```sh
cat > targets.json <<'EOF'
[{"name": "ops", "url": "https://hooks.example.com/telark", "secret": "whsec_REPLACE_ME", "events": ["incident.critical"]}]
EOF
kubectl create secret generic telark-webhook-targets -n telark --from-file=targets.json
```

```sh
--set app.webhooks.existingSecret=telark-webhook-targets
```

The notifier checks a Secret it didn't render the same way. One bad target refuses the whole file: the refusal is logged and the targets already running keep going.

**Payload.** A `POST` with `Content-Type: application/json` and `User-Agent: telark-webhooks/1`:

```json
{"version": 1, "id": "1792143000123-0", "type": "plan.approval.requested", "timestamp": "2026-10-16T09:30:00.123Z",
 "data": {"severity": "info", "title": "Protection plan awaiting approval", "message": "**Data freeze** was submitted for approval by admin.",
          "metadata": {"planId": "p-1", "planName": "Data freeze", "targetId": "p-1"}}}
```

`id` stays the same on every retry, and `timestamp` is when the event happened. `message` is the bell's text, with `**` around names. The `metadata` keys: `rollback.completed` has `applicationId`, `applicationName`, `status` (`success`, `failure` or `aborted`) and `targetId`; `plan.approval.requested` has `planId`, `planName` and `targetId`, and `plan.approval.decided` adds `decision`; `incident.critical` has `insightId` and `targetId`. Ignore fields you don't know: new fields and new types stay in version 1.

**Verify.** `webhook-id` carries `id`, `webhook-timestamp` the Unix seconds of the attempt, and `webhook-signature` `v1,` followed by the base64 HMAC-SHA256 of `<id>.<timestamp>.<body>`, keyed by the base64-decoded part of the secret. While `previousSecret` is set, a second `v1,` signature follows after a space. Refuse a timestamp more than 5 minutes off, and an `id` you already processed within those 5 minutes. Record an `id` only once you have processed its event: a retry that follows your own 5xx carries the same `id`, and must not be refused. The Standard Webhooks libraries check the signature and the timestamp. By hand, in Python:

```python
import base64, hashlib, hmac, time

def verified(secret: str, headers: dict, body: bytes) -> bool:
    msg_id, stamp = headers["webhook-id"], headers["webhook-timestamp"]
    if abs(time.time() - int(stamp)) > 300:
        return False
    key = base64.b64decode(secret.removeprefix("whsec_"))
    digest = hmac.new(key, f"{msg_id}.{stamp}.".encode() + body, hashlib.sha256).digest()
    expected = "v1," + base64.b64encode(digest).decode()
    return any(hmac.compare_digest(expected, sig) for sig in headers["webhook-signature"].split(" "))
```

**Retries.** A 2xx counts as delivered. A network error, a timeout (10 s per attempt), 408, 429 or a 5xx is retried, for 8 attempts in all: after 30 s, 2 min, 10 min, 30 min, 1 h, 2 h and 4 h (each ±10 %), about 8 h, and then the event is given up. `Retry-After` can push an attempt later, by 4 h at most. Any other status fails at once, a 3xx included: redirects are never followed. A delivery owed survives a notifier restart. The order isn't guaranteed, so sort by `timestamp`. The queue keeps the last 1,000 events, so a receiver that stays down that long loses the oldest ones it was owed.

**Log.** One line per attempt in the notifier log, with the target, event id and type, attempt, status, duration and outcome (`delivered`, `retry`, `failed`, `gave_up` or `dropped`), never the URL or a secret:

```sh
kubectl logs -n telark deploy/telark-notifier-service | grep 'webhook target='
```

**Addresses.** The notifier checks the address it actually dials, after DNS, so a name that resolves to a refused address is refused too. Loopback, link-local (169.254.0.0/16, with the cloud metadata address, and fe80::/10), multicast, broadcast and unspecified addresses are always refused. Private addresses (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10 and fc00::/7) need `allowPrivate: true`. No proxy from the environment is used. Egress from Telark pods is otherwise open ([Network policies](#network-policies)).

## Security and cluster integration

These settings have safe defaults. Read them before a production install.

### CRD write guard

Telark's custom resources (users, roles, sessions, passkeys) are its authorization data. The guard (`app.security.crdGuard`, a ValidatingAdmissionPolicy, on and enforcing by default) rejects writes to every `telark.io` resource and subresource, in every namespace, from anything but the owning service accounts (discovery may write only `applications/status`). One write passes it: the create of an `AuthRequest`, which its own always-on policy rules ([AuthRequest objects](#authrequest-objects)). A second policy does the same for the OIDC trust Secret `telark-oidc-trust-secret`. Both let anyone delete in a terminating namespace, so the namespace controller can empty it. Edit rights on another namespace therefore don't turn into Telark Admin. Rights on `telark` itself can: `helm upgrade`, `pods/exec`, Secret read and an allowlist entry each let their holder act as any Telark user ([Trust boundaries](security/README.md#trust-boundaries)).

- Emergency-access identities go in `app.security.crdGuard.extraAllowedUsers`, for example `--set 'app.security.crdGuard.extraAllowedUsers={system:serviceaccount:ops:emergency}'`.
- `--set app.security.crdGuard.enforce=false` only audits (logs and allows).
- `--set app.security.crdGuard.enabled=false` removes the guard; the install notes warn when it is off.

### Network policies

With `app.security.networkPolicy.enabled=true` (default) the chart renders ingress NetworkPolicies in the release namespace:

- A default deny for every Telark pod.
- The exporter, discovery, auth, analyzer and notifier APIs accept traffic only from Telark pods of the same release.
- The dashboard (`ui`) accepts traffic on its port from anywhere, because the ingress controller, Gateway or port-forward reaches it from outside the release.
- NATS accepts clients only from discovery and notifier on 4222, and serves no monitoring port.
- Valkey accepts clients only from pods labeled `telark-valkey-client` (the five services that use it), through its chart's own policy, and Ollama keeps its own too. Egress is not restricted: the services talk to the Kubernetes API, the OIDC issuer and each other.

NetworkPolicies do nothing without a CNI that enforces them (Calico, Cilium, a cloud provider's policy add-on). Check yours before relying on them.

A Prometheus outside the namespace needs its own allow rule to scrape `/metrics` (policies add up):

```sh
kubectl apply -n telark -f - <<'YAML'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: telark-allow-prometheus
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/name: telark
  policyTypes: [Ingress]
  ingress:
    - from:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: monitoring
      ports:
        - port: http
YAML
```

### Exec into Telark pods

A shell in a Telark pod holds what the pod holds: its ServiceAccount token, which the other services accept as that service, its signing key and its memory. So the always-on admission policy `telark-pod-exec` refuses `kubectl exec`, `kubectl attach` and `kubectl debug` (an ephemeral container) on every pod of the release namespace, Valkey, NATS, Kyverno and Ollama included, cluster admins included, unless your Kubernetes username is in `app.security.exec.allowedUsers`. The list is empty by default, and names match exactly:

```sh
--set 'app.security.exec.allowedUsers={ops@example.com}'
```

`kubectl logs` and `kubectl port-forward` are not affected. A second policy, `telark-service-account-token`, refuses `kubectl create token` for the Telark ServiceAccounts to everyone: only the kubelet gets their tokens, for the pods it runs ([security model](security/README.md#kubernetes-privileges)).

### Valkey users and TLS

Valkey is the store the services share for locks, queues, caches, insights and notifications. The env vars that point the services at it keep their `REDIS_*` names, since the protocol is the same.

**Users.** Each service signs in as its own Valkey user (`auth`, `discovery`, `exporter`, `notifier`, `analyzer`), and `valkey.auth.aclUsers.<service>.permissions` lists what it may do: every command except the `@admin` and `@dangerous` categories (so no `CONFIG`, `ACL`, `FLUSHALL` or `KEYS`), no pub/sub channel, and only the key prefixes that service owns. The user `default` can only answer the pod's probes. A service that reaches for another service's key gets `NOPERM`, and Valkey records it in its ACL log. No bundled user may read that log, so add one that can do nothing else, then read it:

```sh
--set-string 'valkey.auth.aclUsers.audit.permissions=resetchannels -@all +acl|log'
```

The command execs into Valkey's pod, so your username needs to be in [`app.security.exec.allowedUsers`](#exec-into-telark-pods):

```sh
kubectl exec -n telark deploy/telark-valkey -- valkey-cli --no-auth-warning --user audit \
  --pass "$(kubectl get secret telark-valkey-users -n telark -o jsonpath='{.data.audit}' | base64 -d)" acl log
```

The chart adds the new user's password to its Secret. Valkey restarts to take a new user and keeps the log in memory only, so the log starts empty after it. The passwords live in the Secret `telark-valkey-users`, one key per user, and each service mounts only its own. A service you add under `services` with `useRedis` needs a user of the same name, or the render fails. The [security model](security/README.md#valkey) has the key map.

**TLS** is off by default. Turn it on with a Secret that holds `tls.crt`, `tls.key` and `ca.crt`:

```sh
--set valkey.tls.enabled=true --set valkey.tls.existingSecret=telark-valkey-tls
```

- With cert-manager in the cluster, `--set app.security.valkeyTLS.certManager.enabled=true` fills that Secret: the chart renders a self-signed CA with a ten-year life and a server certificate renewed every 60 days (`duration` 2160h, `renewBefore` 720h). To sign with a CA of your own, name it: `--set app.security.valkeyTLS.certManager.issuerRef.name=<issuer> --set app.security.valkeyTLS.certManager.issuerRef.kind=ClusterIssuer`. The issuer has to put its CA in the Secret's `ca.crt`, which an ACME issuer doesn't.
- With a Secret you fill yourself, the certificate must name the host the services dial, `telark-valkey`, and `localhost` for the pod's own probes.
- Valkey then serves TLS only on 6379 and re-reads the files every hour (`tls-auto-reload-interval` in `valkey.extraConfig`), so a renewed certificate needs no restart. The services verify the server against `ca.crt`, mounted without the key, and read it once at start: after you replace the CA itself, restart them (`kubectl rollout restart deployment -n telark`).
- Clients present no certificate: the user and password stay the sign-in.

### Policy engine fail-open

`kyverno.features.forceFailurePolicyIgnore.enabled=true` (default) makes every Kyverno webhook `failurePolicy: Ignore`. While the admission controller is down, rolling out or timing out, the API server admits every request, including ones an `enforce` protection plan would reject. Workloads stay deployable when Kyverno is unhealthy, and enforcement is best-effort.

For strict enforcement turn it off:

```sh
--set kyverno.features.forceFailurePolicyIgnore.enabled=false
```

Fail-closed means an unavailable Kyverno blocks writes to everything its webhooks match, so keep its two admission replicas and its disruption budget.

With your own Kyverno (`kyverno.enabled=false`), this key doesn't apply: plan policies (`NamespacedValidatingPolicy`) set no `failurePolicy`, so they fail closed unless your Kyverno runs with `forceFailurePolicyIgnore`.

### Last-modified annotations

A Kyverno `MutatingPolicy` stamps `telark.io/last-modified-{by,at,operation}` on the kinds discovery tracks (Deployments, StatefulSets, DaemonSets, Jobs, CronJobs, ConfigMaps, Services, PVCs, ServiceAccounts, Ingresses, NetworkPolicies, HPAs, VPAs), outside `telark`, `kyverno` and the system namespaces. Change history uses them to name who made a change.

- Secrets are not stamped, so history does not name who changed a Secret.
- The policy renders only when the Kyverno `MutatingPolicy` API (`policies.kyverno.io/v1`) already exists, which on a first install it does not. Run `helm upgrade` once after the first install, with the same flags, to add it. Changes made before that carry no author.
- 0.1.x installed it as a `ClusterPolicy` of the same name, which the upgrade leaves in place: delete it yourself ([0.2.0 upgrade notes](#upgrade-notes)).
- With your own Kyverno (`kyverno.enabled=false`) the chart does not install the policy, so history names no author.

### GitOps (cluster-less renders)

The chart generates the two signing keys (auth's and the events'), the two NATS users' passwords and the six Valkey users' passwords on install and reads them back on upgrade with `lookup`. Argo CD, Flux and other `helm template` pipelines render without a cluster, so `lookup` returns nothing and every sync would produce new values: pods that restart on a new key or password lose what the old one signed or can no longer reach their peers. Create the Secrets yourself and point the chart at them:

```sh
kubectl create secret generic telark-auth-key -n telark --from-literal=key="$(openssl rand -hex 32)"
kubectl create secret generic telark-events-key -n telark --from-literal=key="$(openssl rand -hex 32)"
kubectl create secret generic telark-nats-publisher -n telark \
  --from-literal=username=publisher --from-literal=password="$(openssl rand -hex 24)"
kubectl create secret generic telark-nats-consumer -n telark \
  --from-literal=username=consumer --from-literal=password="$(openssl rand -hex 24)"
kubectl create secret generic telark-gitops-valkey-users -n telark \
  --from-literal=default="$(openssl rand -hex 24)" --from-literal=auth="$(openssl rand -hex 24)" \
  --from-literal=discovery="$(openssl rand -hex 24)" --from-literal=exporter="$(openssl rand -hex 24)" \
  --from-literal=notifier="$(openssl rand -hex 24)" --from-literal=analyzer="$(openssl rand -hex 24)"
```

```sh
--set app.security.signingKeys.auth=telark-auth-key \
--set app.security.signingKeys.events=telark-events-key \
--set nats.existingSecrets.publisher=telark-nats-publisher \
--set nats.existingSecrets.consumer=telark-nats-consumer \
--set valkey.auth.usersExistingSecret=telark-gitops-valkey-users
```

The Valkey Secret holds one key per user of `valkey.auth.aclUsers`. A Secret of the default name `telark-valkey-users` needs no flag, but then the chart renders its own on top: give yours another name.

The OIDC trust Secret (the optional Google JWK set, key `googleJwkJson`) is rendered the same way, so every sync would empty it. Create it yourself and point the chart at it. The exporter updates it when the bootstrap admin saves the JWK set in the dashboard (saving `googleJwkJson: ""` clears it), and the CRD write guard and the exporter's RBAC cover the name you pass:

```sh
kubectl create secret generic telark-oidc-trust -n telark --from-literal=googleJwkJson=''
```

```sh
--set app.auth.oidc.existingSecret=telark-oidc-trust
```

The generated Secrets carry `helm.sh/resource-policy: keep`, so an uninstall never drops them.

Argo CD runs Helm's pre-install and pre-upgrade hooks as PreSync hooks on every sync. With the bundled Kyverno, one of them is the Job `telark-kyverno-check-legacy-policies` (image `kyverno/kyverno-cli`), which fails the sync while any legacy `kyverno.io` policy exists ([0.3.0 notes](#upgrade-notes)). `--set kyverno.upgrade.legacyPolicyCheck.enabled=false` turns it off.

### metrics-server kubelet TLS

The bundled metrics-server verifies kubelet serving certificates. Where kubelets use self-signed certificates (kind, minikube, some bare-metal installs) it cannot scrape, and HPAs stay at `<unknown>`. There, and only there, add the flag:

```sh
--set 'metrics-server.args={--kubelet-insecure-tls}'
```

### CORS

No API service sends CORS headers unless its `CORS_ALLOWED_ORIGINS` env var (`services.{exporter,discovery,auth,analyzer}.env`) lists the browser origins allowed to call it directly (comma-separated exact origins; an entry holding `*` is ignored, because credentials are allowed). The dashboard reaches every API through its own nginx proxy on the same origin, so installs leave them empty. For UI development against a port-forwarded cluster, set `http://localhost:3000` on all four (`charts/telark/values.dev.yaml` does): the services then allow credentials, which carry the session cookie across the ports, and the `X-Requested-With` header the dashboard sends.

### Sign-in rate limits

Auth limits the four sign-in starts anyone can call without a session: passkey sign-in, passkey registration, the auth request approval and the Google sign-in nonce. In each one-minute window, a client gets `RATE_LIMIT_PER_CLIENT` starts on each of them (default 30), and all clients together `RATE_LIMIT_GLOBAL` (default 3000). Past either limit, auth answers 429 with `Retry-After: 60` and the message "too many attempts right now: wait a minute, then try again". The finishes, logout and every other route are not limited, and while Redis is down the starts go through.

Auth finds the client in `X-Forwarded-For`. The dashboard's nginx appends the address it got the request from, and every proxy in front of it appends one more, so auth takes the entry `RATE_LIMIT_TRUSTED_HOPS` from the right and ignores what the client wrote to the left of it; an IPv6 client counts per /64. The chart sets 1 with `ingress.enabled` or `gateway.enabled`, else 0. Set it yourself when your path differs:

- Another L7 proxy or cloud load balancer in front of the ingress controller or gateway adds a hop: `--set services.auth.env.RATE_LIMIT_TRUSTED_HOPS=2`.
- NodePort or LoadBalancer: keep 0, and keep the client's address on the `ui` Service, or every client counts as the node that forwarded it. The same goes for your ingress controller's own Service.

  ```sh
  kubectl patch svc -n telark telark-ui-service -p '{"spec":{"externalTrafficPolicy":"Local"}}'
  ```

A wrong hop count weakens only the per-client limit: too high trusts an address the client wrote, too low counts a proxy as the client. The per-route limit holds either way, and a flood from many addresses can hold a start at it, so sign-in waits for the next minute while the flood lasts.

## Upgrade

Back up first. After an upgrade that ran a migration step, `helm rollback` to the previous release still works, but an exporter two or more releases older refuses to start on the data, so the way back that far is the backup. Take an etcd snapshot (`etcdctl snapshot save`) where you run the control plane yourself, or a [Velero](https://velero.io/) backup of the namespace:

```sh
velero backup create telark-before-upgrade --include-namespaces telark --wait
```

Telark keeps state in `.status` (plan phases and approvals, application history, the migration record), and a Velero restore leaves it out unless it names those resources: `--status-include-resources applications.telark.io,protectionplans.telark.io,telarkconfigs.telark.io`.

Restore into a namespace without Telark, then install the Telark version the backup came from:

```sh
velero restore create telark-restore --from-backup telark-before-upgrade \
  --status-include-resources applications.telark.io,protectionplans.telark.io,telarkconfigs.telark.io \
  --exclude-resources authrequests.telark.io,sessions.telark.io --wait
```

Leave out `AuthRequest` and `Session` objects, as above. A restored `AuthRequest` comes back without its status, so auth runs it again, and a restored `telark auth reset` removes the bootstrap account's passkeys once more. A restored `Session` brings back a session that was signed out, so everyone signs in again after a restore. An open recovery or replacement request is kept in the `TelarkConfig` status and doesn't need its `AuthRequest`: `telark auth enroll` continues it.

Into an installed release, uninstall first. The policy `telark-bootstrap-anchor` lets only the exporter change `status.bootstrap` or delete the `TelarkConfig`, with no exception for a restore, so Velero's write of the `TelarkConfig` status is refused, none of that status is restored (the migration record included), and the restore ends `PartiallyFailed`. Velero also skips a `TelarkConfig` that still exists, and its newer anchor and migration record don't match the restored data. The uninstall removes the policy, and deleting the namespace removes the `TelarkConfig`:

```sh
telark uninstall
kubectl delete namespace telark
```

Then restore and install as above. With the [CRD write guard](#crd-write-guard) on, Velero's creates in a namespace where Telark runs also need its ServiceAccount in `app.security.crdGuard.extraAllowedUsers`.

After any restore, the bootstrap account's anchor is the one in the backup: a passkey of that account deleted since the backup is trusted and stored again. Delete each of them again, or run `telark auth reset` and enroll again ([Recovery requests](#recovery-requests)).

Read the [upgrade notes](#upgrade-notes) of every version between yours and the target, then upgrade:

```sh
helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark \
  --set app.mode=<mode>
```

Pass the same `--set` and `-f` flags you used at install: Helm does not remember them across upgrades.

- **CRDs.** The chart upgrades the CRDs with the app. CRDs managed out of band (`crds.enabled=false`): upgrade `telark-crds` before `telark` ([chart README](../charts/telark/README.md#upgrade-order)).
- **Migrations.** Before it serves, the new exporter runs the migration steps the upgrade notes list and records the last one in the `TelarkConfig` status ([Migrations](CRDS.md#migrations)). A failed step stops the exporter, which retries it on every restart; its log names the step (`kubectl logs -n telark deploy/telark-exporter-service`). After an upgrade that ran a step, `helm rollback` to the previous release still works: its exporter lowers the record to its own last step and logs `lowered the record`, and the next upgrade runs the newer steps again. To go back further, restore the backup.
- **Rolling back to an install revision of 0.1.0 to 0.2.3.** Those charts created the exporter claims without a class, the API server filled in the default, and every upgrade since writes it into its revision. A rollback to such an install revision would remove the class, which Kubernetes forbids on a bound claim: it fails with `PersistentVolumeClaim "telark-exporter-snapshots-pvc" is invalid: spec: Forbidden: spec is immutable`, and the same for the reports claim. Everything else the install revision holds rolls back and no data is lost, but the release stays `failed`, and Helm deletes nothing a later revision added: after a rollback from 0.3.0, Valkey (the Deployment `telark-valkey`) and the NATS server StatefulSet (`telark-nats-server`) keep running, also through an upgrade back to the version you rolled back to. The next `telark upgrade` stops that Valkey before it copies the keys again. Roll back to a revision an upgrade made instead (`helm history telark -n telark` lists them), or upgrade again to the version you rolled back to, which ends `deployed`. Install revisions from 0.3.0 on name the class and roll back cleanly.
- **NATS and Valkey volume sizes.** Kubernetes cannot change a StatefulSet's volume size, so an upgrade that changes `nats.config.jetstream.fileStore.pvc.size` stops and prints a command to run once, `kubectl delete statefulset -n telark telark-nats-server --cascade=orphan`. The pod, claim and data stay, the claim keeps its size, and the next upgrade re-creates the StatefulSet. To skip the step, keep the installed size on every upgrade. Valkey's claim can grow where its storage class allows it, and an upgrade that asks for less than the claim has (`valkey.persistence.size`) stops. Cluster-less renders cannot check the live size, so run the command before the sync ([GitOps](#gitops-cluster-less-renders)).
- **Ollama volume size.** Kubernetes never shrinks a claim, so an upgrade that asks for a smaller `ollama.persistentVolume.size` stops and names the size to keep on every upgrade.
- **Turning on `vpa.enabled` later.** Helm installs a subchart's CRDs only on `helm install`, so an upgrade that sets `vpa.enabled=true` starts the VPA operator without its CRDs, and no service gets a VerticalPodAutoscaler. Apply the CRDs of the bundled VPA chart (the `vpa` version in `charts/telark/Chart.yaml`) first; the upgrade then creates the VPAs too:

  ```sh
  helm pull vpa --repo https://charts.fairwinds.com/stable --version 5.1.0 --untar --untardir /tmp/telark-vpa
  kubectl apply --server-side -f /tmp/telark-vpa/vpa/crds/
  ```

### Upgrade notes

Each minor version lists here the CRD schema changes and the exporter migration steps it brings ([schema rules](CRDS.md#schema-changes-across-releases)). A version not listed changes neither.

- **0.3.0**: a new CRD, `AuthRequest` (`authrequests.telark.io`), and break-glass is now called auth everywhere. `TelarkConfig` gets `spec.authAlerts.notifyAdmins` in place of `spec.breakGlassAlerts.notifyAdmins`, and the optional `status.bootstrap.requests[].requestedBy`, the Kubernetes user who opened the request (empty on a request opened before the upgrade). No migration step.
  - CRDs managed out of band (`crds.enabled=false`): upgrade `telark-crds` before `telark`, as always. Until the new CRD is there, `telark auth enroll` has nothing to create. On the older `TelarkConfig` schema the API server drops `status.bootstrap.passkeys`, `generation` and `freeze`, so the exporter logs a warning at each start and a recovery stops with "upgrade the telark-crds chart first"; on the older `AuthRequest` schema, `telark auth reset` can't reset, since it has no `spec.reset`: the command stops before it creates anything and says so.
  - The upgrade creates the ValidatingAdmissionPolicy `telark-auth-request` with its binding `telark-auth-request-binding`, the ClusterRole `telark-auth` and, once `app.auth.request.subjects` is set, the RoleBinding `telark-auth`. The exporter's Role gains `authrequests` and `authrequests/status`, the CRD guard lets the create of an `AuthRequest` through, and the exporter gets `AUTH_REQUEST_RETENTION_DAYS` (`"30"`), the age at which it deletes `AuthRequest` objects ([AuthRequest objects](#authrequest-objects)).
  - `kubectl exec … ./main break-glass` is gone: `telark auth enroll` enrolls and recovers the bootstrap admin ([First admin](#2-first-admin)). Install the [CLI](CLI.md) and grant the permission (`app.auth.request.subjects`) before you need it. A cluster admin can run it without the grant.
  - `./main backfill-finalizers` is gone from the auth image too, with `BACKFILL_BATCH_SIZE` and `BACKFILL_BATCH_PAUSE_MS`: auth's cleanup sweep restores a missing cleanup finalizer on users, groups and roles within a minute. The chart's uninstall hook that cleared those finalizers is gone too, with its two Jobs, ServiceAccount, Role and RoleBinding (`telark-uninstall-finalizers`, `telark-uninstall-stop-auth`): [`telark uninstall`](CLI.md#telark-uninstall) clears them once the release is removed, and a plain `helm uninstall` leaves them for the kubectl command under [Uninstall](#uninstall).
  - The bundled policy engine's uninstall hook `telark-kyverno-webhook-cleanup` now runs under its own ServiceAccount, with a Role, a ClusterRole and their bindings of the same name that exist only while an uninstall runs; they may delete Kyverno's four controller Deployments and Kyverno 1.20's webhook configurations, by name, and nothing else. Helm 3.18 and older keep the five objects after a failed hook: run the uninstall again, which removes them once the hook passes. The Job deletes Kyverno's Deployments instead of scaling them to 0, then its webhooks. The upgrade removes the Role and RoleBinding `telark-kyverno-scale`, which granted Kyverno's own account the scale. A release whose policy engine never came up now uninstalls, where the hook used to wait for Kyverno's account until Helm's timeout.
  - The hook finds the bundled policy engine by its default names in the release namespace, so the chart now refuses `kyverno.nameOverride`, `kyverno.fullnameOverride` and `kyverno.namespaceOverride`: an upgrade of a release that sets one of them stops until you remove it, as in `--set kyverno.nameOverride=null`.
  - The exporter image runs no subcommand anymore. `migrate-storage` and the init container that ran it are gone: when `app.persistence.storageClass` or the replica count moves the exporter to new claims, `telark upgrade` copies the data with a one-off Job before it upgrades, and a plain `helm upgrade` leaves the copy to you ([Exporter storage](#exporter-storage)). Let a storage move started on 0.2.x finish before this upgrade.
  - Ollama, the bundled model runtime, is off by default (`ollama.enabled=false`). `telark upgrade` keeps it on a release that runs it from the old default and says so, in `--dry-run` too. A plain `helm upgrade` removes it unless you pass `--set ollama.enabled=true`; its model volume is kept, so turning it on again reuses the models. Insights keeps working without it, on its rules.
  - The bundled Ollama moves from 0.17.7 to 0.40.17 (subchart 1.50.0 → 1.96.0), which runs llama.cpp's `llama-server`. The chart's Ollama values render the same objects, and the models on the kept volume load with the same ID. Ollama's [0.40.2 notes](https://github.com/ollama/ollama/releases/tag/v0.40.2) say a model pulled by an older version may be converted at its first load, with the original kept on the volume as a backup until you delete it.
  - A fresh install seeds `granite4:350m-h` (366 MB) as the analyzer's model, in place of `granite4:350m`. An existing `TelarkConfig` keeps its model, and `granite4:350m` stays in the catalog.
  - A recovery or replacement request that is open at upgrade time survives the upgrade: `telark auth enroll` continues it.
  - `TelarkConfig` gets `status.bootstrap.passkeys` (the anchor), `status.bootstrap.generation` and `status.bootstrap.freeze`, all optional and written only by the exporter. Its first 0.3.0 start copies the pinned bootstrap account's passkeys into the anchor. The new ValidatingAdmissionPolicy `telark-bootstrap-anchor`, with its binding `telark-bootstrap-anchor-binding`, lets only the exporter's ServiceAccount change `status.bootstrap` or delete the `TelarkConfig`, with the CRD guard on or off. A `kubectl delete` of the `TelarkConfig` answers Forbidden while the release is installed ([Full teardown](#full-teardown)).
  - A recovery no longer waits about 45 seconds before its link: the exporter freezes the bootstrap account in `TelarkConfig` and refuses every passkey, session or sign-in write that began before the freeze. The Redis key `auth:webauthn:frozen:<user>` is gone. While the upgrade rolls out, an auth pod from 0.2.x knows of no freeze, so the exporter refuses its writes on the bootstrap account during a recovery and for 45 seconds after one: sign in again. A sign-in or registration begun on an old auth pod and finished on a new one starts again too. After a rollback, 0.2.x ignores the new fields and freezes in Redis as before, and a recovery the rollback cut ends `Failed`: run `telark auth enroll` again.
  - The exporter now checks the bootstrap account's passkeys against the anchor itself ([security model](security/README.md#users-groups-roles-and-the-bootstrap-admin)): a session of that account needs the proof of its sign-in, kept in the new optional `Session` field `spec.proof`; an approval needs an anchored passkey's assertion; and once the anchor holds a passkey, a new passkey is saved only when one the account already has confirms it ([First admin](#2-first-admin)). What that changes at the upgrade:
    - CRDs managed out of band: without the new `Session` schema the API server drops `spec.proof`, and every sign-in of the bootstrap account fails, so upgrade `telark-crds` first.
    - The bootstrap account's sessions from before the upgrade end: sign in again. They stay in its list of sessions until they expire.
    - While the upgrade rolls out, an auth pod from 0.2.x sends no proof: the new exporter refuses its bootstrap sign-in, which fails (try again), its approval of a request, and its passkey create for the bootstrap account (409). Other accounts are not affected.
    - Adding a passkey to the bootstrap account needs the 0.3.0 dashboard, which asks for the confirmation: an older one can't add it. The chart upgrades both together.
    - A passkey the bootstrap account adds while a rollback to 0.2.x runs doesn't join the anchor when you upgrade again, since the exporter fills only an empty anchor, so it can't sign in: sign in with another passkey, delete it and add it again.
    - After a replacement completes, the new bootstrap account's existing sessions end, and it signs in again.
    - A rollback to 0.2.x leaves `spec.proof` in stored sessions, which 0.2.x ignores.
    - The exporter also holds a bootstrap session to auth's session lifetime, `services.auth.env.SESSION_EXPIRY` (24 hours by default), which the chart now passes to the exporter as its own `SESSION_EXPIRY`: a session that lasts longer, or starts ahead of the exporter's clock, isn't opened, and ends at its next request. Lowering the value ends the bootstrap account's longer sessions at once, while other accounts keep theirs until they expire. Set the value under auth only, so both services read the same one.
    - A `--reuse-values` upgrade keeps the old chart's exporter variables, without `SESSION_EXPIRY`, so the exporter uses 24 hours. If auth's value is above 24, every bootstrap sign-in is refused (403) until the exporter gets the key: upgrade with `--reset-then-reuse-values` or your full values.
  - `app.auth.bootstrap.deviceBoundOnly` is new and off: turned on, the bootstrap account takes only passkeys that can't be synced ([Device-bound bootstrap passkeys](#device-bound-bootstrap-passkeys)). The exporter gets `BOOTSTRAP_DEVICE_BOUND_ONLY`.
  - `TelarkConfig` `status.bootstrap.passkeys[].addedBy` takes the new value `co-sign`, and `AuthRequest` gets the optional `status.resetAt`, the exporter's mark of the reset it ran for the object: it never resets on that object again, so a reset that failed after the mark ends `Failed` and needs a new `telark auth reset`. The command now asks for confirmation: pass `-y` in a script.
  - Each service proves who it is with a token of its own ServiceAccount, and the shared service token is gone at once, with no release that accepts both ([security model](security/README.md#service-identities)):
    - The chart no longer renders the Secret `telark-service-token-secret` or sets `TELARK_SERVICE_TOKEN`. Every Telark service pod but ui mounts a token for the audience `telark`, and the exporter and discovery check it with the API server. The upgrade creates the ClusterRoleBinding `telark-exporter-service-auth-delegator` to `system:auth-delegator`, which only reviews tokens, adds `create` on `tokenreviews` to discovery's ClusterRole, and sets `TELARK_SERVICE_CALLERS` on the exporter and discovery.
    - Values that set `app.security.serviceToken` fail the schema: remove them from your values file, or pass `--set app.security.serviceToken=null` to `telark upgrade` for a release that stores them. The pre-0.2.0 `app.serviceToken` is ignored. GitOps renders name two Secrets of their own instead ([GitOps](#gitops-cluster-less-renders)).
    - The old Secret carries `helm.sh/resource-policy: keep` and stays, unused. Delete it with `kubectl delete secret telark-service-token-secret -n telark`; a rollback to 0.2.x generates a new one.
    - Old and new pods can't call each other. While both run, an old pod's calls to the new exporter answer 401, and so do a new pod's calls to an exporter or discovery pod of 0.2.x still running. Both end when the rollout does. A sign-in, a dashboard action or `telark auth enroll` in that minute or two can fail: try again once every pod runs 0.3.0. `telark upgrade`, and the copy steps a plain `helm upgrade` needs (the Valkey bullet below), stop these services before the new pods start, so the calls overlap only when the services keep running through the upgrade, as with `app.upgrade.startValkeyEmpty=true`.
    - Auth's Redis entries and the webhook events the exporter queues are signed with new keys, in the Secrets `telark-auth-signing-key` and `telark-events-signing-key`, which an uninstall keeps. Nothing signed before the upgrade verifies after it: enrollment links and invites stop working, so issue them again; a sign-in, registration or pending self-registration open across the upgrade starts over; and webhook events queued but not delivered are dropped.
    - An install that gives two Telark services one ServiceAccount (`services.<svc>.serviceAccount.name`) no longer starts: the exporter and discovery refuse a ServiceAccount listed for two services. Give each service its own.
  - `kubectl exec`, `kubectl attach` and `kubectl debug` on the pods of the release namespace are refused unless your username is in `app.security.exec.allowedUsers`, empty by default, and `kubectl create token` for a Telark ServiceAccount is refused to everyone ([Exec into Telark pods](#exec-into-telark-pods)). The upgrade creates the ValidatingAdmissionPolicies `telark-pod-exec` and `telark-service-account-token` with their bindings. `kubectl logs` and `kubectl port-forward` work as before.
  - `telark auth reset` is new: the cluster owner's reset of the bootstrap account, with no request and no wait ([Recovery requests](#recovery-requests)). It sets the new optional field `spec.reset` of `AuthRequest`, which the policy `telark-auth-request` admits only from someone who may create `authrequests/reset`. The upgrade creates the ClusterRole `telark-auth-reset` for that right and binds it to nobody. It replaces the `kubectl patch` of `status.bootstrap.pinnedAt` the 0.2.x docs gave, which the policy `telark-bootstrap-anchor` now refuses.
  - The image inventory is new ([Image inventory](#image-inventory)) and changes no CRD:
    - The built-in roles gain the `images` scope when the exporter starts. A custom role doesn't: its users see a no-permission page under Images until an admin adds the scope to the role.
    - Discovery's Valkey user gains `~images:*` and the analyzer's the read-only `%R~images:*`. If you set `valkey.auth.aclUsers` yourself, add both, or discovery's passes fail with `NOPERM` and the image insights stay off. Valkey restarts to load the new rules.
    - A `--reuse-values` upgrade keeps the old users without these rules: upgrade with `--reset-then-reuse-values` or your full values.
  - Registry metadata is new ([Registry metadata](#registry-metadata)):
    - The upgrade adds the Deployment `telark-registry-reader`, its ServiceAccount `telark-registry-reader-sa` with no role, and the NetworkPolicy `telark-registry-reader`, which opens egress on `services.registry.egressPorts` (443 and 6443). Set `services.registry.enabled=false` to keep the cluster without them. Its pod adds the shared requests of one more service: the CLI's capacity check counts it.
    - `TelarkConfig` gains the optional `spec.images.registrySecret` (`namespace`, `name`), and `User` the optional `spec.settings.imagesView` (`packages` or `ledger`). No migration: both are unset until someone sets them. Upgrade the `telark-crds` chart first, as for any CRD change. After a rollback to 0.2.x the older schema drops both on the next write, and the Images list opens as cards.
    - Discovery's `TELARK_SERVICE_CALLERS` gains the reader, and a disabled service is no longer listed. A `--reuse-values` upgrade lacks `services.registry` and fails to render: use `--reset-then-reuse-values` or your full values.
  - Image usage rollups and the version comparison are new ([Image usage and version comparison](#image-usage-and-version-comparison)). They change no CRD and no permission, and their keys sit under the same `images:*` rules. The analyzer's usage insights now read these rollups, one sample per hour, so they need at least 13 hours after the upgrade before they fire again, and they stay silent while the sampler is off. The analyzer no longer writes the Valkey hash `analyzer:usage`, which you may delete.
  - A workload's CPU and memory usage now comes from the pods its full selector lists and it controls, no longer from pods matched by name. Workloads whose pods were missed (coredns, Kyverno) now show usage, and one whose name starts another's (`web` and `web-api`) no longer counts the other's pods, so its numbers can drop.
  - What the rename moved, and what to do:
    - **Chart:** `app.security.breakGlass.waitHours` → `app.auth.request.waitHours`. `telark upgrade` moves the value a release still stores to the new key, drops the old block and says so, in `--dry-run` too ([CLI](CLI.md#telark-upgrade)). A values file that still sets the old key fails `helm upgrade`, and `telark upgrade -f`, with a schema error that names it, so move it first. An override of `services.auth.env.BREAK_GLASS_WAIT_HOURS` or `services.exporter.env.BREAK_GLASS_WAIT_HOURS` becomes `AUTH_REQUEST_WAIT_HOURS`.
    - **TelarkConfig:** `spec.breakGlassAlerts.notifyAdmins` → `spec.authAlerts.notifyAdmins`. The setting doesn't carry over: the API server drops the old field with the 0.3.0 CRD, so the alerts are on again, the default. If you had turned them off, turn them off again in Settings → Authentication after the upgrade. A rollback to 0.2.3 resets it the same way.
    - **API:** `/api/v1/auth/break-glass-alerts` → `/api/v1/auth/alerts`.
    - **Dashboard:** the approval page moves from `/break-glass` to `/auth/request`, "Break-glass alerts" becomes "Auth alerts" and the "Break-glass requests" card "Auth requests". An approval link sent before the upgrade no longer opens: `telark auth enroll` continues the request and prints the new link.
    - **Logs and notices:** they say "auth request" where they said "break-glass request", and the exporter's line for each request change and the "opened" notices now name the Kubernetes user who opened it.
  - Telark now needs Kubernetes 1.34 or newer, the oldest release Kyverno 1.20 supports, where 0.2.x ran on 1.30 and newer. The chart's `kubeVersion` is `>=1.34.0-0`, so on 1.33 or older `telark upgrade` and `helm upgrade` stop with Helm's `chart requires kubeVersion` error, and `telark check --pre` fails. Upgrade the cluster to 1.34 first, while 0.2.x still runs (its Kyverno 1.19 supports 1.33 to 1.36). A cluster-less `helm template` checks the floor against the Kubernetes version its Helm binary was built with, so an older Helm refuses the chart: pass `--kube-version`.
  - The bundled Kyverno moves from 1.19.2 to 1.20.0 (chart 3.10.0), which supports Kubernetes 1.34 to 1.37 (1.19 covered 1.33 to 1.36). Kyverno 1.20 no longer runs the legacy `kyverno.io` kinds (`ClusterPolicy`, `Policy`, `CleanupPolicy`, `ClusterCleanupPolicy`, `PolicyException`), and its chart refuses the install or upgrade while any of them exists, listing what it found. Telark has created none since 0.2.0, but an install that started on 0.1.x can still hold its old ones ([0.2.0 notes](#upgrade-notes)). From 0.1.x, upgrade to 0.2.3 first and wait until every active plan reads Healthy: on 0.1.x those policies are what enforces the plans, and its discovery recreates a deleted one within about a minute. Then delete them before the upgrade:

    ```sh
    kubectl delete policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
    kubectl delete clusterpolicies.kyverno.io telark-inject-modifier --ignore-not-found
    ```

    - Legacy policies of your own stop enforcing under 1.20: migrate them to the `policies.kyverno.io` kinds first ([Kyverno's guide](https://kyverno.io/docs/guides/migration-to-cel/)), or accept that with `--set kyverno.upgrade.acknowledgeLegacyPoliciesNotEnforced=true`. Kyverno 1.20 also refuses to create or update them (reading, listing and deleting still work), so a GitOps app or script that still applies them fails after the upgrade.
    - The chart checks twice: when it renders, which cluster-less renders skip, and in the pre-install and pre-upgrade hook Job `telark-kyverno-check-legacy-policies`. That Job runs `kyverno/kyverno-cli`, the image Kyverno's post-upgrade hook already ran, so air-gapped clusters need it for installs too.
    - Plan reports name a decision's rule `validation`, the name Kyverno 1.20 gives every CEL validation, where 1.19 left it empty. A run that spans the upgrade counts each policy's decisions under both.
    - An uninstall now leaves the five legacy `kyverno.io` CRDs in place ([Full teardown](#full-teardown)).
  - NATS moves from Bitnami's chart to the official NATS chart (`nats` 2.15.3 from nats-io/k8s) and keeps its image, `docker.io/nats:2.12.15-scratch`, and its ServiceAccount `telark-nats`. Unless your values set keys of Bitnami's chart (below), nothing to do before the upgrade: it starts a new StatefulSet `telark-nats-server` on a new claim, `telark-nats-js-telark-nats-server-0`, and removes the old StatefulSet `telark-nats`. The new server starts with an empty stream: the notifier recreates the stream and its consumers as soon as it finds them missing, and discovery publishes every application again on its next cycles, a minute apart.
    - Renamed values: an upgrade that still sets a key of Bitnami's chart stops and names it, since the official chart would ignore it. `telark upgrade` moves each one the release stores that has a direct new home and says so, in `--dry-run` too ([CLI](CLI.md#telark-upgrade)). For the others, and with a plain `helm upgrade`, move the value yourself and drop a key the release stores with `--set <key>=null`. Both charts have `nats.service` and `nats.serviceAccount`, so there null the key the guard names, never the whole block:

      | 0.2.x (Bitnami) | 0.3.0 (official chart) | `telark upgrade` |
      |---|---|---|
      | `nats.persistence.size` | `nats.config.jetstream.fileStore.pvc.size` | moves it |
      | `nats.persistence.storageClass` | `nats.config.jetstream.fileStore.pvc.storageClassName` | moves it, except `-` (no class): set `nats.config.jetstream.fileStore.pvc.merge.spec.storageClassName` to `""` |
      | `nats.persistence.enabled` | `nats.config.jetstream.fileStore.pvc.enabled` | moves `true`. `false` has no equivalent: without its claim JetStream has nowhere to write |
      | `nats.persistence.accessModes`, `.annotations`, `.selector` | `nats.config.jetstream.fileStore.pvc.merge`, as `spec.accessModes`, `metadata.annotations`, `spec.selector` | stops |
      | `nats.persistence.path`, `.existingClaim`, `.labels`, `.dataSource` | none: Bitnami's chart never read them, so drop them | stops |
      | `nats.image.registry`, `.repository`, `.tag`, `.digest`, `.pullPolicy` | `nats.container.image.*`, same names | moves it |
      | `nats.image.pullSecrets` | `global.imagePullSecrets`, for every Telark pod | stops |
      | `nats.image.debug` | none: drop it | stops |
      | `nats.nodeSelector`, `.tolerations`, `.affinity`, `.topologySpreadConstraints`, `.priorityClassName`, `.schedulerName`, `.hostAliases`, `.automountServiceAccountToken` | `nats.podTemplate.merge.spec.*`, same names | moves it |
      | `nats.podAnnotations`, `nats.podLabels` | `nats.podTemplate.merge.metadata.annotations`, `.labels` | moves it |
      | `nats.updateStrategy`, `nats.podManagementPolicy` | `nats.statefulSet.merge.spec.*`, same names | moves it |
      | `nats.pdb.create` | `nats.podDisruptionBudget.enabled` | moves it |
      | `nats.pdb.maxUnavailable`, `.minAvailable` | `nats.podDisruptionBudget.merge.spec.maxUnavailable`. The chart sets `maxUnavailable: 1`, so `minAvailable` has no home | stops |
      | `nats.serviceAccount.create` | `nats.serviceAccount.enabled` | moves it |
      | `nats.serviceAccount.annotations`, `.automountServiceAccountToken` | `nats.serviceAccount.merge.metadata.annotations`, `nats.serviceAccount.merge.automountServiceAccountToken` | moves it |
      | `nats.service.type`, `.annotations` | `nats.service.merge.spec.type`, `nats.service.merge.metadata.annotations` | moves it |
      | `nats.service.clusterIP`, `.ports`, `.nodePorts` and the other `nats.service` keys | `nats.service.merge.spec`, as Service fields. The ports come from `nats.config` | stops |
      | `nats.resources` | `nats.container.resources`, which merges into Telark's sizes: set requests and limits together | stops |
      | `nats.resourcesPreset` | `nats.container.resources` | stops |
      | `nats.podSecurityContext`, `nats.containerSecurityContext` | `nats.podTemplate.merge.spec.securityContext`, `nats.container.merge.securityContext`, without Bitnami's `enabled` | stops |
      | `nats.persistentVolumeClaimRetentionPolicy` | `nats.statefulSet.merge.spec.persistentVolumeClaimRetentionPolicy`, without `enabled` | stops |
      | `nats.livenessProbe`, `.readinessProbe`, `.startupProbe` and their `custom` forms | `nats.container.merge.livenessProbe`, `.readinessProbe`, `.startupProbe`, without `enabled` and on the port `nats` (Bitnami's was `client`). A handler other than Telark's `tcpSocket` needs `nats.container.patch` | stops |
      | `nats.configuration`, `nats.auth`, `.tls`, `.cluster`, `.jetstream`, `.debug`, `.maxConnections`, `.maxControlLine`, `.maxPayload`, `.writeDeadline` | `nats.config`: the chart builds the server config from it, and `nats.config.merge` adds to it | stops |
      | `nats.extraEnvVars`, `.extraEnvVarsCM`, `.extraEnvVarsSecret` | `nats.container.env`, a map from each name to its value or `valueFrom`, and `nats.container.merge.envFrom` | stops |
      | `nats.extraVolumes`, `.extraVolumeMounts`, `.initContainers`, `.sidecars`, `.lifecycleHooks`, `.command`, `.args` | `nats.podTemplate.patch` and `nats.container.patch`, as JSON patches | stops |
      | `nats.metrics` | `nats.promExporter`, which needs `nats.config.monitor`, off because the endpoint is unauthenticated | stops |
      | `nats.replicaCount`, `nats.networkPolicy` and any other key | none: Telark runs one NATS server behind its own NetworkPolicy, so drop them | stops |
    - Upgrade with `--reset-then-reuse-values` or your full `-f` and `--set` flags, never `--reuse-values`. That flag keeps 0.2.x's computed defaults, Bitnami's NATS keys among them, so the guard names keys you never set.
    - The NATS Services list only the client port 4222 now.
    - `helm rollback` recreates the Bitnami StatefulSet on its claim `data-telark-nats-0`. Its stream holds events up to 24 hours old, which the notifier applies again before discovery's fresh ones, and those upserts are idempotent. The new claim stays until you delete it.
    - A failed `helm rollback` to a 0.2.3 install revision deletes nothing 0.3.0 added, so the StatefulSet `telark-nats-server` and its claim `telark-nats-js-telark-nats-server-0` stay behind. That server sits idle: 0.2.3's NATS Services target Bitnami's port names, which its pod doesn't expose, so no client reaches it. Delete both: `kubectl delete statefulset telark-nats-server -n telark` and `kubectl delete pvc telark-nats-js-telark-nats-server-0 -n telark`.
    - When you no longer need `helm rollback`, delete the old claim: `kubectl delete pvc data-telark-nats-0 -n telark`.
  - Valkey replaces Redis: the official `valkey` chart 1.0.0 (Valkey 9.1.3, BSD-3-Clause) takes the place of Bitnami's `redis` chart. The env vars keep their `REDIS_*` names. Valkey runs as the Deployment `telark-valkey` on a new claim of the same name, because it cannot read Redis' files: the keys are copied by commands before the upgrade.
    - `telark upgrade` does the copy ([Moving the keys to Valkey](CLI.md#moving-the-keys-to-valkey)). It stops the five services that use Redis, so Telark's API is down from the copy until the upgrade is through.
    - A plain `helm upgrade` is refused while the release still runs the StatefulSet `telark-redis-master`, until Valkey's claim says it was filled from that Redis. Run the copy first. Its second `kubectl scale` and `kubectl wait` stop a Valkey that a failed `helm rollback` left running on the claim, since two servers on one append-only file corrupt it. Without one, that `kubectl scale` reports `telark-valkey` not found, and the upgrade creates it:

      ```sh
      kubectl apply -n telark -f - <<'EOF'
      apiVersion: v1
      kind: PersistentVolumeClaim
      metadata:
        name: telark-valkey
        labels:
          app.kubernetes.io/managed-by: Helm
        annotations:
          meta.helm.sh/release-name: telark
          meta.helm.sh/release-namespace: telark
          helm.sh/resource-policy: keep
      spec:
        accessModes: [ReadWriteOnce]
        resources:
          requests:
            storage: 2Gi
      EOF
      kubectl scale deployment -n telark --replicas=0 telark-auth-service telark-discovery-service \
        telark-exporter-service telark-notifier-service telark-analyzer-service
      kubectl wait -n telark --for=delete pod -l telark-redis-client=true --timeout=2m
      kubectl scale deployment -n telark --replicas=0 telark-valkey
      kubectl wait -n telark --for=delete pod -l app.kubernetes.io/name=valkey --timeout=2m
      kubectl apply -n telark -f - <<'EOF'
      apiVersion: batch/v1
      kind: Job
      metadata:
        name: telark-redis-copy
      spec:
        backoffLimit: 2
        template:
          metadata:
            labels:
              telark-redis-client: "true"
          spec:
            restartPolicy: Never
            automountServiceAccountToken: false
            securityContext:
              runAsNonRoot: true
              runAsUser: 1000
              runAsGroup: 1000
              fsGroup: 1000
              seccompProfile:
                type: RuntimeDefault
            initContainers:
              - name: valkey
                image: docker.io/valkey/valkey:9.1.3
                restartPolicy: Always
                command: [valkey-server]
                args: [--dir, /data, --bind, 127.0.0.1, --appendonly, "yes", --save, ""]
                startupProbe:
                  exec:
                    command: [valkey-cli, ping]
                  periodSeconds: 1
                  failureThreshold: 60
                securityContext:
                  allowPrivilegeEscalation: false
                  readOnlyRootFilesystem: true
                  capabilities:
                    drop: [ALL]
                volumeMounts:
                  - name: valkey-data
                    mountPath: /data
            containers:
              - name: copy
                image: ghcr.io/telark/exporter:0.3.0
                command: [/app/copy-keys]
                args: ["telark-redis-master:6379", "127.0.0.1:6379"]
                env:
                  - name: REDIS_PASSWORD
                    valueFrom:
                      secretKeyRef:
                        name: telark-redis-secret
                        key: redis-password
                securityContext:
                  allowPrivilegeEscalation: false
                  readOnlyRootFilesystem: true
                  capabilities:
                    drop: [ALL]
            volumes:
              - name: valkey-data
                persistentVolumeClaim:
                  claimName: telark-valkey
      EOF
      kubectl wait -n telark --for=condition=complete job/telark-redis-copy --timeout=30m
      kubectl annotate pvc telark-valkey -n telark --overwrite \
        telark.io/redis-copied-from="$(kubectl get statefulset telark-redis-master -n telark -o jsonpath='{.metadata.uid}')"
      ```

      Then upgrade, and start the services the upgrade leaves stopped (the autoscaled ones, whose replica count the chart doesn't render): `kubectl scale deployment -n telark --replicas=1 telark-auth-service telark-discovery-service telark-exporter-service telark-notifier-service telark-analyzer-service`. Use your own claim size and storage class where you set them, and the Secret and key of `redis.auth.existingSecret` where you named one. On a private registry, add your pull Secret to the Job's pod spec (`imagePullSecrets: [{name: <secret>}]`): the Job runs under the namespace's default ServiceAccount, and both images come from your registry. The Job's Valkey is a sidecar that serves the new claim to the pod alone and saves when the copy ends. The copy empties the claim first, so a second run is safe, and it stops on a key type it doesn't know and names the key. A key that expires during the copy is left out. Apply the Job only once no pod mounts the claim, the pod of an earlier copy that is still ending included: `kubectl describe pvc -n telark telark-valkey` shows `Used By: <none>`. `kubectl wait` doesn't end on a pull error: when the Job's pod (`kubectl get pods -n telark -l job-name=telark-redis-copy`) shows `ImagePullBackOff` or `ErrImagePull`, delete the Job, fix the image or its registry access, and apply it again.

      If the services run on Redis again after the copy, for example because the upgrade stopped on a guard and you scaled them back up, remove the annotation and copy again before you upgrade: `kubectl annotate pvc telark-valkey -n telark telark.io/redis-copied-from-`. Otherwise the guard takes the old copy as current, and Valkey starts without what Redis got since. `telark upgrade` removes it itself when it starts the services on Redis again.
    - To skip the copy and start empty: `--set app.upgrade.startValkeyEmpty=true`. That loses the analyzer's insight documents, bell notifications, pending invites and enrollment links, and queued webhooks. Locks, queues and caches rebuild on their own.
    - A cluster-less render (Argo CD, Flux) cannot see the StatefulSet, so nothing refuses it: run the copy before the sync.
    - Renamed values: any key still set under `redis` stops the upgrade and is named. `telark upgrade` moves the ones in the table that have a new home. With plain Helm, move them yourself and drop each old key with `--set <old key>=null`.

      | 0.2.x (Bitnami) | 0.3.0 (Valkey chart) | `telark upgrade` |
      |---|---|---|
      | `redis.master.persistence.size` | `valkey.persistence.size` | moves |
      | `redis.master.persistence.storageClass` | `valkey.persistence.storageClass` (`-` has no equivalent: drop it) | moves, except `-` |
      | `redis.master.resources` | `valkey.resources` | moves |
      | `redis.master.nodeSelector`, `.tolerations`, `.affinity`, `.topologySpreadConstraints`, `.priorityClassName` | the same names under `valkey` | moves |
      | `redis.master.podAnnotations`, `.podLabels` | `valkey.podAnnotations`, `valkey.podLabels` | moves |
      | `redis.auth.existingSecret` (key `redis-password`) | `valkey.auth.usersExistingSecret`, a Secret with one key per user ([GitOps](#gitops-cluster-less-renders)) | stops |
      | `redis.image.*` | `valkey.image.*`, for a Valkey image: a Redis image doesn't work | stops |
      | `redis.architecture`, `redis.master.disableCommands`, `redis.networkPolicy` and any other key | none: Telark runs one Valkey behind its users and its chart's NetworkPolicy, so drop them | stops |
    - Each service now signs in to Valkey as its own user, limited to its own keys, and TLS is available ([Valkey users and TLS](#valkey-users-and-tls)). The password Secret is new: `telark-valkey-users`, one key per user.
    - `global.imagePullSecrets` reaches Valkey through its ServiceAccount `telark-valkey`, which Telark renders, because the Valkey chart reads that list as plain names. With the `{name: ...}` form the Valkey pod also lists one name that matches no Secret, which the kubelet reports as a warning and skips. `telark upgrade`'s copy Job takes its pull secrets from the exporter's pod instead.
    - `helm rollback` brings back the Bitnami StatefulSet on its untouched claim `redis-data-telark-redis-master-0` and its Secret `telark-redis-secret`, so Redis returns as it was at upgrade time. What 0.3.0 wrote stays in the claim `telark-valkey` and is not carried back. The next upgrade copies again: the rollback's StatefulSet has a new UID, which the claim's annotation no longer matches.
    - When you no longer need `helm rollback`, delete the old claim and Secret: `kubectl delete pvc redis-data-telark-redis-master-0 -n telark` and `kubectl delete secret telark-redis-secret -n telark`.

- **0.2.1**: the CRDs get length and count limits on the fields people type ([Input validation](security/README.md#input-validation)). No migration step. A stored object already past one of these limits fails its next write until the field is fixed, so before upgrading, shorten what exceeds them:

  | CRD | Field | Limit |
  |---|---|---|
  | `AccessRole` | `spec.description` | 1–500 characters (was up to 500) |
  | `AccessRole` | `spec.validity.durationHours` | 1–8760 |
  | `Passkey` | `spec.deviceName` | 1–64 characters |
  | `Session` | `spec.deviceMetadata.browser`, `device`, `os`, `location`, `userAgent` | up to 256 characters each |
  | `User` | `spec.email` | up to 254 characters |
  | `User` | `spec.avatar.seed` | up to 64 characters |
  | `User` | `spec.avatar.style` | one of `avataaars`, `adventurer`, `big-smile`, `bottts`, `fun-emoji`, `identicon`, `lorelei`, `micah`, `miniavs`, `open-peeps`, `personas`, `pixel-art` |
  | `TelarkConfig` | `spec.excludedNamespaces` | up to 200 items, each a DNS-1123 label of up to 63 characters |
  | `TelarkConfig` | `spec.snapshots.maxPerApp` | 1–100 |
  | `TelarkConfig` | `spec.oidc.googleClientID` | up to 256 characters |
  | `ProtectionPlan` | `spec.participantRefs` | up to 50 items |
  | `ProtectionPlan` | `spec.scope.applicationRefs`, `spec.scope.namespaces` | up to 200 items each |
  | `ProtectionPlan` | `spec.policies[].params.tags`, `spec.policies[].params.imagePatterns` | up to 50 items of up to 256 characters each |
  | `ProtectionPlan` | `status.reason` | up to 500 characters (the exporter cuts a longer failure reason) |

  - The API trims typed text before storing it and answers 400, naming the field, for a value past its limit or holding a control or invisible character. Full names take letters, marks, spaces, `'`, `-` and `.`; usernames, group and role names `[a-zA-Z0-9_-]`. An existing user, group or role whose stored value breaks those rules keeps loading, and an edit that resends that value answers 400 until it is changed. Role `validity.durationHours` outside 1–8760 and `snapshots.maxPerApp` outside 1–100 answer 400 too. The OIDC key set is capped at 64 KiB.
  - A `PATCH` the CRD schema refuses answers 422, like a create, instead of 500.
  - A rollback to 0.2.0 brings back its CRDs without these limits; nothing is lost.

- **0.2.0**: `TelarkConfig` gets `status.lastMigration` and `status.rollbackMigration`, the migration record. No migration step.
  - Upgrade from 0.1.x with `--reset-then-reuse-values` (or your full `-f` and `--set` flags), not `--reuse-values`. That flag keeps 0.1.x's defaults, which lack the keys 0.2.0 adds, so the render fails (`nil pointer evaluating interface {}.existingSecret`).
  - Some values moved. The old paths still work in 0.2.0, and win when set, but a later release removes them; the install notes list any that your values still use. An old path an earlier release set keeps winning under `--reset-then-reuse-values`: set the value on the old path, or upgrade with `--reset-values` and your flags on the new paths.

    | Old path | New path |
    |---|---|
    | `app.crdGuard.*` | `app.security.crdGuard.*` |
    | `app.networkPolicy.enabled` | `app.security.networkPolicy.enabled` |
    | `app.serviceToken.*` | `app.security.serviceToken.*` |
    | `app.kubectlImage` | `app.image.kubectl` |
    | `app.kyverno.enabled` | `kyverno.enabled` |
    | `app.ollama.enabled` | `ollama.enabled` |
    | `app.kyverno.failOpen` | removed: set `kyverno.features.forceFailurePolicyIgnore.enabled`, the one Kyverno reads (a different `failOpen` still fails the render) |

  - Everyone signs in once after the upgrade: the session moves from the dashboard's `localStorage` into an HttpOnly cookie (`__Host-telark_session` when every `app.auth.passkey.origin` entry is https, else `telark_session`), and the dashboard revokes the old token at its first load. Upgrade the dashboard and the services together (one chart release), since a new dashboard on an old backend gets no cookie. The passkey and Google sign-in answers no longer carry `sessionToken`; API clients keep sending `X-Session-Token`, and a change that relies on the cookie needs `X-Requested-With`.
  - Auth limits the public sign-in starts per client and per route, then answers 429 ([Sign-in rate limits](#sign-in-rate-limits)). With another proxy in front of your ingress or gateway, or with a NodePort or LoadBalancer, check `RATE_LIMIT_TRUSTED_HOPS` and the `ui` Service's `externalTrafficPolicy` there.
  - Enrollment links issued before the upgrade stop working, because auth now signs the Redis entries behind them. Create new links from Members, and ask for a new one for the bootstrap admin ([First admin](#2-first-admin)). A passkey registration open during the upgrade starts again.
  - `TelarkConfig` gets `status.bootstrap`, the pinned bootstrap account and its auth requests ([Recovery requests](#recovery-requests)). At each start, before it serves, the exporter pins the bootstrap account that has a passkey (the `app.auth.bootstrap.admin` one first, else the oldest) and clears `bootstrap` on every other account, which keeps its roles: check Members afterward. On a pinned install, enrolling the bootstrap admin opens a request instead of acting, and a changed `app.auth.bootstrap.admin` no longer makes a second bootstrap account. A rollback to 0.1.x drops `status.bootstrap`, which its CRD doesn't keep, so the pin and any open auth request are gone, and the next upgrade pins again.
  - `TelarkConfig` gets the bootstrap account's [auth alerts](#recovery-requests) switch (`spec.authAlerts.notifyAdmins` since 0.3.0). The CRD defaults it to `true`, and the exporter reads a missing value as `true`, so Admins on `ALL` keep hearing of requests and no migration step is needed. A rollback to 0.1.x drops the field, so after the next upgrade the switch is on again until the bootstrap account turns it off.
  - Administrators see the bootstrap account as "Bootstrap account", with no username, full name or email ([First admin](#2-first-admin)). Notices sent before the upgrade keep the names they were sent with.
  - The reports volume gets a `kept/` directory: a plan delete that keeps the plan's reports moves them there, with a `plan.json` holding the plan's name. Reports already stored stay under `plans/` and are not kept, so nothing migrates. A rollback to 0.1.x leaves `kept/` alone (its sweep reads only `plans/`) but cannot list or download those reports; they come back with the next upgrade. Kept reports are never swept, so they count against `app.persistence.reportsSize` until someone deletes them.
  - Plan policies move from Kyverno's deprecated `kyverno.io/v1` `Policy` to `policies.kyverno.io/v1` `NamespacedValidatingPolicy`, under the same names, so nothing migrates. Within a controller tick of the upgrade, discovery deploys each active plan's new policies; it no longer removes 0.1.x's `Policy` objects. The chart's last-modified policy becomes a `MutatingPolicy` ([Last-modified annotations](#last-modified-annotations)), and the upgrade also leaves 0.1.x's `ClusterPolicy` of the same name. Once every active plan reads Healthy, delete both:

    ```sh
    kubectl delete policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
    kubectl delete clusterpolicies.kyverno.io telark-inject-modifier
    ```

    Until then the old and the new plan policies both refuse, so a refusal can show twice in a plan's admission decisions, and both last-modified policies stamp the same annotations, which does no harm. The new policy writes `telark.io/last-modified-at` with fractional seconds (RFC 3339, such as `2026-10-20T09:15:02.123456789Z`) where 0.1.x wrote whole seconds, so a script that reads the annotation must accept a fraction. Refusal messages now name the plan by its name instead of its ID and end with ` (requested by "<username>")`, and the plan's admission decisions and reports show that username. Before you move Kyverno to 1.20, check that these return nothing: `kubectl get policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark` and `kubectl get clusterpolicies.kyverno.io telark-inject-modifier --ignore-not-found`. After a rollback to 0.1.x, once its controller has redeployed the old policies (about a minute), delete the new ones, which 0.1.x leaves enforcing:

    ```sh
    kubectl delete namespacedvalidatingpolicies.policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
    kubectl delete mutatingpolicies.policies.kyverno.io telark-inject-modifier
    ```

    `helm rollback` runs no post-upgrade hook, so 0.1.x's last-modified `ClusterPolicy` doesn't come back, and nothing stamps last-modified annotations. Then upgrade once to the same 0.1.x chart, with the flags you installed with, and its hook recreates the policy: `helm upgrade telark oci://ghcr.io/telark/charts/telark --version <0.1.x> -n telark --reset-then-reuse-values`.

  - `ProtectionPlan` gets `spec.kindRef`, `spec.repeat` (with the new `timeMode: repeating`) and `status.window`, and categories get the `plan-kinds` scope, with four built-in kinds (QA, Testing, Release, Maintenance window) added at the exporter's first start. Existing plans get no kind and keep their schedule, so nothing migrates. Upgrade CRDs you manage yourself first: an older schema refuses `repeating` and silently drops `kindRef`. Before a rollback to 0.1.x, cancel repeating plans or give them another schedule: 0.1.x treats a repeating plan as permanent and never opens or closes its windows. The rollback brings back 0.1.x's CRDs, whoever manages them, and they keep neither `spec.kindRef`, `spec.repeat` and `status.window` on plans nor the migration record on the `TelarkConfig`: plans show no kind, and an object 0.1.x writes in between loses those fields for good, so note each plan's kind first. Each repeating plan keeps its newest 100 window reports, a cap on the count, not the size: one report can reach 16 MiB, so a busy Enforce series can hold up to about 1.6 GiB of `app.persistence.reportsSize`, like kept reports.
  - Role create and patch answer 400 for a deny rule that isn't `<scope>.<action>.deny` with a known scope and action, such as a bare `rollbackapplication` instead of `applications.rollbackapplication.deny`. Stored roles are not migrated and keep loading. Such a rule never denied anything, because authorization matches only the full key: replace it the next time you edit the role's scopes, since that edit answers 400 while it stays.

## Uninstall

Let in-progress rollbacks finish.

```sh
telark uninstall
```

This removes every Telark service and the bundled policy engine with its webhooks and plan policies, then the cleanup finalizers on users, groups and roles, so nothing hangs when you delete the CRDs or the namespace later ([CLI](CLI.md#telark-uninstall)). The policy engine's pre-delete hooks run `app.image.kubectl`, so air-gapped clusters must mirror it.

With Helm alone, clear the finalizers yourself once the release is gone. auth restores them while it runs, so wait for its pods first:

```sh
helm uninstall telark -n telark
kubectl wait --for=delete pod -n telark -l app.kubernetes.io/component=auth-service --timeout=120s
kubectl get users.telark.io,groups.telark.io,accessroles.telark.io -n telark -o name |
  xargs -r -P 16 -I{} kubectl patch -n telark {} --type merge -p '{"metadata":{"finalizers":null}}'
```

Your data stays: the CRDs and custom resources (users, roles, plans and the rest), the signing-key, NATS, Valkey and OIDC Secrets (and the service-token Secret of a release that started before 0.3.0), the exporter's snapshot and report volumes, the Valkey and NATS volumes, and the Ollama model volume. A reinstall picks up where you left off.

With an external policy engine (`kyverno.enabled=false`), also remove the plan policies, which would otherwise keep enforcing:

```sh
kubectl delete namespacedvalidatingpolicies.policies.kyverno.io -A -l telark.io/protection-plan
```

### Full teardown

To also delete all Telark data, run after the uninstall (about 15 seconds). The uninstall removes Telark's admission policies, and until then `telark-bootstrap-anchor` refuses a delete of the `TelarkConfig` from anyone but the exporter:

```sh
kubectl delete crd -l app.kubernetes.io/part-of=telark
kubectl delete namespace telark
```

`telark uninstall`, or the kubectl command above, already cleared the cleanup finalizers on users, groups and roles; a reinstall that keeps the data restores them within a minute. While they are still there, these deletions hang in `Terminating` until you clear them. If a `helm uninstall` ran with `--no-hooks`, the bundled policy engine's webhooks stay behind and keep intercepting API writes; delete them:

```sh
kubectl delete validatingwebhookconfigurations,mutatingwebhookconfigurations -l webhook.kyverno.io/managed-by=kyverno
```

The bundled policy engine keeps its five legacy `kyverno.io` CRDs on uninstall (`helm.sh/resource-policy: keep`), still owned by the `telark` release. A reinstall with the same release name and namespace adopts them, but any other Helm release that installs Kyverno (Telark under another name or namespace, or a Kyverno of your own) fails with `cannot be imported into the current release` while they remain. With no other Kyverno in the cluster, delete them too:

```sh
kubectl delete crd clusterpolicies.kyverno.io policies.kyverno.io cleanuppolicies.kyverno.io clustercleanuppolicies.kyverno.io policyexceptions.kyverno.io
```

## Known limitations

- The API is `telark.io/v1alpha1` and may change before 1.0. Pin the chart version.
- Single cluster per install.
- By default the chart bundles Kyverno, Valkey, NATS, metrics-server and Ollama. The bundled Kyverno can be turned off to use one you already run ([Install](#1-install)).
- On a Kubernetes release newer than the range in the [compatibility table](../README.md#compatibility), the bundled Kyverno runs outside its tested range.

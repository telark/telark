# Getting started

Install Telark, sign in, and protect a demo application with a plan in audit mode. It takes about 10 minutes, mostly waiting for pods.

You need a Kubernetes cluster (1.34 or newer) with a default StorageClass and `kubectl` pointed at it.

## 1. Install Telark

Protection plans are off by default, so this install turns them on. With Helm:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set features.protectionPlans.enabled=true
```

Or with the `telark` CLI, which checks your cluster first and says what to fix:

```sh
brew install telark/tap/telark   # or: curl -sSfL https://telark.io/install.sh | sh
telark install --set features.protectionPlans.enabled=true
```

If the cluster already runs Kyverno, add `--set kyverno.enabled=false` so Telark uses it ([what it needs](INSTALL.md#a-cluster-that-already-runs-kyverno)).

Wait until every pod is `Running` and ready:

```sh
kubectl get pods -n telark -l app.kubernetes.io/instance=telark
```

## 2. Sign in as admin

Forward the dashboard and leave the command running:

```sh
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
```

In another terminal, read the generated password:

```sh
kubectl get secret -n telark telark-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
```

Open `http://localhost:3000` and sign in as `admin` with it. Change it in Settings > Profile.

Users, groups and roles are opt-in: [Optional features](CONFIGURATION.md#optional-features). To use another host, see [Access the dashboard](INSTALL.md#access-the-dashboard).

## 3. See your applications

```sh
kubectl create namespace demo
kubectl create deployment web --image=nginx:1.27 --replicas=2 -n demo
```

Within a few seconds, **Applications** shows `web`, [grouped by its `app` label](concepts.md#applications), with its workloads, health and change history.

## 4. Create a protection plan in audit mode

Audit mode records what a [plan](concepts.md#protection-plans) would block without blocking it.

1. Open **Protection plans** and select **Create Plan**.
2. Under **Details**, name it `web freeze` and pick a severity. Leave **Environment** empty, since Production requires approval.
3. Under **Execution & approval**, keep **Automatic**.
4. Under **Scope**, choose **Applications** and select `web`.
5. Under **Schedule**, choose **Time range**, from now for one hour.
6. Under **Policies**, set the mode to **Audit** and add **Changing replica counts**.
7. Select **Create and start auditing**.

The plan shows as **Active** and, after about 30 seconds, **Healthy**. Its Kyverno policy is in the `demo` namespace:

```sh
kubectl get namespacedvalidatingpolicies -n demo -l telark.io/protection-plan
```

## 5. See a violation

```sh
kubectl scale deployment web -n demo --replicas=3
```

The command succeeds, because the plan only audits. Within a minute, the request shows under **Admission decisions** on the plan's page.

To block it for real, set the mode to **Enforce**: the same command is then refused, with a message naming the plan and you. When you are done, cancel the plan. Telark removes its policies and keeps a report under **Reports**.

## 6. Optional: automatic analysis

[Insights](concepts.md#insights) is on by default. To have incidents analyzed as they happen, turn on **Automatic analysis** in **Settings** → **Insights**, then break the demo:

```sh
kubectl set image deployment/web nginx=nginx:does-not-exist -n demo
```

**Insights** then shows a card for `web` naming the image pull failure. To have a local model reword the cards, run [`telark insights enable`](CLI.md#telark-insights).

## Clean up

Run `kubectl delete namespace demo`. To remove Telark, see [Uninstall](INSTALL.md#uninstall).

Next: [expose the dashboard](INSTALL.md#access-the-dashboard), [configure Telark](CONFIGURATION.md) or read the [concepts](concepts.md).

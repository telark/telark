package constants

import "time"

const (
	AuditUse   = "audit"
	AuditShort = "Feed the API server's audit events to Telark"
	AuditLong  = "telark audit works with the audit listener of the exporter (features.releases.audit.ingest.enabled), which names the " +
		"author of each recorded change from the API server's audit events."
	AuditImportUse   = "import <file>"
	AuditImportShort = "Import the events of an audit log file"
	AuditImportLong  = "telark audit import sends an audit log file of the API server (one audit.k8s.io/v1 event in JSON per line) " +
		"to the exporter through a port-forward. It needs get on services, list on pods, create on pods/portforward and get " +
		"on two Secrets: the import token and the listener's certificate. Importing the same file again is safe."
	AuditWebhookUse   = "webhook-config"
	AuditWebhookShort = "Print the audit policy rules to merge and the webhook kubeconfig for the API server"
	AuditWebhookLong  = "telark audit webhook-config prints the audit policy rules to merge into the API server's policy, and the webhook " +
		"kubeconfig with the flags that load it. Never replace an existing policy with the output: that can remove other audit " +
		"logs. The kubeconfig holds the webhook token. The command only prints. It needs get on services, list on pods and get " +
		"on two Secrets: the webhook token and the listener's certificate."
	FlagAddress      = "address"
	FlagAddressUsage = "The host:port the API server reaches the audit listener at, such as a node's address with a NodePort " +
		"(default: the listener Service's cluster IP)"
)

const (
	AuditBatchBytes = 4 << 20
	AuditReadBytes  = 64 << 10
	AuditReplyBytes = 1 << 10
	AuditTimeout    = 2 * time.Minute
	AuditFirstRetry = time.Second
	AuditLastRetry  = 64 * time.Second

	// With the API server's default event limit of 100 KiB, a full batch stays under the listener's 16 MiB.
	AuditWebhookBatch = 150

	AuditScheme       = "https"
	AuditClusterName  = "telark"
	AuditUserName     = "kube-apiserver"
	AuditEventKind    = "Event"
	AuditEventVersion = "audit.k8s.io/v1"
	AuditTooDeep      = "exceeded max depth"
	PortForward       = "portforward"
	Loopback          = "127.0.0.1"
	NetworkTCP        = "tcp"
	SchemeSeparator   = "://"
	AuditPorts        = "0:%d"
	HeaderAuth        = "Authorization"
	HeaderContentType = "Content-Type"
	Bearer            = "Bearer "
)

const (
	KindService = "Service"
	KindPod     = "Pod"
	KindSecret  = "Secret"

	HintAuditService     = "set features.releases.audit.ingest.enabled=true, or pass the namespace Telark runs in with -n"
	HintAuditPod         = "the exporter runs with these labels, check it with `telark check`"
	HintAuditCertificate = "it holds the audit listener's certificate, and the exporter's pod mounts it"
	HintAuditToken       = "it holds the audit listener's token under the key token, and the exporter's pod mounts it"

	MsgAuditCounts = "Accepted %d events, skipped %d that record no change, refused %d lines. The API server had cut %d events.\n"
	MsgAuditCut    = "A cut event was over the API server's size limit and has no body: it proves an author only through the " +
		"annotations of Telark's admission policy, otherwise the author is approximate.\n"
	MsgAuditPolicy = "Warning: never replace an existing audit policy with this output, that can remove other audit logs. " +
		"Merge the rules into the existing policy.\n"
	MsgAuditRetry = "The batch was not stored, trying again in %s: %v\n"
	MsgAuditToken = "The output holds the audit webhook's token: store it only on the control-plane nodes, readable by root.\n"
	AuditFiles    = `# Audit policy rules for Telark, to merge into the API server's audit policy.
# WARNING: never replace an existing policy with this one, that can remove other audit logs. An API server has one policy
# for all its audit outputs.
# If --audit-policy-file is set, copy the items under "rules:" to the top of the rules in that policy, in this order. The
# first matching rule wins: below a rule for the same requests they do nothing, and above it they set the level of those
# requests in your other audit logs too. Keep your own omitStages, but ResponseComplete must not be in it.
# Only if it is not set, save this as /etc/kubernetes/telark/audit-policy.yaml on every control-plane node and set
# --audit-policy-file to that path.
%s---
# The webhook kubeconfig. It holds the webhook token: save it on every control-plane node as
# /etc/kubernetes/telark/audit-webhook.yaml, owner root, mode 0600. An API server has one audit webhook: if
# --audit-webhook-config-file is set already, keep it and use "telark audit import" instead.
# Then mount the directory in the API server's pod and start the API server with:
#   --audit-webhook-config-file=/etc/kubernetes/telark/audit-webhook.yaml
#   --audit-webhook-mode=batch
#   --audit-webhook-batch-max-size=%d
#   --audit-webhook-truncate-enabled=true
%s`
	ErrAuditMissing     = "%s %q not found in namespace %q (a custom app.name is not supported in this version): %s"
	ErrAuditForbidden   = "not allowed to read %s %q in namespace %q, so whether it exists is unknown: %w"
	ErrAuditRead        = "read %s %q in namespace %q: %w"
	ErrAuditNoSelector  = "the selector of Service %q in namespace %q is empty"
	ErrAuditNoVolume    = "no exporter pod in namespace %q mounts the audit listener's volume %s: check the exporter with `telark check`"
	ErrAuditNotReady    = "no exporter pod in namespace %q is ready"
	ErrAuditNoToken     = "the Secret %s has no token under the key token"
	ErrAuditNoCA        = "the listener's Secret %s has no CA certificate under ca.crt"
	ErrAuditCertificate = "the listener's Secret %s has no certificate under tls.crt: %w"
	ErrAuditNoName      = "the certificate in Secret %s names no host"
	ErrAuditWrongHost   = "the API server would refuse the certificate in Secret %s at %s: %w"
	ErrAuditAddress     = "--address must be host:port: %w"
	ErrAuditForward     = "port-forward to pod %s: %w"
	ErrAuditReach       = "reach the audit listener: %w"
	ErrAuditReadFile    = "read the audit log: %w"
	ErrAuditStopped     = "the import stopped before the end, run it again to finish it: %w"
	ErrAuditRefused     = "%d lines of %s are not audit.k8s.io/v1 events and were not imported, the first is line %d"
	ErrAuditAnswer      = "the audit listener answered %s: %s"
	ErrAuditReceipt     = "read the audit listener's answer: %w"
)

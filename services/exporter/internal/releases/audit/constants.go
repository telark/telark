package audit

import "time"

const (
	emptyString = ""
	none        = 0
	one         = 1

	listKind    = "EventList"
	listVersion = "audit.k8s.io/v1"
	keyKind     = "kind"
	keyVersion  = "apiVersion"
	keyItems    = "items"
	keyMetadata = "metadata"
	keyDetails  = "details"
	keyDryRun   = "dryRun"
	nullValue   = "null"

	stageComplete = "ResponseComplete"
	stagePanic    = "Panic"

	levelRequest  = "Request"
	levelResponse = "RequestResponse"

	truncatedKey = "audit.k8s.io/truncated"
	statusKind   = "Status"
	coreVersion  = "v1"
	queryDryRun  = "dryRun"
	queryManager = "fieldManager"
	slash        = "/"
	podResource  = "pods"

	// The API server's own limit of a field manager, metav1/validation.FieldManagerMaxLength.
	maxManagerBytes = 128
	maxAgentBytes   = 128
	maxIDBytes      = 128
	maxUserBytes    = 1024
	maxNameBytes    = 253
	maxVersionBytes = 32

	maxItems  = 5000
	lineStart = 64 << 10
	lineEnd   = '\n'

	// The deepest field read is a list item's finalizer, 8 levels down.
	maxDepth = 16
	cutValue = '0'

	// The clocks of the API servers may run ahead of the exporter's by this much.
	maxAhead = time.Hour

	maxCode  = 600
	dropRune = -1
	decimal  = 10
	uintBits = 64
)

const (
	webhookSlots      = 4
	importSlots       = 1
	maxHeaderBytes    = 16 << 10
	pairFiles         = 2
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	writeTimeout      = 90 * time.Second
	idleTimeout       = 2 * time.Minute

	methodPost = "POST "
	methodGet  = "GET "
	bearer     = "Bearer "

	headerAuth     = "Authorization"
	headerType     = "Content-Type"
	headerEncoding = "Content-Encoding"

	logPrefix = "audit-ingest "

	msgToken       = "invalid token"
	msgBusy        = "too many requests, send the batch again"
	msgType        = "unsupported content type"
	msgImporter    = "the X-Telark-Importer header is missing"
	msgBody        = "the body is not a list of audit events"
	msgTooLarge    = "the batch is too large"
	msgSlow        = "the batch took too long to arrive, send it again"
	msgUnavailable = "the batch was not stored, send it again"

	logBody    = "refused a batch from input %q: %q"
	logSink    = "a batch of %d events from input %q was not stored: %q"
	logReload  = "the TLS certificate changed but doesn't load, still serving the previous one: %q"
	logReceipt = "the answer to a stored batch from input %q was not sent: %q"

	errReadToken   = "read the %s token: %w"
	errLoadCert    = "load the TLS certificate: %w"
	nameWebhook    = "webhook"
	nameImport     = "import"
	errDecodeBody  = "%w: %w"
	errNotListText = "not an audit.k8s.io/v1 EventList"
	errBodyText    = "malformed body"
	errEventsText  = "more events than a batch may hold"
	errEmptyText   = "the token file is empty"
	errSameText    = "the webhook and import tokens are the same"
)

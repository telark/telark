package ingest

const (
	PolicyPrefix = "pairing.telark.io/"
	DigitsPrefix = "pairing-digits.telark.io/"

	KeyOld   = "old"
	KeyUID   = "uid"
	KeySame  = "same"
	KeyDry   = "dry"
	KeyDigit = "r"

	SameYes = "y"
	DryNo   = "n"

	// The API server's own mark on an event whose bodies it cut, k8s.io/apiserver/plugin/pkg/audit/truncate.annotationKey.
	TruncatedKey = "audit.k8s.io/truncated"

	// A policy holds at most 20 annotations, so the digit positions are split over two of them.
	PolicyPositions = 4
	Positions       = 9
	DigitBase       = 4
)

const (
	Port     = 8444
	PortName = "audit"

	PathWebhook = "/audit"
	PathImport  = "/audit/import"
	PathHealth  = "/healthz"

	HeaderImporter   = "X-Telark-Importer"
	ContentTypeJSON  = "application/json"
	ContentTypeLines = "application/x-ndjson"

	ServiceSuffix = "-exporter-audit"
	TokenKey      = "token"
	TLSVolume     = "audit-tls"
	WebhookVolume = "audit-webhook-token"
	ImportVolume  = "audit-import-token"

	MaxBodyBytes = 16 << 20
	MaxEvents    = 10_000
)

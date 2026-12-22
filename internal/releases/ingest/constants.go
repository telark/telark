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

	ServiceSuffix       = "-exporter-audit"
	WebhookSecretSuffix = "-audit-webhook-token"
	ImportSecretSuffix  = "-audit-import-token"
	TokenKey            = "token"
	TLSVolume           = "audit-tls"

	MaxBodyBytes = 16 << 20
	MaxEvents    = 10_000
)

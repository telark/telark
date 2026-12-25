package scanner

import "time"

const (
	requestTimeout = 10 * time.Second
	urlFormat      = "%s%s:%d"
	port           = 8081
	digestVariable = "{digest}"
	paramOffset    = "offset"
	paramLimit     = "limit"
	paramSeverity  = "severity"
	paramA         = "a"
	paramB         = "b"
	// A diff holds up to three groups of MaxScanDiffItems findings, each with ten texts of up to 512 bytes as JSON.
	maxAnswerBytes = 8 << 20
)

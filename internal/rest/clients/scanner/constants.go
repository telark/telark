package scanner

import "time"

const (
	requestTimeout = 10 * time.Second
	urlFormat      = "%s%s:%d"
	localHost      = "localhost"
	port           = 8081 // discovery listens on 8080 in the same pod
	digestVariable = "{digest}"
	queryMark      = "?"
	paramOffset    = "offset"
	paramLimit     = "limit"
	paramSeverity  = "severity"
	paramA         = "a"
	paramB         = "b"
	// A diff holds up to three groups of MaxScanDiffItems findings, each with ten texts of up to 512 bytes as JSON.
	maxAnswerBytes = 8 << 20
)

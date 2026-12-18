package store

import "os"

type (
	// Store keeps each version's SBOM and report on the scanner's volume. One worker writes; the API reads.
	Store struct {
		root *os.Root
		dir  string
	}

	// Attempt is the scan that was running when the process last stopped without clearing it.
	Attempt struct {
		Digest string `json:"digest"`
		Count  int    `json:"count"`
	}
)

package images

import "github.com/telark/telark/internal/rest/base"

const (
	List       base.Endpoint = "images"
	Repository base.Endpoint = "images/repository"
	Compare    base.Endpoint = "images/repository/compare"
	// Vulnerability scans, read from the scanner; a POST on Scan queues one version again.
	Scan         base.Endpoint = "images/scan"
	ScanFindings base.Endpoint = "images/scan/findings"
	ScanDiff     base.Endpoint = "images/scan/diff"
	// The containers of one application's workloads.
	Application base.Endpoint = "images/application"
	// The registry reader's routes: what to read next, and what it read.
	RegistryAccess  base.Endpoint = "images/registry"
	RegistryWork    base.Endpoint = "images/registry/work"
	RegistryResults base.Endpoint = "images/registry/results"
)

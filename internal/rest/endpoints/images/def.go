package images

import "github.com/telark/telark/internal/rest/base"

const (
	List       base.Endpoint = "inventory"
	Repository base.Endpoint = "inventory/repository"
	Compare    base.Endpoint = "inventory/repository/compare"
	// Vulnerability scans, read from the scanner; a POST on Scan queues one version again.
	Scan         base.Endpoint = "inventory/scan"
	ScanFindings base.Endpoint = "inventory/scan/findings"
	ScanDiff     base.Endpoint = "inventory/scan/diff"
	// The containers of one application's workloads.
	Application base.Endpoint = "inventory/application"
	// The registry reader's routes: what to read next, what it read, and which repositories may get a pull token.
	RegistryAccess  base.Endpoint = "inventory/registry"
	RegistryWork    base.Endpoint = "inventory/registry/work"
	RegistryResults base.Endpoint = "inventory/registry/results"
	RegistryPulls   base.Endpoint = "inventory/registry/pulls"
)

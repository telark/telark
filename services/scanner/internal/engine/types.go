package engine

import (
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
)

type (
	Settings struct {
		Binary         string
		CacheDir       string
		TempDir        string
		DBRepository   string
		JavaRepository string
		MaxImageMB     int
		ImageTimeout   time.Duration
		MatchTimeout   time.Duration
		DBTimeout      time.Duration
	}

	Trivy struct {
		settings Settings
	}

	// Result is what the scanner keeps of one match, whatever engine made it.
	Result struct {
		OS          string
		OSEndOfLife bool
		// False when the image has neither a known OS nor a package: there was nothing to match.
		Supported bool
		Findings  []imagedata.ScanFinding
	}

	tail struct {
		data []byte
	}

	pattern struct {
		text string
		err  error
	}

	metadata struct {
		UpdatedAt time.Time `json:"UpdatedAt"`
	}

	report struct {
		Metadata reportMetadata `json:"Metadata"`
		Results  []reportResult `json:"Results"`
	}

	reportMetadata struct {
		OS *reportOS `json:"OS"`
	}

	reportOS struct {
		Family string `json:"Family"`
		Name   string `json:"Name"`
		EOSL   bool   `json:"EOSL"`
	}

	reportResult struct {
		Target          string                `json:"Target"`
		Class           string                `json:"Class"`
		Type            string                `json:"Type"`
		Vulnerabilities []reportVulnerability `json:"Vulnerabilities"`
	}

	reportVulnerability struct {
		VulnerabilityID  string `json:"VulnerabilityID"`
		PkgName          string `json:"PkgName"`
		InstalledVersion string `json:"InstalledVersion"`
		FixedVersion     string `json:"FixedVersion"`
		Status           string `json:"Status"`
		Severity         string `json:"Severity"`
		SeveritySource   string `json:"SeveritySource"`
		Title            string `json:"Title"`
		PrimaryURL       string `json:"PrimaryURL"`
		// By source, such as "nvd" or "ghsa".
		CVSS map[string]reportCVSS `json:"CVSS"`
	}

	reportCVSS struct {
		V3Score float64 `json:"V3Score"`
		V4Score float64 `json:"V40Score"`
	}
)

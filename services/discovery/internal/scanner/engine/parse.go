package engine

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

func parse(dir string) (*Result, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrEngineOutput), err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(outputFile)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrEngineOutput), err)
	}
	defer func() { _ = file.Close() }()
	var r report
	if err := json.NewDecoder(io.LimitReader(file, maxOutputBytes)).Decode(&r); err != nil {
		return nil, fmt.Errorf(string(constants.ErrEngineOutput), err)
	}
	result := &Result{Supported: r.Metadata.OS != nil || len(r.Results) > none, Findings: []imagedata.ScanFinding{}}
	if system := r.Metadata.OS; system != nil {
		result.OS, result.OSEndOfLife = clean(system.Family+osSeparator+system.Name), system.EOSL
	}
	seen := map[string]bool{}
	for i := range r.Results {
		for j := range r.Results[i].Vulnerabilities {
			found := finding(&r.Results[i], &r.Results[i].Vulnerabilities[j])
			// One package installed at several paths is one finding.
			key := strings.Join([]string{found.ID, found.Package, found.Version, found.Type}, constants.FieldDelimiter)
			if !seen[key] {
				seen[key] = true
				result.Findings = append(result.Findings, found)
			}
		}
	}
	return result, nil
}

func finding(result *reportResult, v *reportVulnerability) imagedata.ScanFinding {
	return imagedata.ScanFinding{
		ID: clean(v.VulnerabilityID), Package: clean(v.PkgName), Version: clean(v.InstalledVersion),
		FixedVersion: clean(v.FixedVersion), Severity: severity(v.Severity), SeveritySource: clean(v.SeveritySource),
		Status: clean(v.Status), Title: clean(v.Title), URL: httpsOnly(clean(v.PrimaryURL)), Type: clean(result.Type),
		Target: target(result), Score: score(v),
	}
}

// The source that rated the severity comes first, then NVD, then the highest of the others.
func score(v *reportVulnerability) float64 {
	var highest float64
	for _, rated := range v.CVSS {
		highest = max(highest, rated.base())
	}
	return cmp.Or(v.CVSS[v.SeveritySource].base(), v.CVSS[sourceNVD].base(), highest)
}

// CVSS 3 before 4: most entries have it, so the scores of one table compare.
func (c reportCVSS) base() float64 {
	return cmp.Or(c.V3Score, c.V4Score)
}

// An OS result's target is the SBOM file's own path: only a package's own file says something.
func target(result *reportResult) string {
	if result.Class == classOS {
		return constants.EmptyString
	}
	return clean(result.Target)
}

func severity(name string) string {
	if imagedata.SeverityRank(name) == imagedata.SeverityRank(imagedata.SeverityUnknown) {
		return imagedata.SeverityUnknown
	}
	return name
}

func httpsOnly(link string) string {
	if strings.HasPrefix(link, schemeHTTPS) {
		return link
	}
	return constants.EmptyString
}

// The image's author wrote package names and paths: they reach a page as one printable, bounded line.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return dropRune
	}, text)
	return clip(text)
}

// clip bounds a text by its size as JSON, where "<" takes six bytes: the client's answer cap counts those.
func clip(text string) string {
	if jsonSize(text) <= constants.MaxFindingText {
		return text
	}
	size := constants.DefaultInitValue
	for i, r := range text {
		size += jsonSize(string(r))
		if size > constants.MaxFindingText {
			return text[:i]
		}
	}
	return text
}

func jsonSize(text string) int {
	quoted, _ := json.Marshal(text)
	return len(quoted) - constants.JSONQuotes
}

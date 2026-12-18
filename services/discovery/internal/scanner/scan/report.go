package scan

import (
	"cmp"
	"slices"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
)

// newReport dates each finding by the first match that held it: one that appears after the version's first scan was
// disclosed since, for the image did not change.
func newReport(image imagedata.RegistryImage, result *engine.Result, previous *imagedata.ScanReport, databaseAt, nowSec int64) *imagedata.ScanReport {
	summary := imagedata.ScanSummary{
		Repository: image.Repository, State: imagedata.ScanUnsupported, OS: result.OS, OSEndOfLife: result.OSEndOfLife,
		FirstScannedAt: nowSec, ScannedAt: nowSec, DBUpdatedAt: databaseAt,
	}
	known := map[string]int64{}
	if previous != nil {
		summary.FirstScannedAt = previous.Summary.FirstScannedAt
		for i := range previous.Findings {
			known[findingKey(&previous.Findings[i])] = previous.Findings[i].FirstSeenAt
		}
	}
	if !result.Supported {
		return &imagedata.ScanReport{Digest: image.Digest, Summary: summary, Findings: []imagedata.ScanFinding{}}
	}
	findings := slices.Clone(result.Findings)
	totals := &imagedata.ScanTotals{Total: len(findings)}
	for i := range findings {
		found := &findings[i]
		found.FirstSeenAt = nowSec
		if since, seen := known[findingKey(found)]; seen {
			found.FirstSeenAt = since
		}
		totals.Counts.Add(found.Severity)
		if found.FixedVersion != constants.EmptyString {
			totals.Fixable.Add(found.Severity)
		}
		if found.FirstSeenAt > summary.FirstScannedAt {
			totals.New.Add(found.Severity)
			totals.NewAt = max(totals.NewAt, found.FirstSeenAt)
		}
	}
	sortFindings(findings)
	summary.State, summary.Findings = imagedata.ScanScanned, totals
	return &imagedata.ScanReport{Digest: image.Digest, Summary: summary, Findings: findings}
}

func sortFindings(findings []imagedata.ScanFinding) {
	slices.SortFunc(findings, func(a, b imagedata.ScanFinding) int {
		return cmp.Or(
			cmp.Compare(imagedata.SeverityRank(b.Severity), imagedata.SeverityRank(a.Severity)),
			cmp.Compare(a.ID, b.ID), cmp.Compare(a.Package, b.Package), cmp.Compare(a.Version, b.Version),
		)
	})
}

// findingKey is what makes a finding the same one in another version: the vulnerability and the package, not its version.
func findingKey(found *imagedata.ScanFinding) string {
	return found.ID + constants.FieldDelimiter + found.Package
}

// Compare sets version b against version a: introduced is in b alone, resolved in a alone.
func Compare(a, b *imagedata.ScanReport) *imagedata.ScanDiff {
	introduced, unchanged := split(b.Findings, a.Findings)
	resolved, _ := split(a.Findings, b.Findings)
	return &imagedata.ScanDiff{
		A: a.Digest, B: b.Digest, Introduced: group(introduced), Resolved: group(resolved), Unchanged: group(unchanged),
	}
}

func split(findings, others []imagedata.ScanFinding) (alone, shared []imagedata.ScanFinding) {
	held := make(map[string]bool, len(others))
	for i := range others {
		held[findingKey(&others[i])] = true
	}
	for i := range findings {
		if held[findingKey(&findings[i])] {
			shared = append(shared, findings[i])
			continue
		}
		alone = append(alone, findings[i])
	}
	return alone, shared
}

func group(findings []imagedata.ScanFinding) imagedata.ScanDiffGroup {
	out := imagedata.ScanDiffGroup{Total: len(findings), Items: []imagedata.ScanFinding{}}
	for i := range findings {
		out.Counts.Add(findings[i].Severity)
		if findings[i].FixedVersion != constants.EmptyString {
			out.Fixable.Add(findings[i].Severity)
		}
	}
	out.Items = append(out.Items, findings[:min(len(findings), imagedata.MaxScanDiffItems)]...)
	return out
}

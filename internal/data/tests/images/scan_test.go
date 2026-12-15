package images_test

import (
	"testing"

	"github.com/telark/telark/internal/data/images"
)

const (
	one        = 1
	severities = 5
)

func TestScanCountsNameEverySeverity(t *testing.T) {
	var counts images.ScanCounts
	last := severities
	for _, severity := range []string{images.SeverityCritical, images.SeverityHigh, images.SeverityMedium, images.SeverityLow, "odd"} {
		counts.Add(severity)
		if rank := images.SeverityRank(severity); rank != last-one {
			t.Errorf("%s ranks %d, want %d", severity, rank, last-one)
		}
		last--
	}
	if counts != (images.ScanCounts{Critical: one, High: one, Medium: one, Low: one, Unknown: one}) {
		t.Fatalf("counts = %+v", counts)
	}
}

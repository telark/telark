package images

// Add counts one finding; a severity Telark does not name counts as unknown, never as none.
func (c *ScanCounts) Add(severity string) {
	switch severity {
	case SeverityCritical:
		c.Critical++
	case SeverityHigh:
		c.High++
	case SeverityMedium:
		c.Medium++
	case SeverityLow:
		c.Low++
	default:
		c.Unknown++
	}
}

// SeverityRank orders severities, the most severe highest.
func SeverityRank(severity string) int {
	switch severity {
	case SeverityCritical:
		return rankCritical
	case SeverityHigh:
		return rankHigh
	case SeverityMedium:
		return rankMedium
	case SeverityLow:
		return rankLow
	default:
		return rankUnknown
	}
}

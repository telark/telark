package constants

const (
	ScanUse   = "scan"
	ScanShort = "Turn the image vulnerability scanner on or off"
	ScanLong  = "telark scan enable and disable upgrade the release in place, as telark upgrade does: the installed chart " +
		"version and every value the release stores, with only services.scanner.enabled changed. The findings show on the " +
		"Images pages, and Settings > Images pauses scanning without removing the scanner."
	ScanEnableUse    = "enable"
	ScanEnableShort  = "Install the scanner, then wait for telark check to pass"
	ScanDisableUse   = "disable"
	ScanDisableShort = "Remove the scanner and its volume, which a later enable fills again"
)

const (
	KeyServices      = "services"
	KeyScanner       = "scanner"
	ValueScanner     = "services.scanner.enabled=%t"
	MsgScannerSwitch = "Setting services.scanner.enabled=%t on the installed %s, every other value kept.\n"
	ErrScannerTooOld = "the installed %s ships no image scanner: run telark upgrade first"
)

package keys

import (
	"errors"
	"regexp"
	"time"
)

const (
	noText = ""
	space  = " "
	none   = 0
	one    = 1

	idsFile     = "release-keys.json"
	periodsFile = "release-key-periods.json"
	idMark      = "/"

	checkInterval = 30 * time.Second
	checkTimeout  = 10 * time.Second
	fillTries     = 5
	// strangeFor is how long a value key can be unknown before it is a problem: a rotation reaches some mounts later.
	strangeFor = 5 * time.Minute
	// askTimeout is how long a record can wait for a check it asked for.
	askTimeout = 2 * time.Second
	maxUnknown = 8
	// silentFor is twice the longest silence of a quiet discovery: a bookmark each minute, told within 30 seconds.
	silentFor    = 3 * time.Minute
	maxProducers = 16

	// What a Problem is about.
	KeyValue       = "value"
	KeyFingerprint = "fingerprint"

	StateMissing   = "missing"
	StateDifferent = "different"
	StateUnusable  = "unusable"
	// StateStale is a discovery that runs with another key than the Secret has, or without one.
	StateStale   = "stale"
	StateDamaged = "damaged"
	StateUnread  = "unread"
	StateUnsaved = "unsaved"

	telarkSecret = "the %s Secret"
	ownSecret    = "the features.releases.keys.%s.existingSecret Secret"

	textMissing = "The %s key is missing: %s no longer has the key with the ID %s. " + fixRestore
	textNone    = "There is no %s key yet: %s does not exist or has no key in \"current\". Restore this Secret from your backup " +
		"if it had a key before. If it never had one, run helm upgrade for a Secret of Telark, or put a key in your own. " + fixReload
	textDifferent = "The %s key is not the one in use until now: %s has the key with the ID %s instead of %s. " + fixRestore
	textUnusable  = "The %s key cannot be used: in %s, %s. "
	textStale     = textRecord + "with another %s key (ID %s) than %s has (ID %s)."
	textAbsent    = textRecord + "without a %s key: %s must have a valid key in \"current\". "
	// The exporter cannot read this Secret, so it only tells which key belongs there.
	textAbsentKnown = textRecord + "without a %s key: %s must have the key with the ID %s. "
	textBehind      = textRecord + "without a %s key, but %s has the right one (ID %s). If this stays, the log of discovery says why."
	textRecord      = "The last record of a discovery replica was made "
	textLast        = " That record is from %s, and this changes with its next one."
	textDamaged     = "The file %s on the exporter volume, which names the release keys in use, is damaged or cannot be read: %s. " +
		"Stop the exporter, restore its volume from the backup, then start it again. No other service has to restart."
	textUnread  = "The %s key could not be checked: %s could not be read: %s. Telark tries again by itself."
	textUnsaved = "The %s key of %s is not used yet: %s. Telark tries again by itself."
	textUntil   = " Until then Telark keeps recording changes, without their values."

	fixRestore = "Restore this Secret from your backup. " + fixReload
	fixValid   = "Put a valid key there, or restore this Secret from your backup. " + fixReload
	fixReload  = "Discovery and the exporter read the Secret again by themselves within about 3 minutes, no restart is needed."
	fixRotate  = " If you are rotating the key, put the old one in \"previous\"."

	textSince   = " Problem since %s."
	textAtLeast = " Problem since at least %s."
	timeFormat  = "2006-01-02 15:04:05 MST"
	textLost    = " No backup? See %s."

	lostPage = "docs/lost-release-key.md"
	tagURL   = "https://github.com/telark/telark/blob/v%s/"

	errSave = "%w: %w"

	logPrefix  = "Releases: "
	logAgain   = "the release keys are usable again: values are stored"
	logUnsaved = "the time since when values are not stored cannot be saved, trying again: %s"
	logSealed  = "values written from %s until %s cannot be read: discovery sealed them with another %s key (ID %s) than %s has (ID %s)"
	logPeriods = "the times when values were not stored are damaged, and start again. %s: %s, kept as %q"
)

var (
	errNotSaved = errors.New("its ID cannot be saved on the exporter volume")
	errWrongKey = errors.New("the record was made with another release key, or without one")
	// released matches the versions that have a tag.
	released = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

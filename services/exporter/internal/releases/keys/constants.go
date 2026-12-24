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
	textStale     = "Discovery uses another %s key (ID %s) than %s has (ID %s). " + fixReload
	textAbsent    = "Discovery has no %s key: %s does not exist or has no valid key in \"current\". "
	// The exporter cannot read this Secret, so it only tells which key belongs there.
	textAbsentKnown = "Discovery has no %s key: %s must have the key with the ID %s. "
	textBehind      = "Discovery has no %s key, but %s has the right one (ID %s). The log of discovery says why. " + fixReload
	textDamaged     = "The file %s on the exporter volume, which names the release keys in use, is damaged or cannot be read: %s. " +
		"Stop the exporter, restore its volume from the backup, then start it again. No other service has to restart."
	textUnread  = "The %s key could not be checked: %s could not be read: %s. Telark tries again by itself."
	textUnsaved = "The %s key of %s is not used yet: %s. Telark tries again by itself."
	textUntil   = " Until then Telark keeps recording changes, without their values."

	fixRestore = "Restore this Secret from your backup. " + fixReload
	fixValid   = "Put a valid key there, or restore this Secret from your backup. " + fixReload
	fixReload  = "Once the right key is in the Secret, restart discovery. No restart of the exporter is needed."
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
	// released matches the versions that have a tag.
	released = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

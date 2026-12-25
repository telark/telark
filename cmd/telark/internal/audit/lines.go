package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/internal/releases/ingest"
)

// readLine returns the next line without its end, or fits=false for one longer than the listener takes.
func readLine(file *bufio.Reader) (line []byte, fits bool, err error) {
	fits = true
	for {
		part, err := file.ReadSlice(constants.LineEnd)
		if fits = fits && len(line)+len(part) < ingest.MaxBodyBytes; fits {
			line = append(line, part...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return bytes.TrimSpace(line), fits, err
		}
	}
}

// encoding/json refuses a body nested as deep as the API server takes it, but the listener reads such an event: dropping
// it here would let its author hide the change.
func readEvent(line []byte) (cut, ok bool) {
	var event auditEvent
	if err := json.Unmarshal(line, &event); err != nil {
		return false, strings.Contains(err.Error(), constants.AuditTooDeep)
	}
	_, cut = event.Annotations[ingest.TruncatedKey]
	return cut, event.Kind == constants.AuditEventKind && event.APIVersion == constants.AuditEventVersion &&
		event.AuditID != constants.EmptyString
}

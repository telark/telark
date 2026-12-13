package images

import "encoding/json"

// DecodeHealth reads one field of the health hash as a client returns it: nil for a missing or unreadable one.
func DecodeHealth(value any) *Health {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	var health Health
	if err := json.Unmarshal([]byte(text), &health); err != nil {
		return nil
	}
	return &health
}

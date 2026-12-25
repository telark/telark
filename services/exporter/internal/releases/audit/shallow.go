package audit

import "encoding/json"

// Read cuts values nested deeper than any field the decoder reads. One user's patch, nested as deep as the API server
// takes it, would otherwise pass encoding/json's own limit and refuse the whole batch, other users' events included.
func (s *shallow) Read(p []byte) (int, error) {
	for {
		n, err := s.source.Read(p)
		kept := s.filter(p[:n])
		if kept > none || err != nil || len(p) == none {
			return kept, err
		}
	}
}

func (s *shallow) filter(p []byte) int {
	kept := none
	for _, b := range p {
		if out, wanted := s.step(b); wanted {
			p[kept] = out
			kept++
		}
	}
	return kept
}

func (s *shallow) step(b byte) (byte, bool) {
	within := s.depth <= maxDepth
	switch {
	case s.lines && b == lineEnd:
		s.depth, s.quoted, s.escaped = none, false, false
		return b, true
	case s.escaped:
		s.escaped = false
	case s.quoted:
		s.escaped, s.quoted = b == '\\', b != '"'
	case b == '"':
		s.quoted = true
	case b == '{', b == '[':
		s.depth++
		if s.depth == maxDepth+one {
			return cutValue, true
		}
	case b == '}', b == ']':
		s.depth--
	default:
		// Every other byte only follows its surroundings.
	}
	return b, within
}

// The keys of a custom resource are its author's, and encoding/json matches struct fields in any letter case:
// a "Metadata" or a "\u212Aind" key would then stand in for the API server's own.
func fields(body json.RawMessage) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	return object, json.Unmarshal(body, &object) == nil
}

func field(object map[string]json.RawMessage, key string, into any) bool {
	raw, set := object[key]
	return !set || json.Unmarshal(raw, into) == nil
}

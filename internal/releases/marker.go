package releases

import "strings"

// Covers reports whether an erase takes this value, however late it arrives. The old side and the name go at any epoch:
// the first change after an erase still carries the erased text as its old side.
func (m *Marker) Covers(p *Place) bool {
	if m.Group != p.Group || m.Resource != p.Resource || m.Namespace != p.Namespace || m.Name != p.Name ||
		m.UID != emptyString && m.UID != p.UID || !within(p.Path, m.Path) && !within(m.Path, p.Path) {
		return false
	}
	return p.Side != SideNew || p.Epoch < m.Epoch
}

func within(path, root string) bool {
	rest, ok := strings.CutPrefix(path, root)
	return ok && (root == emptyString || rest == emptyString || strings.IndexAny(rest, pathDot+pathOpen) == none)
}

package releases

import "fmt"

var sides = []string{SideOld, SideNew, SideName}

// Format keeps a plain text out of every log line and error.
func (Text) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// Seal puts the texts of a diff into its record, which needs its producer, number and epoch by then. A text that cannot be
// sealed is dropped, and its change says why.
func (s Sealing) Seal(rec *Record, texts []Text) {
	for _, t := range texts {
		c := &rec.Write.Changes[t.change]
		ref, why := c.side(t.side)
		place := rec.place(c.Path, t.side)
		v, reason := s.value(&place, t.text)
		if reason != emptyString {
			*why = reason
			continue
		}
		*ref = v.Hash
		rec.Values = append(rec.Values, v)
	}
}

func (s Sealing) value(at *Place, text string) (Value, string) {
	if s.Off && at.Side != SideName {
		return Value{}, WhyOff
	}
	if s.Keys == nil {
		return Value{}, WhyNoKey
	}
	v, err := s.Keys.seal(at, text)
	if err != nil {
		return Value{}, WhyFailed
	}
	return v, emptyString
}

// Sealed gives each value the place it opens in. One that no change names could never be opened, so it is left out.
func (r *Record) Sealed() []Sealed {
	if r.Write == nil {
		return nil
	}
	places := map[string]Place{}
	for i := range r.Write.Changes {
		c := &r.Write.Changes[i]
		for _, side := range sides {
			if ref, _ := c.side(side); *ref != emptyString {
				places[*ref] = r.place(c.Path, side)
			}
		}
	}
	var out []Sealed
	for _, v := range r.Values {
		if at, ok := places[v.Hash]; ok {
			out = append(out, Sealed{Place: at, Value: v})
		}
	}
	return out
}

func (r *Record) place(path, side string) Place {
	return Place{
		Contract: Contract, Producer: r.Producer, Seq: r.Seq, Epoch: r.Epoch,
		Group: r.Group, Resource: r.Resource, Namespace: r.Namespace,
		Name: r.Write.Name, UID: r.Write.UID, Version: r.Write.Version, Path: path, Side: side,
	}
}

func (c *Change) side(name string) (ref, why *string) {
	switch name {
	case SideOld:
		return &c.Old, &c.NoOld
	case SideNew:
		return &c.New, &c.NoNew
	default:
		return &c.Name, &c.NoName
	}
}

// Quoted, no two places give the same bytes.
func (p *Place) bound() []byte {
	return fmt.Appendf(nil, boundFormat, p.Contract, p.Seq, p.Epoch, []string{
		p.Producer, p.Group, p.Resource, p.Namespace, p.Name, p.UID, p.Version, p.Path, p.Side,
	})
}

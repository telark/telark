package consumer

import (
	"fmt"

	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// offered returns the entries the ledger lacks of what the keeper offers. After a crash the keeper can offer what the ledger
// holds, so the whole ledger is read before the first one.
func (c *Consumer) offered(b *batch) ([]model.Entry, error) {
	b.periods = c.cfg.Keys.Pending()
	if len(b.periods) == none {
		return nil, nil
	}
	if err := c.recallPeriods(); err != nil {
		return nil, err
	}
	var entries []model.Entry
	for i := range b.periods {
		p := &b.periods[i]
		period := &model.Period{
			ID: p.ID, Key: p.Key, State: p.State, FoundID: p.FoundID, Start: p.Start, Exact: p.Exact, End: p.End,
		}
		if _, held := c.periods[keyOfPeriod(period)]; !held {
			entries = append(entries, model.Entry{Type: model.EntryPeriod, Period: period})
		}
	}
	return entries, nil
}

func (c *Consumer) recallPeriods() error {
	if c.periods != nil {
		return nil
	}
	held := map[periodKey]struct{}{}
	err := c.cfg.Ledger.Scan(none, func(entry model.Entry) error {
		if entry.Period != nil {
			held[keyOfPeriod(entry.Period)] = struct{}{}
		}
		return nil
	})
	if err == nil {
		c.periods = held
	}
	return err
}

// release only tidies up: what the keeper cannot let go of is offered again, and found in the ledger.
func (c *Consumer) release(periods []keys.Period) {
	for i := range periods {
		if err := c.cfg.Keys.Taken(&periods[i]); err != nil {
			lg.Warn(fmt.Sprintf(logTaken, err.Error()))
		}
	}
}

func keyOfPeriod(p *model.Period) periodKey { return periodKey{id: p.ID, ended: !p.End.IsZero()} }

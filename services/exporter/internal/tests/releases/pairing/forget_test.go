package pairing_test

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

// sizes reads how much the engine holds, which nothing else shows.
func sizes(e *pairing.Engine) map[string]int {
	held := reflect.ValueOf(e).Elem()
	all := map[string]int{}
	for _, name := range []string{"producers", "streams", "gapsSeen"} {
		all[name] = held.FieldByName(name).Len()
	}
	for streams := held.FieldByName("streams").MapRange(); streams.Next(); {
		all["feeds"] += streams.Value().Elem().FieldByName("feeds").Len()
	}
	return all
}

// Every hour discovery starts again under another name, after a while without any watch, and a namespace comes and goes.
func TestEngineForgetsWhatIsLongGone(t *testing.T) {
	const days, perHour, most = 4, 60, 60
	b := newBench(pairing.Defaults(true), configMap)
	for minute := range days * int(day/time.Minute) {
		now := after(time.Duration(minute) * time.Minute)
		b.beat(now)
		name, at := "pod-"+strconv.Itoa(minute/perHour), minute%perHour
		short := releases.Record{Kind: releases.KindOpen, At: now, Producer: name, Resource: configMap, Namespace: "of-" + name, Last: true}
		switch at {
		case one:
			b.list(name, releases.OpenStart, time.Time{}, now, true)
			short.Reason, short.Since = releases.OpenNamespace, now
			b.told(&short)
		case perHour - two:
			short.Kind = releases.KindClose
			b.told(&short)
		case none, perHour - one:
			// Nobody watches.
		default:
			b.recordOf(name, &releases.Record{Kind: releases.KindProgress, At: now,
				Through: []releases.StreamPos{{Resource: configMap, Namespace: namespace, Through: now}}}, false)
		}
		b.tick(now)
		b.disk, b.out = disk{}, nil
	}
	for what, n := range sizes(b.engine) {
		if n > most {
			t.Errorf("%s = %d after %d days, want at most those of the last one", what, n, days)
		}
	}
}

// told gives the engine a record of any namespace.
func (b *bench) told(rec *releases.Record) {
	b.seqs[rec.Producer]++
	rec.Seq = b.seqs[rec.Producer]
	b.engine.Record(rec, none)
}

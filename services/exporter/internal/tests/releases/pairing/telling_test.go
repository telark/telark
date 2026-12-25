package pairing_test

import (
	"testing"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

func TestNothingIsToldOfAnUnknownWrite(t *testing.T) {
	t.Parallel()
	w := modified(v10, v11)
	rec := &releases.Record{Kind: releases.KindWrite, Producer: producer, Seq: one, At: t0, Resource: configMap, Namespace: namespace, Write: &w}
	if got := pairing.New(pairing.Defaults(true), t0).Telling(rec); got != (pairing.Telling{}) {
		t.Errorf("Telling = %+v, want nothing", got)
	}
}

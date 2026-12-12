// internal/integration/helpers_test.go
package integration_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

func cloudAt(t *testing.T, tick int) *cloud.Cloud {
	t.Helper()
	c, err := cloud.Open(t.TempDir(), fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= tick; i++ {
		if err := advance(c, i); err != nil {
			t.Fatal(err)
		}
	}
	return c
}
func event(id string, seq, tick int, c domain.Config) domain.Event {
	at := fixtureScenario().TimeAt(fixtureStart, tick)
	q := c.Quote(at)
	return domain.Event{ID: fmt.Sprintf("%s-%06d", id, seq), Machine: id, Sequence: seq, Tick: tick, SoldAt: at, Version: c.Version, Currency: c.Currency, Lines: []domain.Line{{Product: c.Product, Quantity: 1, UnitPrice: q.Price, PromotionID: q.PromotionID}}}
}
func apply(t *testing.T, c *cloud.Cloud, e domain.Event, want domain.ResultStatus) {
	t.Helper()
	r, err := c.Apply(e.Machine, e)
	if err != nil || r.Status != want {
		t.Fatalf("got %+v %v; want %s", r, err, want)
	}
}

type faultStore struct {
	snapshot.File[domain.CloudState]
	save func(domain.CloudState) error
}

func (s *faultStore) Save(v domain.CloudState) error {
	if s.save != nil {
		return s.save(v)
	}
	return s.File.Save(v)
}

var fixtureStart = time.Unix(1700000000, 0).UTC()

func fixtureScenario() scenario.Scenario {
	s, err := scenario.Load("../../configs/scenario.json")
	if err != nil {
		panic(err)
	}
	return s
}
func fixtureState() domain.CloudState { return fixtureScenario().InitialState(fixtureStart) }
func advance(c *cloud.Cloud, tick int) error {
	s := c.Snapshot()
	return c.Advance(tick, fixtureScenario().PublicationAt(tick, s.Config.Version, s.StartedAt))
}

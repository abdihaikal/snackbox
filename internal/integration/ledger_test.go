// internal/integration/ledger_test.go
package integration_test

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

func TestReplayAndConflict(t *testing.T) {
	c := cloudAt(t, 1)
	id := scenario.MachineID(0)
	e := event(id, 1, 1, c.Snapshot().Config)
	apply(t, c, e, "applied")
	apply(t, c, e, "duplicate")
	e.Lines[0].Quantity = 2
	apply(t, c, e, "conflict")
	m := c.Snapshot().Machines[id]
	if m.Stock != 99 || m.Sales != 1 || m.Revenue != 150 {
		t.Fatal(m)
	}
}

func TestInvalidSecondLineNoPartialEffect(t *testing.T) {
	c := cloudAt(t, 1)
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	e.Lines = append(e.Lines, domain.Line{Product: fixtureScenario().Product, Quantity: -1, UnitPrice: 150})
	apply(t, c, e, "rejected")
	if c.Snapshot().Machines[e.Machine].Stock != 100 || len(c.Snapshot().Ledger) != 0 {
		t.Fatal("partial mutation")
	}
}

func TestAtomicMultiline(t *testing.T) {
	c := cloudAt(t, 1)
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	e.Lines = append(e.Lines, domain.Line{Product: fixtureScenario().Product, Quantity: 2, UnitPrice: 150})
	apply(t, c, e, "applied")
	m := c.Snapshot().Machines[e.Machine]
	if m.Stock != 97 || m.Revenue != 450 || m.Units != 3 || m.Sales != 1 {
		t.Fatal(m)
	}
}

func TestFailedCommitAndRestart(t *testing.T) {
	dir := t.TempDir()
	store := &faultStore{File: snapshot.File[domain.CloudState]{Path: filepath.Join(dir, "cloud.json")}}
	c, err := cloud.OpenStore(store, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if err = advance(c, 1); err != nil {
		t.Fatal(err)
	}
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	store.save = func(domain.CloudState) error { return errors.New("injected write failure") }
	if _, err := c.Apply(e.Machine, e); err == nil {
		t.Fatal("ACK on failure")
	}
	if c.Ready() || len(c.Snapshot().Ledger) != 0 {
		t.Fatal("unsafe state")
	}
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	apply(t, c, e, "applied")
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	apply(t, c, e, "duplicate")
	if c.Snapshot().Machines[e.Machine].Stock != 99 {
		t.Fatal("restart changed stock")
	}
}

func TestAmbiguousCommit(t *testing.T) {
	dir := t.TempDir()
	store := &faultStore{File: snapshot.File[domain.CloudState]{Path: filepath.Join(dir, "cloud.json")}}
	c, err := cloud.OpenStore(store, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if err = advance(c, 1); err != nil {
		t.Fatal(err)
	}
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	store.save = func(s domain.CloudState) error {
		if err := store.File.Save(s); err != nil {
			return err
		}
		return errors.New("injected error after durable write")
	}
	if _, err = c.Apply(e.Machine, e); err == nil {
		t.Fatal("ambiguous commit acknowledged")
	}
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	apply(t, c, e, "duplicate")
	if c.Snapshot().Machines[e.Machine].Stock != 99 {
		t.Fatal("double applied")
	}
}

func TestConcurrentSalesAndDuplicates(t *testing.T) {
	c := cloudAt(t, 1)
	id := scenario.MachineID(0)
	cfg := c.Snapshot().Config
	var wg sync.WaitGroup
	for i := 1; i <= 20; i++ {
		for j := 0; j < 3; j++ {
			wg.Add(1)
			go func(seq int) {
				defer wg.Done()
				r, err := c.Apply(id, event(id, seq, 1, cfg))
				if err != nil || (r.Status != "applied" && r.Status != "duplicate") {
					t.Errorf("%+v %v", r, err)
				}
			}(i)
		}
	}
	wg.Wait()
	m := c.Snapshot().Machines[id]
	if m.Stock != 80 || m.Sales != 20 || m.Revenue != 3000 {
		t.Fatal(m)
	}
}

func TestHistoricalConfig(t *testing.T) {
	c := cloudAt(t, 20)
	id := scenario.MachineID(0)
	old := c.Snapshot().History[2]
	e := event(id, 1, 5, old)
	apply(t, c, e, "applied")
	if c.Snapshot().Machines[id].Revenue != 120 {
		t.Fatal("historical price lost")
	}
}

func TestSnapshotDoesNotExposeMutableLedger(t *testing.T) {
	c := cloudAt(t, 1)
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	apply(t, c, e, "applied")
	e.Lines[0].Quantity = 2
	v := c.Snapshot()
	v.Ledger[e.ID].Event.Lines[0].Quantity = 3
	if c.Snapshot().Ledger[e.ID].Event.Lines[0].Quantity != 1 {
		t.Fatal("mutable alias")
	}
}

func TestEquivalentTimestampReplay(t *testing.T) {
	c := cloudAt(t, 1)
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	apply(t, c, e, "applied")
	e.SoldAt = e.SoldAt.In(time.FixedZone("offset", 7*3600))
	apply(t, c, e, "duplicate")
	if c.Snapshot().Machines[e.Machine].Sales != 1 {
		t.Fatal("timestamp representation caused duplicate effect")
	}
}

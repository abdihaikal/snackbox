// internal/integration/recovery_test.go
package integration_test

import (
	"path/filepath"
	"testing"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/deviceclient"
	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/simulator"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

func TestCorruptProjectionRejectedOnRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if err = advance(c, 1); err != nil {
		t.Fatal(err)
	}
	e := event(scenario.MachineID(0), 1, 1, c.Snapshot().Config)
	apply(t, c, e, "applied")
	s := c.Snapshot()
	m := s.Machines[e.Machine]
	m.Revenue++
	s.Machines[e.Machine] = m
	if err = snapshot.Save(filepath.Join(dir, "cloud.json"), s); err != nil {
		t.Fatal(err)
	}
	if _, err = cloud.Open(dir, fixtureState()); err == nil {
		t.Fatal("accepted corrupted projection")
	}
}

func TestCorruptEdgeJournalRejectedOnRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	client := deviceclient.New("http://127.0.0.1:1", nil)
	if _, err := simulator.Open(dir, c, client, fixtureScenario()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, scenario.MachineID(0)+".json")
	e, err := snapshot.Load(path, domain.EdgeState{})
	if err != nil {
		t.Fatal(err)
	}
	e.Stock--
	if err = snapshot.Save(path, e); err != nil {
		t.Fatal(err)
	}
	if _, err = simulator.Open(dir, c, client, fixtureScenario()); err == nil {
		t.Fatal("accepted corrupt local stock")
	}
}

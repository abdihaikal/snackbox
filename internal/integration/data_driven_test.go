// internal/integration/data_driven_test.go
package integration_test

import (
	"context"
	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/deviceclient"
	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/httpapi"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/simulator"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAlternateScenarioAndClock(t *testing.T) {
	sc, err := scenario.Load("../../configs/scenario-alternate.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	start := time.Now().UTC().Truncate(time.Second)
	c, err := cloud.Open(dir, sc.InitialState(start))
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := deviceclient.NewTokens(sc.IDs())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.Private(c, tokens))
	defer srv.Close()
	sim, err := simulator.Open(dir, c, deviceclient.New(srv.URL, tokens), sc)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= sc.MaxTicks; i++ {
		if err = sim.Step(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	v := sim.View()
	if !v.Converged || v.FleetSize != sc.FleetSize || v.Desired.Currency != sc.Currency || v.Desired.Product != sc.Product || v.Desired.Base != 310 || !v.SimulatedTime.Equal(start.Add(time.Duration(sc.MaxTicks)*sc.Duration())) {
		t.Fatalf("bad alternate view %+v", v)
	}
	equalPromo := false
	var revenue int64
	for _, r := range c.Snapshot().Ledger {
		if r.Event.Currency != sc.Currency {
			t.Fatal("wrong currency")
		}
		for _, l := range r.Event.Lines {
			if l.Product != sc.Product {
				t.Fatal("wrong SKU")
			}
			if l.PromotionID == "TEA-PROMO" && l.UnitPrice == 275 {
				equalPromo = true
			}
			revenue += int64(l.UnitPrice) * int64(l.Quantity)
		}
	}
	if !equalPromo || revenue != v.Revenue {
		t.Fatal("promotion identity or revenue wrong")
	}
	reopened, err := cloud.Open(dir, sc.InitialState(start.Add(time.Hour)))
	if err != nil || !reopened.Snapshot().StartedAt.Equal(start) {
		t.Fatal("restart changed clock", err)
	}
	sc.Base++
	if _, err = cloud.Open(dir, sc.InitialState(start)); err == nil {
		t.Fatal("scenario change accepted on existing ledger")
	}
	t.Logf("alternate scenario: fleet=%d sales=%d promo=%d revenue=%d %s", v.FleetSize, v.Applied, v.PromoSales, v.Revenue, v.Desired.Currency)
}

type cancelAfterCommit struct {
	*deviceclient.Client
	cancel context.CancelFunc
	called bool
}

func (c *cancelAfterCommit) Upload(ctx context.Context, id string, b domain.Batch) (domain.Receipt, error) {
	r, err := c.Client.Upload(ctx, id, b)
	if err == nil && !c.called {
		c.called = true
		c.cancel()
		return domain.Receipt{}, context.Canceled
	}
	return r, err
}
func TestResumePartialTickWithoutRepeatingVend(t *testing.T) {
	sc := fixtureScenario()
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := deviceclient.NewTokens(sc.IDs())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.Private(c, tokens))
	defer srv.Close()
	client := deviceclient.New(srv.URL, tokens)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fault := &cancelAfterCommit{Client: client, cancel: cancel}
	sim, err := simulator.Open(dir, c, fault, sc)
	if err != nil {
		t.Fatal(err)
	}
	if err = sim.Step(ctx); err == nil || !fault.called {
		t.Fatal("expected interruption")
	}
	srv.Close()
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	srv = httptest.NewServer(httpapi.Private(c, tokens))
	defer srv.Close()
	client = deviceclient.New(srv.URL, tokens)
	sim, err = simulator.Open(dir, c, client, sc)
	if err != nil {
		t.Fatal(err)
	}
	if err = sim.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sim.View().Tick != 1 {
		t.Fatal("interrupted tick skipped")
	}
	for _, m := range sim.View().Machines {
		if m.Recorded > 1 {
			t.Fatal("duplicate local vend")
		}
	}
	for i := 0; i < sc.MaxTicks && sim.View().State != "finished"; i++ {
		if err = sim.Step(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if !sim.View().Converged || sim.View().State != "finished" {
		t.Fatal("recovered run did not converge")
	}
}

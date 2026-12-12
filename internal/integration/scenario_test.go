// internal/integration/scenario_test.go
package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/deviceclient"
	"github.com/abdihaikal/snackbox/internal/httpapi"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/simulator"
)

func TestScenarioAndRestart(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := deviceclient.NewTokens(fixtureScenario().IDs())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.Private(c, tokens))
	s, err := simulator.Open(dir, c, deviceclient.New(srv.URL, tokens), fixtureScenario())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i := 1; i <= 7; i++ {
		if err = s.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	v := s.View()
	if v.Machines[0].Online || v.Machines[0].Version != 1 || v.Machines[0].Pending == 0 || v.DuplicateACKs == 0 || v.LostACKs != 1 || v.Machines[2].Price != 120 {
		t.Fatalf("unexpected offline evidence %+v", v)
	}
	srv.Close()
	c, err = cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	srv = httptest.NewServer(httpapi.Private(c, tokens))
	defer srv.Close()
	s, err = simulator.Open(dir, c, deviceclient.New(srv.URL, tokens), fixtureScenario())
	if err != nil {
		t.Fatal(err)
	}
	if s.View().Pending != v.Pending {
		t.Fatal("journal not retained")
	}
	for i := 8; i <= fixtureScenario().MaxTicks; i++ {
		if err = s.Step(ctx); err != nil {
			t.Fatal(err)
		}
		if i == 8 && (s.View().Machines[0].Version != 2 || s.View().Machines[0].Pending != 0) {
			t.Fatal("reconnect did not drain")
		}
		if i == 10 && s.View().Machines[2].Price != 150 {
			t.Fatal("offline promo did not expire")
		}
	}
	v = s.View()
	if !v.Converged || !v.StockInvariant || !v.LedgerInvariant || v.Pending != 0 || v.Quarantined != 0 || v.Recorded != v.Applied || v.PromoSales == 0 || v.OfflineSales == 0 || v.State != "finished" {
		t.Fatalf("not converged: %+v", v)
	}
	t.Logf("scenario final: recorded=%d applied=%d pending=%d duplicate=%d offline=%d promo=%d revenue_minor=%d", v.Recorded, v.Applied, v.Pending, v.DuplicateACKs, v.OfflineSales, v.PromoSales, v.Revenue)
	pub := httpapi.Public(c, s)
	for _, path := range []string{"/", "/api/status", "/healthz", "/readyz"} {
		w := httptest.NewRecorder()
		pub.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s %d", path, w.Code)
		}
		if path == "/" && (!strings.Contains(w.Body.String(), "SnackBox") || !strings.Contains(w.Body.String(), scenario.MachineID(0))) {
			t.Fatal("dashboard missing rendered content")
		}
	}
	w := httptest.NewRecorder()
	pub.ServeHTTP(w, httptest.NewRequest("POST", "/v1/machines/"+scenario.MachineID(0)+"/sales", nil))
	if w.Code != 404 {
		t.Fatal("public mutation route exposed")
	}
}

func TestConfigFailureDoesNotBlockSales(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := deviceclient.NewTokens(fixtureScenario().IDs())
	if err != nil {
		t.Fatal(err)
	}
	private := httpapi.Private(c, tokens)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/config") {
			http.Error(w, "injected config outage", 503)
			return
		}
		private.ServeHTTP(w, r)
	}))
	defer srv.Close()
	s, err := simulator.Open(dir, c, deviceclient.New(srv.URL, tokens), fixtureScenario())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := s.Step(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	v := s.View()
	if v.Desired.Version != 2 || v.Machines[1].Version != 1 || v.Machines[1].Applied == 0 || v.DuplicateACKs == 0 || !v.LedgerInvariant {
		t.Fatalf("config outage prevented independent historical sales: %+v", v)
	}
}

func TestIncompleteFinalScenarioFailsClosed(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := deviceclient.NewTokens(fixtureScenario().IDs())
	if err != nil {
		t.Fatal(err)
	}
	s, err := simulator.Open(dir, c, deviceclient.New("http://127.0.0.1:1", tokens), fixtureScenario())
	if err != nil {
		t.Fatal(err)
	}
	// Model an interrupted/failed run at its final persisted tick.
	for i := 1; i <= fixtureScenario().MaxTicks; i++ {
		if err := advance(c, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Run(context.Background(), time.Millisecond); err == nil || s.View().State != "halted" {
		t.Fatal("incomplete scenario reported successful")
	}
	w := httptest.NewRecorder()
	httpapi.Public(c, s).ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 {
		t.Fatalf("incomplete readiness: %d", w.Code)
	}
	if _, err := simulator.Open(dir, c, deviceclient.New("http://127.0.0.1:1", tokens), fixtureScenario()); err == nil {
		t.Fatal("restart accepted incomplete final evidence")
	}
}

func TestStatusViewDoesNotExposeMutableSlice(t *testing.T) {
	dir := t.TempDir()
	c, err := cloud.Open(dir, fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	s, err := simulator.Open(dir, c, deviceclient.New("http://127.0.0.1:1", nil), fixtureScenario())
	if err != nil {
		t.Fatal(err)
	}
	v := s.View()
	v.Machines[0].ID = "mutated"
	if s.View().Machines[0].ID != scenario.MachineID(0) {
		t.Fatal("published view escaped")
	}
}

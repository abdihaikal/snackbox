// internal/scenario/scenario_test.go
package scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdihaikal/snackbox/internal/scenario"
)

func TestScenarioValidation(t *testing.T) {
	s, err := scenario.Load("../../configs/scenario.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*scenario.Scenario){func(s *scenario.Scenario) { s.FleetSize = 51 }, func(s *scenario.Scenario) { s.MaxBatch = 33 }, func(s *scenario.Scenario) { s.Currency = "usd" }, func(s *scenario.Scenario) { s.Base = -1 }, func(s *scenario.Scenario) { s.Publications = nil }, func(s *scenario.Scenario) { s.TickDuration = "invalid" }, func(s *scenario.Scenario) { s.DrainFrom = s.SalesUntil }} {
		copy := s
		mutate(&copy)
		if copy.Validate() == nil {
			t.Fatal("accepted invalid scenario")
		}
	}
	p := filepath.Join(t.TempDir(), "invalid.json")
	for _, input := range []string{"{} {}", `{"unknown":true}`, strings.Repeat(" ", 131073)} {
		if err = os.WriteFile(p, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = scenario.Load(p); err == nil {
			t.Fatal("accepted malformed scenario")
		}
	}
}

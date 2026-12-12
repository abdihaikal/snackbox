// internal/app/config_test.go
package app

import (
	"strings"
	"testing"
	"time"
)

func TestReadConfig(t *testing.T) {
	for _, tc := range []struct{ name, key, value, wantError string }{
		{"valid", "TICK_INTERVAL", "50ms", ""},
		{"upper boundary", "TICK_INTERVAL", "1m", ""},
		{"missing port", "PORT", "", "PORT"},
		{"invalid port", "PORT", "65536", "PORT"},
		{"zero port", "PORT", "0", "PORT"},
		{"missing data", "DATA_DIR", " ", "DATA_DIR"},
		{"missing scenario", "SCENARIO_FILE", "", "SCENARIO_FILE"},
		{"too fast", "TICK_INTERVAL", "2ms", "TICK_INTERVAL"},
		{"below boundary", "TICK_INTERVAL", "49ms", "TICK_INTERVAL"},
		{"above boundary", "TICK_INTERVAL", "61s", "TICK_INTERVAL"},
		{"invalid duration", "TICK_INTERVAL", "abc", "TICK_INTERVAL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PORT", "8080")
			t.Setenv("DATA_DIR", "./data")
			t.Setenv("SCENARIO_FILE", "./configs/scenario.json")
			t.Setenv("TICK_INTERVAL", "2s")
			t.Setenv(tc.key, tc.value)
			c, err := readConfig()
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %s error; got %v", tc.wantError, err)
				}
				return
			}
			d, _ := time.ParseDuration(tc.value)
			if err != nil || c.port != 8080 || c.dir != "./data" || c.scenarioFile != "./configs/scenario.json" || c.interval != d {
				t.Fatalf("config=%+v err=%v", c, err)
			}
		})
	}
}

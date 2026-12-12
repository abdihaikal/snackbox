// internal/app/config.go
package app

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	dir          string
	port         int
	interval     time.Duration
	scenarioFile string
}

func readConfig() (config, error) {
	dir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if len(dir) == 0 {
		return config{}, errors.New("invalid DATA_DIR")
	}

	sc := strings.TrimSpace(os.Getenv("SCENARIO_FILE"))
	if sc == "" {
		return config{}, errors.New("SCENARIO_FILE is required")
	}

	port, err := strconv.Atoi(os.Getenv("PORT"))
	if err != nil || port < 1 || port > 65535 {
		return config{}, errors.New("invalid PORT")
	}

	interval, err := time.ParseDuration(os.Getenv("TICK_INTERVAL"))
	if err != nil || interval < 50*time.Millisecond || interval > time.Minute {
		return config{}, errors.New(
			"TICK_INTERVAL must be between 50ms and 1m",
		)
	}

	return config{
		dir:          dir,
		port:         port,
		interval:     interval,
		scenarioFile: sc,
	}, nil
}

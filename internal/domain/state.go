// internal/domain/state.go
package domain

import "time"

type CloudMachine struct {
	Stock   int   `json:"stock"`
	Sales   int   `json:"sales"`
	Units   int   `json:"units"`
	Revenue int64 `json:"revenue_minor"`
}

type Recorded struct {
	Event  Event    `json:"event"`
	Digest [32]byte `json:"digest"`
}

type CloudState struct {
	ScenarioDigest string                  `json:"scenario_digest"`
	StartedAt      time.Time               `json:"started_at"`
	TickDuration   time.Duration           `json:"tick_duration_ns"`
	InitialStock   map[string]int          `json:"initial_stock"`
	Schema         int                     `json:"schema"`
	Tick           int                     `json:"tick"`
	Config         Config                  `json:"config"`
	History        map[int]Config          `json:"history"`
	Machines       map[string]CloudMachine `json:"machines"`
	Ledger         map[string]Recorded     `json:"ledger"`
}

type Quarantined struct {
	Event  Event  `json:"event"`
	Reason string `json:"reason"`
}

type EdgeState struct {
	ProcessedTick int           `json:"processed_tick"`
	CompletedTick int           `json:"completed_tick"`
	Schema        int           `json:"schema"`
	ID            string        `json:"id"`
	Config        Config        `json:"config"`
	Sequence      int           `json:"sequence"`
	Stock         int           `json:"stock"`
	Pending       []Event       `json:"pending"`
	Quarantine    []Quarantined `json:"quarantine"`
	Acknowledged  int           `json:"acknowledged"`
	Online        bool          `json:"online"`
	LastSeen      int           `json:"last_seen_tick"`
	DuplicateACKs int           `json:"duplicate_acks"`
	LostACKs      int           `json:"lost_acks"`
	RetryAt       int           `json:"retry_at_tick"`
	Failures      int           `json:"failures"`
	PromoSales    int           `json:"promo_sales"`
	OfflineSales  int           `json:"offline_sales"`
}

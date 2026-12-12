// internal/scenario/scenario.go
package scenario

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/protocol"
)

type Connectivity struct {
	Machine int  `json:"machine"`
	Start   int  `json:"start_tick"`
	End     int  `json:"end_tick"`
	Online  bool `json:"online"`
}

type Publication struct {
	Tick  int    `json:"publish_tick"`
	Base  int    `json:"base_price_minor"`
	ID    string `json:"promotion_id,omitempty"`
	Promo int    `json:"promo_price_minor"`
	Start int    `json:"start_tick"`
	End   int    `json:"end_tick"`
}

type Scenario struct {
	FleetSize       int            `json:"fleet_size"`
	InitialStock    int            `json:"initial_stock"`
	Product         string         `json:"product_id"`
	Currency        string         `json:"currency"`
	Base            int            `json:"base_price_minor"`
	MaxTicks        int            `json:"max_ticks"`
	SalesUntil      int            `json:"sales_until_tick"`
	DrainFrom       int            `json:"drain_from_tick"`
	TickDuration    string         `json:"tick_duration"`
	StartAt         time.Time      `json:"start_at,omitempty"`
	Seed            uint64         `json:"seed"`
	OfflinePercent  int            `json:"offline_percent"`
	SaleNumerator   int            `json:"sale_chance_numerator"`
	SaleDenominator int            `json:"sale_chance_denominator"`
	MaxBatch        int            `json:"max_batch_size"`
	GuaranteedSales []int          `json:"guaranteed_sale_machines"`
	LostACKMachine  int            `json:"lost_ack_machine"`
	Connectivity    []Connectivity `json:"connectivity"`
	Publications    []Publication  `json:"publications"`
}

func MachineID(i int) string { return fmt.Sprintf("SB-%04d", i+1) }

func (s Scenario) config(p Publication, version int, start time.Time) domain.Config {
	c := domain.Config{
		Version:     version,
		Product:     s.Product,
		Currency:    s.Currency,
		Base:        p.Base,
		Promo:       p.Promo,
		PromotionID: p.ID,
	}

	if p.ID != "" {
		c.Start = s.TimeAt(start, p.Start)
		c.End = s.TimeAt(start, p.End)
	}

	return c
}

func (s Scenario) InitialConfig() domain.Config {
	return domain.Config{Version: 1, Product: s.Product, Currency: s.Currency, Base: s.Base}
}

func (s Scenario) InitialState(now time.Time) domain.CloudState {
	start := s.StartAt
	if start.IsZero() {
		start = now
	}

	start = start.UTC().Truncate(time.Second)
	c := s.InitialConfig()

	state := domain.CloudState{
		Schema:         domain.SnapshotSchema,
		ScenarioDigest: s.Digest(),
		StartedAt:      start,
		TickDuration:   s.Duration(),
		InitialStock:   map[string]int{},
		Config:         c,
		History:        map[int]domain.Config{1: c},
		Machines:       map[string]domain.CloudMachine{},
		Ledger:         map[string]domain.Recorded{},
	}

	for _, id := range s.IDs() {
		state.InitialStock[id] = s.InitialStock
		state.Machines[id] = domain.CloudMachine{Stock: s.InitialStock}
	}

	return state
}

func (s Scenario) IDs() []string {
	ids := make([]string, s.FleetSize)
	for i := range ids {
		ids[i] = MachineID(i)
	}
	return ids
}

func (s Scenario) Digest() string {
	b, _ := json.Marshal(s)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (s Scenario) Duration() time.Duration {
	d, _ := time.ParseDuration(s.TickDuration)
	return d
}

func (s Scenario) PublicationAt(tick, version int, start time.Time) *domain.Config {
	for _, p := range s.Publications {
		if p.Tick == tick {
			c := s.config(p, version+1, start)
			return &c
		}
	}
	return nil
}

func (s Scenario) TimeAt(start time.Time, tick int) time.Time {
	return start.Add(time.Duration(tick) * s.Duration()).UTC()
}

func (s Scenario) Validate() error {
	if s.FleetSize < 10 ||
		s.FleetSize > 50 ||
		s.InitialStock < 1 ||
		s.InitialStock > 10000 ||
		s.MaxTicks < 12 ||
		s.MaxTicks > 300 ||
		s.SalesUntil < 1 ||
		s.SalesUntil >= s.DrainFrom ||
		s.DrainFrom >= s.MaxTicks ||
		s.MaxBatch < 1 ||
		s.MaxBatch > protocol.MaxBatch ||
		s.Duration() < time.Second ||
		s.Duration() > time.Hour ||
		s.OfflinePercent < 1 ||
		s.OfflinePercent > 99 ||
		s.SaleDenominator < 1 ||
		s.SaleDenominator > 10000 ||
		s.SaleNumerator < 1 ||
		s.SaleNumerator > s.SaleDenominator ||
		s.LostACKMachine < 1 ||
		s.LostACKMachine > s.FleetSize {
		return errors.New("invalid scenario bounds or sync policy")
	}

	if !s.StartAt.IsZero() && (s.StartAt.UTC().Year() < 1 || s.TimeAt(s.StartAt, s.MaxTicks).Year() > 9999) {
		return errors.New("scenario clock exceeds RFC 3339 range")
	}

	if !s.InitialConfig().Valid() {
		return errors.New("invalid initial business configuration")
	}

	for _, i := range s.GuaranteedSales {
		if i < 1 || i > s.FleetSize {
			return errors.New("invalid guaranteed sale machine")
		}
	}

	for i, v := range s.Connectivity {
		if v.Machine < 1 || v.Machine > s.FleetSize || v.Start < 1 || v.End <= v.Start || v.End > s.DrainFrom {
			return errors.New("invalid connectivity interval")
		}
		for _, old := range s.Connectivity[:i] {
			if old.Machine == v.Machine && old.Start < v.End && v.Start < old.End {
				return errors.New("overlapping connectivity overrides")
			}
		}
	}

	if len(s.Publications) == 0 {
		return errors.New("at least one promotion publication required")
	}

	last := 0
	hasPromo := false
	ids := map[string]bool{}
	for _, p := range s.Publications {
		if p.Tick <= last || p.Tick > s.SalesUntil {
			return errors.New("publication ticks must be ordered and within sales window")
		}
		last = p.Tick
		if p.ID != "" {
			if ids[p.ID] || p.Start < p.Tick || p.End <= p.Start || p.End > s.SalesUntil+1 {
				return errors.New("invalid or duplicate promotion")
			}
			ids[p.ID] = true
			hasPromo = true
		} else if p.Start != 0 || p.End != 0 || p.Promo != 0 {
			return errors.New("base-only publication must omit promotion values")
		}
		if !s.config(p, 2, time.Unix(0, 0).UTC()).Valid() {
			return errors.New("invalid publication configuration")
		}
	}

	if !hasPromo {
		return errors.New("scenario must contain a timed promotion")
	}
	return nil
}

func Load(path string) (Scenario, error) {
	var s Scenario

	f, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer f.Close()

	const maxBytes = 128 << 10
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return s, err
	}

	if len(b) > maxBytes {
		return s, errors.New("scenario exceeds size limit")
	}

	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&s); err != nil {
		return s, err
	}

	if d.Decode(new(any)) != io.EOF {
		return s, errors.New("trailing scenario JSON")
	}

	var raw struct {
		Base         *int `json:"base_price_minor"`
		Publications []struct {
			Base  *int `json:"base_price_minor"`
			Promo *int `json:"promo_price_minor"`
		} `json:"publications"`
	}
	if err = json.Unmarshal(b, &raw); err != nil {
		return s, err
	}
	if raw.Base == nil {
		return s, errors.New("base_price_minor is required")
	}

	for i, p := range raw.Publications {
		if p.Base == nil || (s.Publications[i].ID != "" && p.Promo == nil) {
			return s, errors.New("publication price fields are required")
		}
	}

	return s, s.Validate()
}

// internal/simulator/simulator.go
package simulator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	randv2 "math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

type Simulator struct {
	cloud    Cloud
	scenario scenario.Scenario
	start    time.Time
	dir      string
	client   Client
	edges    []domain.EdgeState
	view     atomic.Pointer[View]
}

func Open(dir string, c Cloud, client Client, sc scenario.Scenario) (*Simulator, error) {
	state := c.Snapshot()
	if err := sc.Validate(); err != nil {
		return nil, err
	}

	if state.ScenarioDigest != sc.Digest() || state.Tick > sc.MaxTicks {
		return nil, errors.New("scenario snapshot mismatch")
	}

	expected := sc.InitialConfig()
	for tick := 1; tick <= state.Tick; tick++ {
		if next := sc.PublicationAt(tick, expected.Version, state.StartedAt); next != nil {
			expected = *next
			if !expected.Equal(state.History[expected.Version]) {
				return nil, errors.New("scenario configuration history mismatch")
			}
		}
	}

	if !expected.Equal(state.Config) {
		return nil, errors.New("scenario desired configuration mismatch")
	}

	s := &Simulator{cloud: c, dir: dir, client: client, scenario: sc, start: state.StartedAt}

	for _, id := range sc.IDs() {
		if c.Tick() > 0 {
			if _, err := os.Stat(s.edgePath(id)); err != nil {
				return nil, fmt.Errorf("existing scenario missing edge snapshot %s: %w", id, err)
			}
		}

		e, err := snapshot.Load(s.edgePath(id), domain.EdgeState{Schema: domain.SnapshotSchema, ID: id, Config: sc.InitialConfig(), Stock: sc.InitialStock})
		if err != nil {
			return nil, err
		}

		if e.Schema != domain.SnapshotSchema || e.ID != id || !e.Config.Valid() || e.Sequence < 0 || e.Sequence > sc.MaxTicks || e.Stock < 0 || e.Sequence != e.Acknowledged+len(e.Pending)+len(e.Quarantine) {
			return nil, fmt.Errorf("invalid edge snapshot %s", id)
		}

		seen := map[string]bool{}
		if e.Acknowledged < 0 || e.Stock > sc.InitialStock || e.Stock != sc.InitialStock-e.Sequence || e.CompletedTick < 0 || e.ProcessedTick < e.CompletedTick || e.ProcessedTick > c.Tick() || e.ProcessedTick-e.CompletedTick > 1 || e.CompletedTick < c.Tick()-1 || !e.Config.Equal(state.History[e.Config.Version]) || e.Failures < 0 || e.PromoSales < 0 || e.OfflineSales < 0 || e.PromoSales > e.Sequence || e.OfflineSales > e.Sequence {
			return nil, fmt.Errorf("invalid edge counters %s", id)
		}

		check := func(ev domain.Event) bool {
			if ev.Validate(id) != nil || ev.Sequence > e.Sequence || ev.Tick > e.ProcessedTick || !ev.SoldAt.Equal(sc.TimeAt(s.start, ev.Tick)) || seen[ev.ID] {
				return false
			}
			cfg, ok := state.History[ev.Version]
			if !ok || ev.Currency != cfg.Currency {
				return false
			}
			q := cfg.Quote(ev.SoldAt)
			if len(ev.Lines) != 1 || ev.Lines[0].Product != cfg.Product || ev.Lines[0].Quantity != 1 || ev.Lines[0].UnitPrice != q.Price || ev.Lines[0].PromotionID != q.PromotionID {
				return false
			}
			seen[ev.ID] = true
			return true
		}

		for _, ev := range e.Pending {
			if !check(ev) {
				return nil, fmt.Errorf("invalid pending journal %s", id)
			}
		}

		for _, q := range e.Quarantine {
			if !check(q.Event) {
				return nil, fmt.Errorf("invalid quarantined journal %s", id)
			}
		}

		s.edges = append(s.edges, e)
	}

	s.publish("running")
	if c.Tick() == sc.MaxTicks && !s.incomplete() {
		if err := s.finish(); err != nil {
			return nil, err
		}
	}

	return s, nil
}

func (s *Simulator) edgePath(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *Simulator) save(i int, e domain.EdgeState) error {
	if err := snapshot.Save(s.edgePath(e.ID), e); err != nil {
		return fmt.Errorf("edge %s persistence: %w", e.ID, err)
	}

	s.edges[i] = e

	return nil
}

func (s *Simulator) incomplete() bool {
	for _, e := range s.edges {
		if e.CompletedTick < s.cloud.Tick() {
			return true
		}
	}

	return false
}

func (s *Simulator) publish(state string) {
	c := s.cloud.Snapshot()
	v := View{
		Tick:            c.Tick,
		FleetSize:       s.scenario.FleetSize,
		TickDuration:    s.scenario.TickDuration,
		MaxTicks:        s.scenario.MaxTicks,
		SimulatedTime:   s.scenario.TimeAt(s.start, c.Tick),
		Desired:         c.Config,
		State:           state,
		StockInvariant:  true,
		LedgerInvariant: true,
		Converged:       true,
	}

	sums := make(map[string]domain.CloudMachine, s.scenario.FleetSize)
	for _, r := range c.Ledger {
		m := sums[r.Event.Machine]
		m.Sales++
		for _, l := range r.Event.Lines {
			m.Units += l.Quantity
			m.Revenue += int64(l.Quantity) * int64(l.UnitPrice)
		}
		sums[r.Event.Machine] = m
	}

	for _, e := range s.edges {
		m := c.Machines[e.ID]
		expected := sums[e.ID]
		q := e.Config.Quote(v.SimulatedTime)
		x := MachineView{
			ID:            e.ID,
			Online:        e.Online,
			Version:       e.Config.Version,
			Price:         q.Price,
			PromotionID:   q.PromotionID,
			LocalStock:    e.Stock,
			CloudStock:    m.Stock,
			Pending:       len(e.Pending),
			Quarantined:   len(e.Quarantine),
			Recorded:      e.Sequence,
			Applied:       m.Sales,
			LastSeen:      e.LastSeen,
			DuplicateACKs: e.DuplicateACKs,
			LostACKs:      e.LostACKs,
			OfflineSales:  e.OfflineSales,
			PromoSales:    e.PromoSales,
		}

		v.Machines = append(v.Machines, x)
		if e.Online {
			v.Online++
		}

		v.Recorded += e.Sequence
		v.Applied += m.Sales
		v.Units += m.Units
		v.Revenue += m.Revenue
		v.Pending += x.Pending
		v.Quarantined += x.Quarantined
		v.DuplicateACKs += e.DuplicateACKs
		v.LostACKs += e.LostACKs
		v.OfflineSales += e.OfflineSales
		v.PromoSales += e.PromoSales
		v.StockInvariant = v.StockInvariant &&
			m.Stock == c.InitialStock[e.ID]-m.Units
		v.LedgerInvariant = v.LedgerInvariant &&
			m.Sales == expected.Sales &&
			m.Units == expected.Units &&
			m.Revenue == expected.Revenue &&
			m.Sales <= e.Sequence
		v.Converged = v.Converged &&
			e.CompletedTick == c.Tick &&
			e.Online &&
			e.Config.Equal(c.Config) &&
			x.Pending == 0 &&
			x.Quarantined == 0 &&
			m.Sales == e.Sequence &&
			m.Stock == e.Stock
	}

	v.LedgerInvariant = v.LedgerInvariant && v.Applied == len(c.Ledger)
	s.view.Store(&v)
}

func (s *Simulator) finish() error {
	s.publish("running")

	v := s.View()
	if !v.Converged ||
		!v.StockInvariant ||
		!v.LedgerInvariant ||
		v.Recorded == 0 ||
		v.OfflineSales == 0 ||
		v.PromoSales == 0 ||
		v.DuplicateACKs == 0 ||
		v.LostACKs == 0 {
		s.publish("halted")
		return errors.New("final scenario did not converge or required evidence is missing; preserve data and inspect")
	}

	s.publish("finished")

	return nil
}

func (s *Simulator) Step(ctx context.Context) error {
	sc := s.scenario
	t := s.cloud.Tick()
	if !s.incomplete() {
		if t >= sc.MaxTicks {
			return nil
		}
		t++

		current, ready := s.cloud.CurrentConfig()
		if !ready {
			return errors.New("cloud storage unavailable")
		}

		if err := s.cloud.Advance(t, sc.PublicationAt(t, current.Version, s.start)); err != nil {
			return err
		}
	}

	for i, old := range s.edges {
		if err := ctx.Err(); err != nil {
			return err
		}

		e := old
		if e.CompletedTick == t {
			continue
		}

		if e.ProcessedTick < t {
			rng := randv2.New(randv2.NewPCG(uint64(t), uint64(i)+sc.Seed))
			e.Online = rng.IntN(100) >= sc.OfflinePercent
			for _, o := range sc.Connectivity {
				if o.Machine == i+1 && t >= o.Start && t < o.End {
					e.Online = o.Online
				}
			}

			if t >= sc.DrainFrom {
				e.Online = true
			}

			if e.Online {
				cfg, err := s.client.Config(ctx, e.ID)
				if err != nil {
					slog.Warn("config poll failed; retaining snapshot", "machine", e.ID, "error", err)
				} else if !cfg.Valid() ||
					cfg.Version < e.Config.Version ||
					(cfg.Version == e.Config.Version && !cfg.Equal(e.Config)) ||
					cfg.Product != sc.Product ||
					cfg.Currency != sc.Currency {
					slog.Warn("invalid or regressed configuration; retaining snapshot", "machine", e.ID)
				} else {
					e.Config = cfg
					e.LastSeen = t
				}
			}

			if t <= sc.SalesUntil &&
				e.Stock > 0 &&
				(rng.IntN(sc.SaleDenominator) >= sc.SaleDenominator-sc.SaleNumerator || slices.Contains(sc.GuaranteedSales, i+1)) {
				e.Sequence++
				at := sc.TimeAt(s.start, t)
				q := e.Config.Quote(at)
				ev := domain.Event{
					ID:       domain.EventID(e.ID, e.Sequence),
					Machine:  e.ID,
					Sequence: e.Sequence,
					Tick:     t,
					SoldAt:   at,
					Version:  e.Config.Version,
					Currency: e.Config.Currency,
					Lines: []domain.Line{
						{
							Product:     e.Config.Product,
							Quantity:    1,
							UnitPrice:   q.Price,
							PromotionID: q.PromotionID,
						},
					},
				}
				e.Pending = append(append([]domain.Event(nil), e.Pending...), ev)
				e.Stock--

				if q.PromotionID != "" {
					e.PromoSales++
				}

				if !e.Online {
					e.OfflineSales++
				}
			}

			e.ProcessedTick = t

			if err := s.save(i, e); err != nil {
				return err
			}
		}

		canSync := e.Online && t >= e.RetryAt

		if !canSync || len(e.Pending) == 0 {
			e.CompletedTick = t
			if err := s.save(i, e); err != nil {
				return err
			}
			continue
		}

		batch := e.Pending[:min(len(e.Pending), sc.MaxBatch)]
		receipt, err := s.client.Upload(ctx, e.ID, domain.Batch{Events: batch})
		if err != nil {
			retry(&e, t)

			e.CompletedTick = t
			if err = s.save(i, e); err != nil {
				return err
			}

			continue
		}

		if i+1 == sc.LostACKMachine && e.LostACKs == 0 {
			e.LostACKs++
			retry(&e, t)

			e.CompletedTick = t
			if err := s.save(i, e); err != nil {
				return err
			}

			continue
		}

		if len(receipt.Results) != len(batch) {
			return errors.New("incomplete receipt")
		}

		for j, result := range receipt.Results {
			if result.ID != batch[j].ID {
				return errors.New("mismatched receipt")
			}

			switch result.Status {
			case domain.ResultApplied, domain.ResultDuplicate:
				e.Acknowledged++
				if result.Status == domain.ResultDuplicate {
					e.DuplicateACKs++
				}
			case domain.ResultConflict, domain.ResultRejected:
				e.Quarantine = append(append([]domain.Quarantined(nil), e.Quarantine...), domain.Quarantined{Event: batch[j], Reason: result.Reason})
			default:
				return errors.New("unrecognised receipt status")
			}
		}

		e.Pending = append([]domain.Event(nil), e.Pending[len(batch):]...)
		e.Failures = 0
		e.RetryAt = 0
		e.LastSeen = t
		e.CompletedTick = t
		if err := s.save(i, e); err != nil {
			return err
		}
	}

	if t == sc.MaxTicks {
		return s.finish()
	}

	s.publish("running")
	return nil
}

func (s *Simulator) View() View {
	v := *s.view.Load()
	v.Machines = append([]MachineView(nil), v.Machines...)
	return v
}

func (s *Simulator) Run(ctx context.Context, interval time.Duration) error {
	if s.cloud.Tick() >= s.scenario.MaxTicks && !s.incomplete() {
		return s.finish()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := s.Step(ctx); err != nil {
				s.publish("halted")
				return err
			}
			if s.View().State == "finished" {
				return nil
			}
		}
	}
}

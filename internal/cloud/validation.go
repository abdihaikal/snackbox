// internal/cloud/validation.go
package cloud

import (
	"errors"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
)

func validateSnapshot(s domain.CloudState) error {
	if !s.History[s.Config.Version].Equal(s.Config) || len(s.History) != s.Config.Version {
		return errors.New("current configuration missing from history")
	}

	for version, cfg := range s.History {
		if version != cfg.Version ||
			version < 1 ||
			version > s.Config.Version ||
			!cfg.Valid() ||
			cfg.Currency != s.Config.Currency ||
			cfg.Product != s.Config.Product {
			return errors.New("invalid configuration history")
		}
	}

	sums := make(map[string]domain.CloudMachine, len(s.InitialStock))
	for id, stock := range s.InitialStock {
		if _, ok := s.Machines[id]; !ok {
			return errors.New("missing machine in snapshot")
		}
		sums[id] = domain.CloudMachine{Stock: stock}
	}

	for id, r := range s.Ledger {
		e := r.Event
		m, ok := sums[e.Machine]
		cfg, known := s.History[e.Version]
		if !ok ||
			!known ||
			id != e.ID ||
			e.Validate(e.Machine) != nil ||
			e.Tick > s.Tick ||
			e.Currency != cfg.Currency ||
			!e.SoldAt.Equal(s.StartedAt.Add(time.Duration(e.Tick)*s.TickDuration)) {
			return errors.New("invalid ledger record")
		}

		h, err := domain.Digest(e)
		if err != nil || h != r.Digest {
			return errors.New("invalid ledger digest")
		}

		for _, l := range e.Lines {
			if !matches(l, cfg, e.SoldAt) {
				return errors.New("invalid historical price")
			}
			m.Stock -= l.Quantity
			m.Units += l.Quantity
			m.Revenue += int64(l.Quantity) * int64(l.UnitPrice)
		}

		m.Sales++
		sums[e.Machine] = m
	}
	for id, m := range sums {
		if s.Machines[id] != m || m.Stock < 0 {
			return errors.New("ledger and stock projection mismatch")
		}
	}

	return nil
}

func matches(l domain.Line, cfg domain.Config, at time.Time) bool {
	q := cfg.Quote(at)
	return l.Product == cfg.Product && l.UnitPrice == q.Price && l.PromotionID == q.PromotionID
}

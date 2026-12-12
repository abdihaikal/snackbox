// internal/cloud/cloud.go
package cloud

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
	"github.com/abdihaikal/snackbox/internal/snapshot"
)

type Cloud struct {
	mu     sync.RWMutex
	store  Store
	state  domain.CloudState
	failed error
}

func Open(dir string, initial domain.CloudState) (*Cloud, error) {
	return OpenStore(snapshot.File[domain.CloudState]{Path: filepath.Join(dir, "cloud.json")}, initial)
}

func (c *Cloud) commit(s domain.CloudState) error {
	if c.failed != nil {
		return c.failed
	}

	if err := c.store.Save(s); err != nil {
		c.failed = fmt.Errorf("cloud storage failure; restart and inspect: %w", err)
		return c.failed
	}

	c.state = s

	return nil
}

func (c *Cloud) Ready() bool { c.mu.RLock(); defer c.mu.RUnlock(); return c.failed == nil }

func (c *Cloud) Snapshot() domain.CloudState {
	c.mu.RLock()
	defer c.mu.RUnlock()

	s := c.state
	s.Machines = maps.Clone(s.Machines)
	s.InitialStock = maps.Clone(s.InitialStock)
	s.History = maps.Clone(s.History)
	s.Ledger = maps.Clone(s.Ledger)

	for id, r := range s.Ledger {
		r.Event.Lines = slices.Clone(r.Event.Lines)
		s.Ledger[id] = r
	}

	return s
}

func (c *Cloud) Advance(tick int, next *domain.Config) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tick != c.state.Tick+1 {
		return errors.New("invalid tick")
	}

	s := c.state
	s.Tick = tick
	if next != nil {
		if !next.Valid() || next.Version != s.Config.Version+1 || next.Product != s.Config.Product || next.Currency != s.Config.Currency {
			return errors.New("invalid configuration publication")
		}
		s.Config = *next
		s.History = maps.Clone(s.History)
		s.History[s.Config.Version] = s.Config
	}

	return c.commit(s)
}

func (c *Cloud) Apply(machine string, e domain.Event) (domain.Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	r := domain.Result{ID: e.ID}
	if c.failed != nil {
		return r, c.failed
	}

	m, ok := c.state.Machines[machine]
	if !ok {
		r.Status = domain.ResultRejected
		r.Reason = "unknown machine"
		return r, nil
	}

	if err := e.Validate(machine); err != nil {
		r.Status = domain.ResultRejected
		r.Reason = err.Error()
		return r, nil
	}

	h, err := domain.Digest(e)
	if err != nil {
		return r, err
	}

	if old, ok := c.state.Ledger[e.ID]; ok {
		if old.Digest == h {
			r.Status = domain.ResultDuplicate
		} else {
			r.Status = domain.ResultConflict
			r.Reason = "event ID already has a different payload"
		}
		return r, nil
	}

	if e.Tick > c.state.Tick || !e.SoldAt.Equal(c.state.StartedAt.Add(time.Duration(e.Tick)*c.state.TickDuration)) {
		r.Status = domain.ResultRejected
		r.Reason = "invalid simulation time"
		return r, nil
	}

	cfg, ok := c.state.History[e.Version]
	if !ok || e.Currency != cfg.Currency {
		r.Status = domain.ResultRejected
		r.Reason = "unknown config version or currency mismatch"
		return r, nil
	}

	for _, l := range e.Lines {
		if !matches(l, cfg, e.SoldAt) {
			r.Status = domain.ResultRejected
			r.Reason = "price does not match recorded simulated config"
			return r, nil
		}
	}

	s := c.state
	s.Machines = maps.Clone(s.Machines)
	s.Ledger = maps.Clone(s.Ledger)
	for _, l := range e.Lines {
		m.Stock -= l.Quantity
		m.Units += l.Quantity
		m.Revenue += int64(l.Quantity) * int64(l.UnitPrice)
	}

	if m.Stock < 0 {
		r.Status = domain.ResultRejected
		r.Reason = "synthetic sale exceeds inventory"
		return r, nil
	}

	m.Sales++
	s.Machines[machine] = m
	e.Lines = slices.Clone(e.Lines)
	s.Ledger[e.ID] = domain.Recorded{Event: e, Digest: h}
	if err := c.commit(s); err != nil {
		return r, err
	}

	r.Status = domain.ResultApplied

	return r, nil
}

func (c *Cloud) CurrentConfig() (domain.Config, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.state.Config, c.failed == nil
}

func (c *Cloud) Tick() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state.Tick
}

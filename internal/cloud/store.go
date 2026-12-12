// internal/cloud/store.go
package cloud

import (
	"errors"
	"maps"

	"github.com/abdihaikal/snackbox/internal/domain"
)

type Store interface {
	Load(initial domain.CloudState) (domain.CloudState, error)
	Save(domain.CloudState) error
}

func OpenStore(store Store, initial domain.CloudState) (*Cloud, error) {
	c := &Cloud{store: store}

	loaded, err := store.Load(initial)
	if err != nil {
		return nil, err
	}

	if loaded.Schema != domain.SnapshotSchema ||
		loaded.ScenarioDigest != initial.ScenarioDigest ||
		!maps.Equal(loaded.InitialStock, initial.InitialStock) ||
		loaded.TickDuration != initial.TickDuration ||
		loaded.StartedAt.IsZero() ||
		len(loaded.Machines) != len(initial.Machines) ||
		loaded.Ledger == nil ||
		loaded.History == nil ||
		!loaded.Config.Valid() ||
		loaded.Tick < 0 ||
		!loaded.History[1].Equal(initial.Config) {
		return nil, errors.New("invalid cloud snapshot or scenario changed; use a fresh data directory")
	}

	if err := validateSnapshot(loaded); err != nil {
		return nil, err
	}

	c.state = loaded

	return c, nil
}

// internal/simulator/cloud.go
package simulator

import "github.com/abdihaikal/snackbox/internal/domain"

type Cloud interface {
	Snapshot() domain.CloudState
	Tick() int
	Advance(int, *domain.Config) error
	CurrentConfig() (domain.Config, bool)
}

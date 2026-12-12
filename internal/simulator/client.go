// internal/simulator/client.go
package simulator

import (
	"context"

	"github.com/abdihaikal/snackbox/internal/domain"
)

type Client interface {
	Config(context.Context, string) (domain.Config, error)
	Upload(context.Context, string, domain.Batch) (domain.Receipt, error)
}

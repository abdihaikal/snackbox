// internal/httpapi/sales.go
package httpapi

import "github.com/abdihaikal/snackbox/internal/domain"

type SalesService interface {
	CurrentConfig() (domain.Config, bool)
	Apply(string, domain.Event) (domain.Result, error)
}

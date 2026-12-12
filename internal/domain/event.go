// internal/domain/event.go
package domain

import (
	"errors"
	"fmt"
	"time"
)

func EventID(machine string, sequence int) string {
	return fmt.Sprintf("%s-%06d", machine, sequence)
}

type Event struct {
	ID       string    `json:"event_id"`
	Machine  string    `json:"machine_id"`
	Sequence int       `json:"sequence"`
	Tick     int       `json:"sold_tick"`
	SoldAt   time.Time `json:"sold_at"`
	Version  int       `json:"config_version"`
	Currency string    `json:"currency"`
	Lines    []Line    `json:"items"`
}

func (e Event) Validate(machine string) error {
	if !ValidID(machine) || e.Machine != machine || e.Sequence < 1 || e.ID != EventID(machine, e.Sequence) {
		return errors.New("invalid event identity")
	}

	if e.Tick < 1 || e.SoldAt.IsZero() {
		return errors.New("invalid event clock")
	}

	if e.Version < 1 || !ValidCurrency(e.Currency) || len(e.Lines) < 1 || len(e.Lines) > MaxLines {
		return errors.New("invalid event currency or envelope")
	}

	for _, l := range e.Lines {
		if !ValidID(l.Product) ||
			l.Quantity < 1 ||
			l.Quantity > MaxQuantityPerLine ||
			l.UnitPrice < 0 ||
			l.UnitPrice > MaxUnitPriceMinor ||
			(l.PromotionID != "" && !ValidID(l.PromotionID)) {
			return errors.New("invalid sale line")
		}
	}

	return nil
}

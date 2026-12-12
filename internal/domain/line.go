// internal/domain/line.go
package domain

import (
	"bytes"
	"encoding/json"
	"errors"
)

type Line struct {
	Product     string `json:"product_id"`
	Quantity    int    `json:"qty"`
	UnitPrice   int    `json:"unit_price_minor"`
	PromotionID string `json:"promotion_id,omitempty"`
}

func (l *Line) UnmarshalJSON(b []byte) error {
	type plain Line

	var wire struct {
		plain
		UnitPrice *int `json:"unit_price_minor"`
	}

	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()

	if err := d.Decode(&wire); err != nil {
		return err
	}

	if wire.UnitPrice == nil {
		return errors.New("unit_price_minor is required")
	}

	*l = Line(wire.plain)
	l.UnitPrice = *wire.UnitPrice
	return nil
}

// internal/domain/config.go
package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

type Config struct {
	Version     int       `json:"version"`
	Product     string    `json:"product_id"`
	Currency    string    `json:"currency"`
	Base        int       `json:"base_minor"`
	PromotionID string    `json:"promotion_id,omitempty"`
	Promo       int       `json:"promo_minor"`
	Start       time.Time `json:"start_at"`
	End         time.Time `json:"end_at"`
}

func (c Config) Quote(at time.Time) Quote {
	if c.PromotionID != "" && !at.Before(c.Start) && at.Before(c.End) {
		return Quote{
			Price:       c.Promo,
			PromotionID: c.PromotionID,
		}
	}

	return Quote{Price: c.Base}
}

func (c Config) Valid() bool {
	if c.Version < 1 || !ValidID(c.Product) || !ValidCurrency(c.Currency) || c.Base < 0 || c.Base > MaxUnitPriceMinor {
		return false
	}

	if c.PromotionID == "" {
		return c.Promo == 0 && c.Start.IsZero() && c.End.IsZero()
	}

	return ValidID(c.PromotionID) && c.Promo >= 0 && c.Promo <= c.Base && !c.Start.IsZero() && c.End.After(c.Start)
}

func (c Config) Equal(other Config) bool {
	return c.Version == other.Version &&
		c.Product == other.Product &&
		c.Currency == other.Currency &&
		c.Base == other.Base &&
		c.PromotionID == other.PromotionID &&
		c.Promo == other.Promo &&
		c.Start.Equal(other.Start) &&
		c.End.Equal(other.End)
}

func (c Config) MarshalJSON() ([]byte, error) {
	type plain Config

	wire := struct {
		plain
		Start *time.Time `json:"start_at,omitempty"`
		End   *time.Time `json:"end_at,omitempty"`
	}{plain: plain(c)}

	if !c.Start.IsZero() {
		wire.Start = &c.Start
	}

	if !c.End.IsZero() {
		wire.End = &c.End
	}

	return json.Marshal(wire)
}

func (c *Config) UnmarshalJSON(b []byte) error {
	type plain Config

	var wire struct {
		plain
		Base  *int `json:"base_minor"`
		Promo *int `json:"promo_minor"`
	}

	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()

	if err := d.Decode(&wire); err != nil {
		return err
	}

	if wire.Base == nil || wire.Promo == nil {
		return errors.New("configuration price fields are required")
	}

	*c = Config(wire.plain)
	c.Base = *wire.Base
	c.Promo = *wire.Promo

	return nil
}

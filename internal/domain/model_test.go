// internal/domain/model_test.go
package domain_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/abdihaikal/snackbox/internal/domain"
)

func TestPromoBoundaries(t *testing.T) {
	start := time.Unix(100, 0).UTC()
	end := start.Add(time.Minute)
	c := domain.Config{Version: 2, Product: "TEA", Currency: "JPY", Base: 275, Promo: 199, PromotionID: "P1", Start: start, End: end}
	if !c.Valid() {
		t.Fatal("valid arbitrary price rejected")
	}
	for _, tc := range []struct {
		at    time.Time
		price int
		id    string
	}{{start.Add(-1), 275, ""}, {start, 199, "P1"}, {end.Add(-1), 199, "P1"}, {end, 275, ""}} {
		q := c.Quote(tc.at)
		if q.Price != tc.price || q.PromotionID != tc.id {
			t.Fatal(q)
		}
	}
	c.Promo = c.Base
	if q := c.Quote(start); q.PromotionID != "P1" {
		t.Fatal("promotion identity lost at equal prices")
	}
}

func FuzzConfigPrice(f *testing.F) {
	f.Add(int64(4), int64(10), int64(4), 275, 199)
	f.Add(int64(4), int64(10), int64(10), 150, 120)
	f.Fuzz(func(t *testing.T, start, end, tick int64, base, promo int) {
		if start < -1000000000 || end > 1000000000 || end < -1000000000 || start > 1000000000 || tick < -1000000000 || tick > 1000000000 {
			return
		}
		c := domain.Config{Version: 2, Product: "P", Currency: "USD", Base: base, Promo: promo, PromotionID: "promo", Start: time.Unix(start, 0).UTC(), End: time.Unix(end, 0).UTC()}
		if !c.Valid() {
			return
		}
		want := base
		id := ""
		if tick >= start && tick < end {
			want = promo
			id = "promo"
		}
		q := c.Quote(time.Unix(tick, 0))
		if q.Price != want || q.PromotionID != id {
			t.Fatal(q)
		}
	})
}

func TestBaseOnlyJSONOmitsDates(t *testing.T) {
	c := domain.Config{Version: 1, Product: "SKU", Currency: "IDR", Base: 5000}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("start_at")) || bytes.Contains(b, []byte("end_at")) {
		t.Fatal(string(b))
	}
	var got domain.Config
	if err = json.Unmarshal(b, &got); err != nil || !got.Equal(c) {
		t.Fatal(got, err)
	}
	c.PromotionID = "P"
	c.Start = time.Now().UTC()
	c.End = c.Start.Add(time.Minute)
	b, err = json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &got); err != nil || !got.Equal(c) {
		t.Fatal(got, err)
	}
}

func TestRequiredZeroPriceFields(t *testing.T) {
	for _, raw := range []string{`{"version":1,"product_id":"P","currency":"USD","promo_minor":0}`, `{"version":1,"product_id":"P","currency":"USD","base_minor":null,"promo_minor":0}`, `{"version":1,"product_id":"P","currency":"USD","base_minor":0}`} {
		var c domain.Config
		if json.Unmarshal([]byte(raw), &c) == nil {
			t.Fatal("missing price accepted", raw)
		}
	}
	var c domain.Config
	if err := json.Unmarshal([]byte(`{"version":1,"product_id":"P","currency":"USD","base_minor":0,"promo_minor":0}`), &c); err != nil || !c.Valid() {
		t.Fatal(c, err)
	}
	for _, raw := range []string{`{"product_id":"P","qty":1}`, `{"product_id":"P","qty":1,"unit_price_minor":null}`, `{"product_id":"P","qty":1,"unit_price_minor":0,"unknown":true}`} {
		var line domain.Line
		if json.Unmarshal([]byte(raw), &line) == nil {
			t.Fatal("bad line accepted", raw)
		}
	}
	var line domain.Line
	if err := json.Unmarshal([]byte(`{"product_id":"P","qty":1,"unit_price_minor":0}`), &line); err != nil || line.UnitPrice != 0 {
		t.Fatal(line, err)
	}
}

func TestCurrencyValidation(t *testing.T) {
	for _, code := range []string{"SGD", "JPY", "IDR", "USD"} {
		if !domain.ValidCurrency(code) {
			t.Errorf("rejected %s", code)
		}
	}
	for _, code := range []string{"", "usd", "XXX", "ZZZ", "SGD ", "12A"} {
		if domain.ValidCurrency(code) {
			t.Errorf("accepted %q", code)
		}
	}
}

func TestPromotionJSONRoundTrip(t *testing.T) {
	start := time.Unix(100, 0).UTC()
	for _, price := range []int{0, 120, 150} {
		c := domain.Config{Version: 2, Product: "P", Currency: "SGD", Base: 150, Promo: price, PromotionID: "promo", Start: start, End: start.Add(time.Minute)}
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var got domain.Config
		if err = json.Unmarshal(b, &got); err != nil || !got.Valid() || !got.Equal(c) {
			t.Fatalf("round trip %s: %+v %v", b, got, err)
		}
	}
}

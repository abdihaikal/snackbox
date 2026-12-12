// internal/domain/validation.go
package domain

import (
	"unicode/utf8"

	"golang.org/x/text/currency"
)

const MaxUnitPriceMinor = 1_000_000_000
const MaxQuantityPerLine = 10_000
const MaxLines = 4
const MaxIdentityLength = 96
const SnapshotSchema = 2

func ValidID(s string) bool {
	if s == "" || len(s) > MaxIdentityLength || !utf8.ValidString(s) {
		return false
	}

	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}

	return true
}

func ValidCurrency(s string) bool {
	unit, err := currency.ParseISO(s)
	return err == nil &&
		unit.String() == s &&
		unit != currency.XXX
}

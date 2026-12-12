// internal/domain/digest.go
package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

func Digest(e Event) ([32]byte, error) {
	e.SoldAt = e.SoldAt.UTC()

	b, err := json.Marshal(e)
	if err != nil {
		return [32]byte{}, fmt.Errorf("encode event digest: %w", err)
	}

	return sha256.Sum256(b), nil
}

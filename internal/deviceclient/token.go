// internal/deviceclient/token.go
package deviceclient

import (
	"crypto/rand"
	"encoding/hex"
)

func NewTokens(ids []string) (map[string]string, error) {
	tokens := make(map[string]string, len(ids))
	for _, id := range ids {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		tokens[id] = hex.EncodeToString(b[:])
	}

	return tokens, nil
}

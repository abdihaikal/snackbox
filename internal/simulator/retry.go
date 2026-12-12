// internal/simulator/retry.go
package simulator

import "github.com/abdihaikal/snackbox/internal/domain"

func retry(e *domain.EdgeState, tick int) {
	e.Failures++
	delay := 1 << min(e.Failures-1, 3)
	e.RetryAt = tick + delay + (e.Sequence % 2)
}

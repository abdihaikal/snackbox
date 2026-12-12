// internal/domain/result.go
package domain

type ResultStatus string

const (
	ResultApplied   ResultStatus = "applied"
	ResultDuplicate ResultStatus = "duplicate"
	ResultRejected  ResultStatus = "rejected"
	ResultConflict  ResultStatus = "conflict"
)

type Result struct {
	ID     string       `json:"event_id"`
	Status ResultStatus `json:"status"`
	Reason string       `json:"reason,omitempty"`
}

type Batch struct {
	Events []Event `json:"events"`
}

type Receipt struct {
	Results []Result `json:"results"`
}

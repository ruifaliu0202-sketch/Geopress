package matrixintelligence

import "context"

// CollectorAdapter is the boundary for future public-feed or partner collectors.
// Adapters return normalized, credential-free evidence; Import remains the only persistence path.
type CollectorAdapter interface {
	Source() string
	CaptureMethod() string
	Collect(context.Context, Target) ([]ObservationInput, error)
}

package leads

import (
	"errors"
	"strings"
)

var (
	ErrNotFound            = errors.New("lead not found")
	ErrForbidden           = errors.New("lead mutation requires workspace owner or admin")
	ErrInvalid             = errors.New("invalid lead request")
	ErrVersionConflict     = errors.New("lead version conflict")
	ErrIdempotencyConflict = errors.New("lead idempotency conflict")
	ErrInvalidTransition   = errors.New("invalid lead stage transition")
	ErrSourceConflict      = errors.New("lead source already belongs to another lead")
	ErrContactKeyRequired  = errors.New("crm contact encryption key is required")
)

func ValidStage(s Stage) bool {
	switch s {
	case StageNew, StageQualified, StageContacted, StageOpportunity, StageConverted, StageClosedLost, StageDisqualified:
		return true
	}
	return false
}
func CanTransition(from, to Stage) bool {
	if from == to {
		return true
	}
	switch from {
	case StageNew:
		return to == StageQualified || to == StageDisqualified
	case StageQualified:
		return to == StageContacted || to == StageDisqualified
	case StageContacted:
		return to == StageOpportunity || to == StageClosedLost
	case StageOpportunity:
		return to == StageConverted || to == StageClosedLost
	case StageClosedLost, StageDisqualified:
		return to == StageQualified
	}
	return false
}
func NormalizeKind(v string) bool {
	switch strings.TrimSpace(v) {
	case "platform_identity", "email", "phone", "other":
		return true
	}
	return false
}
func NormalizeContactStatus(v string) bool {
	switch strings.TrimSpace(v) {
	case "active", "invalid", "restricted":
		return true
	}
	return false
}

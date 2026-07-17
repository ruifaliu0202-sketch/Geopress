package engagement

import (
	"errors"
	"strings"
)

var (
	ErrNotFound            = errors.New("engagement resource not found")
	ErrForbidden           = errors.New("engagement mutation requires workspace owner or admin")
	ErrInvalid             = errors.New("invalid engagement request")
	ErrVersionConflict     = errors.New("engagement conversation version conflict")
	ErrIdempotencyConflict = errors.New("idempotency key was used with a different request")
	ErrInvalidTransition   = errors.New("invalid engagement conversation transition")
)

func ValidChannel(value Channel) bool {
	return value == ChannelCommentThread || value == ChannelDirectMessage
}

func ValidStatus(value ConversationStatus) bool {
	switch value {
	case ConversationOpen, ConversationPending, ConversationResolved, ConversationArchived:
		return true
	default:
		return false
	}
}

func CanTransition(from, to ConversationStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case ConversationOpen:
		return to == ConversationPending || to == ConversationResolved || to == ConversationArchived
	case ConversationPending:
		return to == ConversationOpen || to == ConversationResolved || to == ConversationArchived
	case ConversationResolved, ConversationArchived:
		return to == ConversationOpen
	default:
		return false
	}
}

func NormalizeTags(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 40 || seen[value] || len(result) >= 20 {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

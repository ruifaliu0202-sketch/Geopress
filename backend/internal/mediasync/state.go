package mediasync

import (
	"context"
	"errors"
	"strings"
)

type Status string

const (
	StatusQueued           Status = "queued"
	StatusRetryWait        Status = "retry_wait"
	StatusRunning          Status = "running"
	StatusCompleted        Status = "completed"
	StatusFailed           Status = "failed"
	StatusUnsupported      Status = "unsupported"
	StatusPendingReconcile Status = "pending_reconcile"
)

var legalTransitions = map[Status]map[Status]struct{}{
	StatusQueued:    {StatusRunning: {}},
	StatusRetryWait: {StatusRunning: {}},
	StatusRunning: {
		StatusCompleted:        {},
		StatusRetryWait:        {},
		StatusFailed:           {},
		StatusUnsupported:      {},
		StatusPendingReconcile: {},
	},
}

func CanTransition(from Status, to Status) bool {
	_, ok := legalTransitions[from][to]
	return ok
}

func IsTerminal(status Status) bool {
	switch status {
	case StatusCompleted, StatusFailed, StatusUnsupported, StatusPendingReconcile:
		return true
	default:
		return false
	}
}

type ErrorClass string

const (
	ErrorRetryable   ErrorClass = "retryable"
	ErrorTerminal    ErrorClass = "terminal"
	ErrorUnsupported ErrorClass = "unsupported"
	ErrorReconcile   ErrorClass = "pending_reconcile"
)

type SyncError struct {
	Code    string
	Class   ErrorClass
	Message string
	Cause   error
}

func (e *SyncError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Code
}

func (e *SyncError) Unwrap() error { return e.Cause }

func NewError(code string, class ErrorClass, message string, cause error) error {
	return &SyncError{Code: code, Class: class, Message: message, Cause: cause}
}

func ClassifyError(err error) *SyncError {
	if err == nil {
		return nil
	}
	var syncErr *SyncError
	if errors.As(err, &syncErr) {
		return syncErr
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &SyncError{Code: "collector_canceled", Class: ErrorRetryable, Message: err.Error(), Cause: err}
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"profile_in_use", "profile in use", "already in use", "timeout", "timed out", "network", "connection", "temporarily"} {
		if strings.Contains(message, marker) {
			return &SyncError{Code: "collector_transient", Class: ErrorRetryable, Message: err.Error(), Cause: err}
		}
	}
	for _, marker := range []string{"not_logged_in", "not logged in", "login required", "browser identity", "external content id is required"} {
		if strings.Contains(message, marker) {
			return &SyncError{Code: "collector_precondition", Class: ErrorTerminal, Message: err.Error(), Cause: err}
		}
	}
	return &SyncError{Code: "collector_failed", Class: ErrorRetryable, Message: err.Error(), Cause: err}
}

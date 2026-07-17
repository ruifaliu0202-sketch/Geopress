package mediasync

import (
	"time"

	"geopress/backend/internal/integration/browseridentity"
	"geopress/backend/internal/model"
)

type SyncType string

const (
	SyncProfile        SyncType = "profile"
	SyncMetrics        SyncType = "metrics"
	SyncContentMetrics SyncType = "content_metrics"
	SyncFull           SyncType = "full"
)

const (
	CoverageObserved    = "observed"
	CoverageDerived     = "derived"
	CoverageUnavailable = "unavailable"

	AggregationLifetime = "lifetime_cumulative"
	AggregationPeriod   = "period_window"
	AggregationPoint    = "point_in_time"
	AggregationUnknown  = "unknown"
)

type AccountPatch struct {
	Name                *string
	ExternalID          *string
	Status              *string
	HealthStatus        *string
	HealthNotes         *string
	SyncEnabled         *bool
	LastProfileSyncedAt *time.Time
	LastMetricsSyncedAt *time.Time
	LastCheckedAt       *time.Time
	MatrixMetadataPatch map[string]any
}

type AccountObservation struct {
	Patch    AccountPatch
	Snapshot *model.MediaAccountMetricSnapshot
	Summary  map[string]any
}

type ContentObservation struct {
	Metric  model.ContentMetric
	Summary map[string]any
}

type CollectRequest struct {
	Job            model.MediaAccountSyncJob
	Account        model.MediaAccount
	Platform       model.MediaPlatform
	PublishJob     model.PublishJob
	Content        model.Content
	ProfileDir     string
	RuntimeBinding browseridentity.Binding
	Timeout        time.Duration
}

func ApplyAccountPatch(account model.MediaAccount, patch AccountPatch) model.MediaAccount {
	if patch.Name != nil {
		account.Name = *patch.Name
	}
	if patch.ExternalID != nil {
		account.ExternalID = *patch.ExternalID
	}
	if patch.Status != nil {
		account.Status = *patch.Status
	}
	if patch.HealthStatus != nil {
		account.HealthStatus = *patch.HealthStatus
	}
	if patch.HealthNotes != nil {
		account.HealthNotes = *patch.HealthNotes
	}
	if patch.SyncEnabled != nil {
		account.SyncEnabled = *patch.SyncEnabled
	}
	if patch.LastProfileSyncedAt != nil {
		account.LastProfileSyncedAt = patch.LastProfileSyncedAt
	}
	if patch.LastMetricsSyncedAt != nil {
		account.LastMetricsSyncedAt = patch.LastMetricsSyncedAt
	}
	if patch.LastCheckedAt != nil {
		account.LastCheckedAt = *patch.LastCheckedAt
	}
	if account.MatrixMetadata == nil {
		account.MatrixMetadata = map[string]any{}
	}
	for key, value := range patch.MatrixMetadataPatch {
		account.MatrixMetadata[key] = value
	}
	return account
}

func stringPtr(value string) *string { return &value }
func boolPtr(value bool) *bool       { return &value }

package mediasync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type ExecutionStore interface {
	GetMediaAccountMatrixItem(context.Context, string, string) (model.MediaAccountMatrixItem, bool, error)
	GetPublishJobForMetrics(context.Context, string, string) (model.PublishJob, bool, error)
	GetContentForMetrics(context.Context, string, string) (model.Content, bool, error)
	CompleteMediaAccountSyncAccount(context.Context, model.MediaAccountSyncJob, database.MediaAccountSyncAccountPatch, *model.MediaAccountMetricSnapshot, map[string]any, time.Time) error
	CompleteMediaAccountSyncContent(context.Context, model.MediaAccountSyncJob, model.ContentMetric, map[string]any, time.Time) error
	FinishMediaAccountSyncJob(context.Context, model.MediaAccountSyncJob, database.MediaAccountSyncOutcome, bool, time.Time) error
}

type Executor struct {
	store            ExecutionStore
	registry         *Registry
	collectorTimeout time.Duration
	now              func() time.Time
}

func NewExecutor(store ExecutionStore, registry *Registry) *Executor {
	return &Executor{store: store, registry: registry, collectorTimeout: 90 * time.Second, now: func() time.Time { return time.Now().UTC() }}
}

func (e *Executor) Execute(ctx context.Context, job model.MediaAccountSyncJob) error {
	item, found, err := e.store.GetMediaAccountMatrixItem(ctx, job.WorkspaceID, job.MediaAccountID)
	if err != nil {
		return e.finishError(ctx, job, ClassifyError(fmt.Errorf("load media account: %w", err)))
	}
	if !found {
		return e.finishError(ctx, job, &SyncError{Code: "media_account_not_found", Class: ErrorTerminal, Message: "media account not found"})
	}
	syncType := SyncType(job.SyncType)
	connector, err := e.registry.Resolve(item.Platform.Type, syncType)
	if err != nil {
		return e.finishError(ctx, job, ClassifyError(err))
	}
	binding, err := ResolveRuntimeBinding(job.WorkspaceID, item.Account)
	if err != nil {
		return e.finishError(ctx, job, ClassifyError(err))
	}
	request := CollectRequest{
		Job: job, Account: item.Account, Platform: item.Platform,
		ProfileDir: ResolveProfileDir(job.WorkspaceID, job.MediaAccountID), RuntimeBinding: binding,
		Timeout: CollectionTimeout(e.collectorTimeout),
	}
	collectorCtx, cancel := context.WithTimeout(ctx, request.Timeout)
	defer cancel()
	if syncType == SyncContentMetrics {
		if err = e.resolveContentTarget(collectorCtx, &request); err != nil {
			return e.finishError(ctx, job, ClassifyError(err))
		}
		observation, collectErr := connector.CollectContent(collectorCtx, request)
		if observation.Summary == nil {
			observation.Summary = map[string]any{}
		}
		if collectErr != nil && observation.Metric.ID == "" {
			if strings.EqualFold(stringFromAny(observation.Summary["status"]), string(StatusPendingReconcile)) {
				return e.finishTerminal(ctx, job, StatusPendingReconcile, "pending_reconcile", collectErr.Error(), observation.Summary)
			}
			return e.finishErrorWithSummary(ctx, job, ClassifyError(collectErr), observation.Summary)
		}
		if observation.Metric.ID == "" {
			return e.finishTerminal(ctx, job, StatusPendingReconcile, "pending_reconcile", "content is not available for reconciliation", observation.Summary)
		}
		sanitizeContentObservation(&observation)
		persistCtx, cancelPersist := persistenceContext(ctx)
		defer cancelPersist()
		return e.store.CompleteMediaAccountSyncContent(persistCtx, job, observation.Metric, observation.Summary, e.now())
	}
	observation, collectErr := connector.CollectAccount(collectorCtx, request)
	if collectErr != nil {
		return e.finishErrorWithSummary(ctx, job, ClassifyError(collectErr), observation.Summary)
	}
	if syncType == SyncProfile && item.Platform.Type != "sohu" {
		observation.Snapshot = nil
		observation.Patch.LastMetricsSyncedAt = nil
	}
	sanitizeAccountObservation(&observation)
	patch := database.MediaAccountSyncAccountPatch{
		Name: observation.Patch.Name, ExternalID: observation.Patch.ExternalID, Status: observation.Patch.Status,
		HealthStatus: observation.Patch.HealthStatus, HealthNotes: observation.Patch.HealthNotes,
		SyncEnabled: observation.Patch.SyncEnabled, LastProfileSyncedAt: observation.Patch.LastProfileSyncedAt,
		LastMetricsSyncedAt: observation.Patch.LastMetricsSyncedAt, LastCheckedAt: observation.Patch.LastCheckedAt,
		MatrixMetadataPatch: observation.Patch.MatrixMetadataPatch,
	}
	persistCtx, cancelPersist := persistenceContext(ctx)
	defer cancelPersist()
	return e.store.CompleteMediaAccountSyncAccount(persistCtx, job, patch, observation.Snapshot, observation.Summary, e.now())
}

func (e *Executor) resolveContentTarget(ctx context.Context, request *CollectRequest) error {
	publishJobID := stringFromAny(request.Job.RequestPayload["publishJobId"])
	if publishJobID == "" {
		return NewError("publish_job_required", ErrorTerminal, "content_metrics requires publishJobId", nil)
	}
	publishJob, found, err := e.store.GetPublishJobForMetrics(ctx, request.Job.WorkspaceID, publishJobID)
	if err != nil {
		return fmt.Errorf("load publish job: %w", err)
	}
	if !found || publishJob.MediaAccountID != request.Job.MediaAccountID {
		return NewError("publish_job_not_found", ErrorTerminal, "publish job does not belong to the media account", nil)
	}
	contentID := firstNonEmpty(stringFromAny(request.Job.RequestPayload["contentId"]), publishJob.ContentID)
	if contentID == "" {
		return NewError("content_required", ErrorTerminal, "content_metrics requires content identity", nil)
	}
	content, found, err := e.store.GetContentForMetrics(ctx, request.Job.WorkspaceID, contentID)
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}
	if !found {
		return NewError("content_not_found", ErrorTerminal, "content does not belong to the workspace", nil)
	}
	request.PublishJob, request.Content = publishJob, content
	if request.Job.RequestPayload == nil {
		request.Job.RequestPayload = map[string]any{}
	}
	request.Job.RequestPayload["contentId"] = content.ID
	request.Job.RequestPayload["externalContentId"] = firstNonEmpty(
		stringFromAny(request.Job.RequestPayload["externalContentId"]),
		stringFromAny(publishJob.AttributionMetadata["externalId"]),
		stringFromAny(publishJob.AttributionMetadata["externalContentId"]),
	)
	request.Job.RequestPayload["externalUrl"] = firstNonEmpty(stringFromAny(request.Job.RequestPayload["externalUrl"]), publishJob.ExternalURL, stringFromAny(publishJob.AttributionMetadata["externalUrl"]))
	request.Job.RequestPayload["title"] = firstNonEmpty(stringFromAny(request.Job.RequestPayload["title"]), content.Title)
	if stringFromAny(request.Job.RequestPayload["externalContentId"]) == "" {
		return NewError("external_content_id_required", ErrorTerminal, "publish job has no external content identity", nil)
	}
	return nil
}

func (e *Executor) finishError(ctx context.Context, job model.MediaAccountSyncJob, syncErr *SyncError) error {
	return e.finishErrorWithSummary(ctx, job, syncErr, nil)
}

func (e *Executor) finishErrorWithSummary(ctx context.Context, job model.MediaAccountSyncJob, syncErr *SyncError, summary map[string]any) error {
	if syncErr == nil {
		return nil
	}
	persistCtx, cancel := persistenceContext(ctx)
	defer cancel()
	switch syncErr.Class {
	case ErrorUnsupported:
		return e.finishTerminal(persistCtx, job, StatusUnsupported, syncErr.Code, syncErr.Error(), summary)
	case ErrorReconcile:
		return e.finishTerminal(persistCtx, job, StatusPendingReconcile, syncErr.Code, syncErr.Error(), summary)
	case ErrorTerminal:
		return e.finishTerminal(persistCtx, job, StatusFailed, syncErr.Code, syncErr.Error(), summary)
	default:
		return e.store.FinishMediaAccountSyncJob(persistCtx, job, database.MediaAccountSyncOutcome{ErrorCode: syncErr.Code, ErrorMessage: syncErr.Error(), Summary: summary}, true, e.now())
	}
}

func persistenceContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx.Err() == nil {
		return ctx, func() {}
	}
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (e *Executor) finishTerminal(ctx context.Context, job model.MediaAccountSyncJob, status Status, code, message string, summary map[string]any) error {
	return e.store.FinishMediaAccountSyncJob(ctx, job, database.MediaAccountSyncOutcome{Status: string(status), ErrorCode: code, ErrorMessage: message, Summary: summary}, false, e.now())
}

func sanitizeAccountObservation(observation *AccountObservation) {
	observation.Patch.MatrixMetadataPatch = sanitizeMap(observation.Patch.MatrixMetadataPatch)
	observation.Summary = sanitizeMap(observation.Summary)
	if observation.Snapshot != nil {
		observation.Snapshot.RawMetrics = sanitizeMap(observation.Snapshot.RawMetrics)
		observation.Snapshot.Profile = sanitizeMap(observation.Snapshot.Profile)
		observation.Snapshot.AudienceSignals = sanitizeMap(observation.Snapshot.AudienceSignals)
	}
}

func sanitizeContentObservation(observation *ContentObservation) {
	observation.Summary = sanitizeMap(observation.Summary)
	observation.Metric.AttributionMetadata = sanitizeMap(observation.Metric.AttributionMetadata)
	observation.Metric.RawMetrics = sanitizeMap(observation.Metric.RawMetrics)
}

func sanitizeMap(value map[string]any) map[string]any {
	encoded, _ := json.Marshal(value)
	normalized := map[string]any{}
	_ = json.Unmarshal(encoded, &normalized)
	result, _ := sanitizeEvidence(normalized, 0).(map[string]any)
	if result == nil {
		return map[string]any{}
	}
	return result
}

func sanitizeEvidence(value any, depth int) any {
	if depth >= 8 {
		return "[truncated]"
	}
	switch current := value.(type) {
	case map[string]any:
		result := map[string]any{}
		count := 0
		for key, item := range current {
			lower := strings.ToLower(key)
			if strings.Contains(lower, "cookie") || strings.Contains(lower, "token") || strings.Contains(lower, "authorization") || strings.Contains(lower, "signature") || strings.Contains(lower, "session") || strings.Contains(lower, "password") {
				continue
			}
			if count >= 200 {
				break
			}
			result[key] = sanitizeEvidence(item, depth+1)
			count++
		}
		return result
	case []any:
		if len(current) > 200 {
			current = current[:200]
		}
		result := make([]any, len(current))
		for index, item := range current {
			result[index] = sanitizeEvidence(item, depth+1)
		}
		return result
	case string:
		if len(current) > 4096 {
			return current[:4096]
		}
		return current
	default:
		return current
	}
}

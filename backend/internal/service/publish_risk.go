package service

import (
	"regexp"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

type PublishRiskStatus string

const (
	PublishRiskPending       PublishRiskStatus = "pending"
	PublishRiskHealthy       PublishRiskStatus = "healthy"
	PublishRiskRestricted    PublishRiskStatus = "restricted"
	PublishRiskIndeterminate PublishRiskStatus = "indeterminate"
)

const publishRiskMetadataKey = "riskObservation"

var strongRestrictionSignal = regexp.MustCompile(`(?i)(账号.{0,8}(异常|限制|违规|封禁|冻结)|被限制|限制发布|禁止发布|暂停发布|停止发布|不可发布|publish.{0,8}(restricted|suspended|disabled)|account.{0,8}(restricted|suspended|disabled|frozen))`)

type PublishRiskSignals struct {
	Platform        string
	CollectorStatus string
	ContentStatus   string
	StatusText      string
	ContentVisible  bool
	EvidenceSource  string
	ObservedAt      time.Time
	BrowserRuntime  map[string]any
}

type PublishRiskObservation struct {
	Status         PublishRiskStatus
	Platform       string
	Reason         string
	EvidenceSource string
	StatusText     string
	ObservedAt     time.Time
	BrowserRuntime map[string]any
}

func PendingPublishRiskObservation(platform string, observedAt time.Time, browserRuntime map[string]any) PublishRiskObservation {
	return newPublishRiskObservation(PublishRiskPending, PublishRiskSignals{
		Platform:       platform,
		EvidenceSource: "publish_submission",
		ObservedAt:     observedAt,
		BrowserRuntime: browserRuntime,
	}, "awaiting_delayed_observation")
}

func EvaluatePublishRisk(signals PublishRiskSignals) PublishRiskObservation {
	collectorStatus := strings.ToLower(strings.TrimSpace(signals.CollectorStatus))
	contentStatus := strings.ToLower(strings.TrimSpace(signals.ContentStatus))
	statusText := strings.TrimSpace(signals.StatusText)
	if collectorStatus == "pending_reconcile" || collectorStatus == "pending" {
		return newPublishRiskObservation(PublishRiskPending, signals, "content_reconciliation_pending")
	}
	if strongRestrictionSignal.MatchString(statusText) {
		return newPublishRiskObservation(PublishRiskRestricted, signals, "platform_restriction_signal")
	}
	if contentStatus == "warning" || statusText != "" {
		return newPublishRiskObservation(PublishRiskIndeterminate, signals, "platform_warning_requires_review")
	}
	if signals.ContentVisible || strings.Contains(contentStatus, "visible") {
		return newPublishRiskObservation(PublishRiskHealthy, signals, "published_content_visible")
	}
	return newPublishRiskObservation(PublishRiskIndeterminate, signals, "observation_has_no_decisive_signal")
}

func (observation PublishRiskObservation) Metadata() map[string]any {
	result := map[string]any{
		"status":         string(observation.Status),
		"platform":       observation.Platform,
		"reason":         observation.Reason,
		"evidenceSource": observation.EvidenceSource,
		"observedAt":     normalizedObservationTime(observation.ObservedAt).Format(time.RFC3339Nano),
	}
	if observation.StatusText != "" {
		result["statusText"] = observation.StatusText
	}
	if len(observation.BrowserRuntime) > 0 {
		result["browserRuntime"] = cloneAnyMap(observation.BrowserRuntime)
	}
	return result
}

func ApplyPublishRiskToJob(job model.PublishJob, observation PublishRiskObservation) model.PublishJob {
	job.AttributionMetadata = mergePublishRiskMetadata(job.AttributionMetadata, observation.Metadata())
	return job
}

func ApplyPublishRiskToResult(result model.PublishResultRecord, observation PublishRiskObservation) model.PublishResultRecord {
	result.Response = mergePublishRiskMetadata(result.Response, observation.Metadata())
	return result
}

func ApplyPublishRiskToAccount(account model.MediaAccount, jobID string, observation PublishRiskObservation) (model.MediaAccount, bool) {
	if observation.Status != PublishRiskRestricted {
		return account, false
	}
	account.HealthStatus = string(PublishRiskRestricted)
	account.HealthNotes = "平台后续观察确认账号发布能力受限，自动发布已暂停。"
	if observation.StatusText != "" {
		account.HealthNotes += " " + observation.StatusText
	}
	if account.CredentialMeta == nil {
		account.CredentialMeta = map[string]string{}
	}
	account.CredentialMeta["publishRiskStatus"] = string(observation.Status)
	account.CredentialMeta["publishRiskObservedAt"] = normalizedObservationTime(observation.ObservedAt).Format(time.RFC3339Nano)
	if strings.TrimSpace(jobID) != "" {
		account.CredentialMeta["publishRiskJobId"] = strings.TrimSpace(jobID)
	}
	return account, true
}

func AutomaticPublishBlockReason(account model.MediaAccount) string {
	healthStatus := strings.TrimSpace(account.HealthStatus)
	if strings.EqualFold(healthStatus, string(PublishRiskRestricted)) {
		return "media account is restricted by a delayed publish-risk observation"
	}
	if healthStatus == "" && strings.EqualFold(strings.TrimSpace(account.CredentialMeta["publishRiskStatus"]), string(PublishRiskRestricted)) {
		return "media account is restricted by a delayed publish-risk observation"
	}
	return ""
}

func PublishBrowserRuntime(response map[string]any) map[string]any {
	rawStatus, _ := response["rawStatus"].(map[string]any)
	runtime, _ := rawStatus["browserRuntime"].(map[string]any)
	return sanitizeBrowserRuntime(runtime)
}

func newPublishRiskObservation(status PublishRiskStatus, signals PublishRiskSignals, reason string) PublishRiskObservation {
	return PublishRiskObservation{
		Status:         status,
		Platform:       strings.TrimSpace(signals.Platform),
		Reason:         reason,
		EvidenceSource: strings.TrimSpace(signals.EvidenceSource),
		StatusText:     strings.TrimSpace(signals.StatusText),
		ObservedAt:     normalizedObservationTime(signals.ObservedAt),
		BrowserRuntime: sanitizeBrowserRuntime(signals.BrowserRuntime),
	}
}

func mergePublishRiskMetadata(existing map[string]any, observation map[string]any) map[string]any {
	result := cloneAnyMap(existing)
	result[publishRiskMetadataKey] = cloneAnyMap(observation)
	return result
}

func sanitizeBrowserRuntime(input map[string]any) map[string]any {
	allowed := map[string]bool{
		"persona": true, "engine": true, "egress": true, "hostPlatform": true, "hostArchitecture": true,
		"headless": true, "locale": true, "timezoneId": true, "viewport": true, "screen": true,
		"deviceScaleFactor": true, "browserSource": true, "browserBuild": true, "sourceTag": true,
		"sourceCommit": true, "artifactSha256": true, "fingerprintConfigured": true, "identityScope": true,
		"identityRevision": true, "seedDerivationVersion": true, "seedConfigured": true, "adapter": true,
		"mode": true, "region": true, "carrierClass": true, "routeGeneration": true, "routeSession": true, "affinity": true,
		"networkProfileRevision": true, "networkProfileScope": true, "networkProfileSource": true,
		"networkClass": true, "networkCountry": true, "networkRegion": true, "networkCarrierClass": true,
		"networkASN": true, "networkTimezone": true,
		"proxyConfigured": true, "purpose": true,
	}
	result := map[string]any{}
	for key, value := range input {
		if !allowed[key] {
			continue
		}
		switch typed := value.(type) {
		case string, bool, float64, int, int64:
			result[key] = typed
		case map[string]any:
			if key == "viewport" || key == "screen" {
				result[key] = cloneNumericMap(typed)
			}
		}
	}
	return result
}

func cloneNumericMap(input map[string]any) map[string]any {
	result := map[string]any{}
	for key, value := range input {
		switch typed := value.(type) {
		case float64, int, int64:
			result[key] = typed
		}
	}
	return result
}

func cloneAnyMap(input map[string]any) map[string]any {
	result := make(map[string]any, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func normalizedObservationTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value.UTC()
}

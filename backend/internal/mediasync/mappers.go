package mediasync

import (
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/integration/sohu"
	"geopress/backend/internal/integration/toutiao"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"
)

func MapXiaohongshuAccount(account model.MediaAccount, result xiaohongshu.AccountMetadataCollectResult, profileDir string, requestedAt time.Time) AccountObservation {
	capturedAt := observedAt(result.CapturedAt)
	name := firstNonEmpty(result.Metadata.DisplayName, account.Name)
	externalID := firstNonEmpty(result.Metadata.RedAccountID, account.ExternalID)
	status, health, notes, enabled := "connected", "healthy", "", true
	followerObserved := xhsMetricObserved(result.Metadata.AccountStats, "粉丝数")
	followingObserved := xhsMetricObserved(result.Metadata.AccountStats, "关注数")
	combinedObserved := xhsMetricObserved(result.Metadata.AccountStats, "获赞与收藏")
	coverage := map[string]any{
		"followerCount":          coverageValue(followerObserved),
		"followingCount":         coverageValue(followingObserved),
		"contentCount":           CoverageUnavailable,
		"totalLikeCount":         CoverageUnavailable,
		"totalFavoriteCount":     CoverageUnavailable,
		"totalCommentCount":      CoverageUnavailable,
		"totalShareCount":        CoverageUnavailable,
		"likedAndFavoritedCount": coverageValue(combinedObserved),
		"engagementRate":         CoverageUnavailable,
	}
	aggregation := map[string]any{
		"followerCount":          AggregationPoint,
		"followingCount":         AggregationPoint,
		"likedAndFavoritedCount": AggregationLifetime,
	}
	// 小红书只暴露“获赞与收藏”合并值，不能拆成独立点赞或收藏累计。
	rawMetrics := map[string]any{
		"accountStats":           result.Metadata.AccountStats,
		"overviewMetrics":        result.Metadata.OverviewMetrics,
		"likedAndFavoritedCount": result.Metadata.LikedAndFavoritedCount,
		"collectorStatus":        result.Status,
		"collectorSelectors":     result.Selectors,
		"rawRedAccountText":      result.Metadata.RawRedAccountText,
		"normalization":          normalization(coverage, aggregation, "unknown"),
	}
	snapshot := &model.MediaAccountMetricSnapshot{
		ID:                 fmt.Sprintf("mams_xhs_%s_%d", account.ID, capturedAt.UnixNano()),
		WorkspaceID:        account.WorkspaceID,
		MediaAccountID:     account.ID,
		PlatformID:         account.PlatformID,
		Source:             "browser_visible_dom",
		CapturedAt:         capturedAt,
		FollowerCount:      result.Metadata.FollowerCount,
		FollowingCount:     result.Metadata.FollowingCount,
		TotalLikeCount:     0,
		TotalFavoriteCount: 0,
		RawMetrics:         rawMetrics,
		Profile: map[string]any{
			"displayName":      result.Metadata.DisplayName,
			"redAccountId":     result.Metadata.RedAccountID,
			"avatarUrl":        result.Metadata.AvatarURL,
			"accountStatusAlt": result.Metadata.AccountStatusAlt,
			"pageUrl":          result.PageURL,
		},
		AudienceSignals: map[string]any{},
		FreshnessStatus: "fresh",
		CreatedAt:       capturedAt,
	}
	return AccountObservation{
		Patch: AccountPatch{
			Name:                &name,
			ExternalID:          &externalID,
			Status:              &status,
			HealthStatus:        &health,
			HealthNotes:         &notes,
			SyncEnabled:         &enabled,
			LastProfileSyncedAt: &capturedAt,
			LastMetricsSyncedAt: &capturedAt,
			LastCheckedAt:       &capturedAt,
			MatrixMetadataPatch: map[string]any{
				"platformMetadata": map[string]any{
					"displayName": result.Metadata.DisplayName, "redAccountId": result.Metadata.RedAccountID,
					"avatarUrl": result.Metadata.AvatarURL, "accountStatusAlt": result.Metadata.AccountStatusAlt,
					"profileBaseText": result.Metadata.ProfileBaseText, "accountCardText": result.Metadata.AccountCardText,
					"source": result.DataSource, "pageUrl": result.PageURL, "profileDir": profileDir, "capturedAt": capturedAt,
				},
				"lastMetadataSync": map[string]any{"source": result.DataSource, "status": result.Status, "capturedAt": capturedAt, "requestedAt": requestedAt},
			},
		},
		Snapshot: snapshot,
		Summary: map[string]any{
			"displayName": result.Metadata.DisplayName, "redAccountId": result.Metadata.RedAccountID,
			"followerCount": result.Metadata.FollowerCount, "followingCount": result.Metadata.FollowingCount,
			"likedAndFavoritedCount": result.Metadata.LikedAndFavoritedCount, "snapshotId": snapshot.ID,
			"capturedAt": capturedAt, "dataSource": result.DataSource,
		},
	}
}

func MapToutiaoAccount(account model.MediaAccount, result toutiao.AccountMetadataCollectResult, profileDir string, requestedAt time.Time) AccountObservation {
	capturedAt := observedAt(result.CapturedAt)
	name := firstNonEmpty(result.Metadata.DisplayName, account.Name)
	externalID := firstNonEmpty(result.Metadata.UserID, result.Metadata.MediaID, account.ExternalID)
	status, health, notes, enabled := "connected", "healthy", "", true
	followerObserved := toutiaoMetricObserved(result, "followerCount", "total_fans_count", "total_subscribe_count", "粉丝数")
	contentObserved := toutiaoMetricObserved(result, "contentCount", "thread_count", "total_number", "作品数", "内容数")
	readObserved := toutiaoMetricObserved(result, "totalReadPlayCount", "total_read_play_count", "总阅读(播放)量", "总阅读量")
	coverage := map[string]any{
		"followerCount": coverageValue(followerObserved), "followingCount": CoverageUnavailable,
		"contentCount": coverageValue(contentObserved), "totalLikeCount": CoverageUnavailable,
		"totalFavoriteCount": CoverageUnavailable, "totalCommentCount": CoverageUnavailable,
		"totalShareCount": CoverageUnavailable, "totalReadPlayCount": coverageValue(readObserved),
		"engagementRate": CoverageUnavailable,
	}
	aggregation := map[string]any{"followerCount": AggregationPoint, "contentCount": AggregationPoint, "totalReadPlayCount": AggregationLifetime}
	rawMetrics := map[string]any{
		"userInfo": result.Metadata.UserInfo, "homeStatistic": result.Metadata.HomeStatistic,
		"worksSummary": result.Metadata.WorksSummary, "worksListSummary": result.Metadata.WorksListSummary,
		"visibleMetrics": result.Metadata.VisibleMetrics, "collectorStatus": result.Status,
		"collectorSelectors": result.Selectors, "diagnostics": result.Diagnostics,
		"normalization": normalization(coverage, aggregation, "unknown"),
	}
	snapshot := &model.MediaAccountMetricSnapshot{
		ID: fmt.Sprintf("mams_toutiao_%s_%d", account.ID, capturedAt.UnixNano()), WorkspaceID: account.WorkspaceID,
		MediaAccountID: account.ID, PlatformID: account.PlatformID, Source: "browser_context_request", CapturedAt: capturedAt,
		FollowerCount: result.Metadata.FollowerCount, ContentCount: result.Metadata.ContentCount,
		AudienceSignals: map[string]any{}, Profile: map[string]any{
			"displayName": result.Metadata.DisplayName, "userId": result.Metadata.UserID, "mediaId": result.Metadata.MediaID,
			"avatarUrl": result.Metadata.AvatarURL, "profileUrl": result.Metadata.ProfileURL, "pageUrl": result.PageURL,
		}, RawMetrics: rawMetrics, FreshnessStatus: "fresh", CreatedAt: capturedAt,
	}
	return AccountObservation{
		Patch: AccountPatch{
			Name: &name, ExternalID: &externalID, Status: &status, HealthStatus: &health, HealthNotes: &notes, SyncEnabled: &enabled,
			LastProfileSyncedAt: &capturedAt, LastMetricsSyncedAt: &capturedAt, LastCheckedAt: &capturedAt,
			MatrixMetadataPatch: map[string]any{
				"platformMetadata": map[string]any{
					"displayName": result.Metadata.DisplayName, "userId": result.Metadata.UserID, "mediaId": result.Metadata.MediaID,
					"avatarUrl": result.Metadata.AvatarURL, "profileUrl": result.Metadata.ProfileURL, "isCreator": result.Metadata.IsCreator,
					"authType": result.Metadata.AuthType, "followerCount": result.Metadata.FollowerCount, "contentCount": result.Metadata.ContentCount,
					"totalReadPlayCount": result.Metadata.TotalReadPlayCount, "source": result.DataSource, "pageUrl": result.PageURL,
					"profileDir": profileDir, "capturedAt": capturedAt,
				},
				"lastMetadataSync": map[string]any{"source": result.DataSource, "status": result.Status, "capturedAt": capturedAt, "requestedAt": requestedAt},
			},
		},
		Snapshot: snapshot,
		Summary: map[string]any{
			"displayName": result.Metadata.DisplayName, "userId": result.Metadata.UserID, "mediaId": result.Metadata.MediaID,
			"followerCount": result.Metadata.FollowerCount, "contentCount": result.Metadata.ContentCount,
			"totalReadPlayCount": result.Metadata.TotalReadPlayCount, "snapshotId": snapshot.ID,
			"capturedAt": capturedAt, "dataSource": result.DataSource,
		},
	}
}

func MapSohuAccount(account model.MediaAccount, result sohu.AccountMetadataCollectResult, profileDir string, requestedAt time.Time) AccountObservation {
	capturedAt := observedAt(result.CapturedAt)
	name := firstNonEmpty(result.Metadata.DisplayName, account.Name)
	externalID := firstNonEmpty(result.Metadata.AccountID, account.ExternalID)
	status, health, notes, enabled := "connected", SohuHealthStatus(result.Metadata), SohuHealthNotes(result.Metadata), true
	coverage := map[string]any{
		"followerCount": CoverageUnavailable, "followingCount": CoverageUnavailable, "contentCount": CoverageUnavailable,
		"totalLikeCount": CoverageUnavailable, "totalFavoriteCount": CoverageUnavailable,
		"totalCommentCount": CoverageUnavailable, "totalShareCount": CoverageUnavailable,
		"engagementRate": CoverageUnavailable,
	}
	rawMetrics := map[string]any{
		"accountInfo": result.Metadata.AccountInfo, "listAccount": result.Metadata.ListAccount,
		"registerInfo": result.Metadata.RegisterInfo, "rightsSummary": result.Metadata.RightsSummary,
		"commonAuth": result.Metadata.CommonAuth, "userCheck": result.Metadata.UserCheck,
		"visibleText": result.Metadata.VisibleText, "collectorStatus": result.Status,
		"collectorSelectors": result.Selectors, "diagnostics": result.Diagnostics,
		"normalization": normalization(coverage, map[string]any{}, "unknown"),
	}
	// 搜狐当前只观测到账号资料。保留 profile 快照，但不推进 last_metrics_synced_at。
	snapshot := &model.MediaAccountMetricSnapshot{
		ID: fmt.Sprintf("mams_sohu_%s_%d", account.ID, capturedAt.UnixNano()), WorkspaceID: account.WorkspaceID,
		MediaAccountID: account.ID, PlatformID: account.PlatformID, Source: "browser_context_request", CapturedAt: capturedAt,
		AudienceSignals: map[string]any{}, Profile: map[string]any{
			"displayName": result.Metadata.DisplayName, "accountId": result.Metadata.AccountID, "orgId": result.Metadata.OrgID,
			"avatarUrl": result.Metadata.AvatarURL, "profileUrl": result.Metadata.ProfileURL,
			"statusName": result.Metadata.StatusName, "pageUrl": result.PageURL,
		}, RawMetrics: rawMetrics, FreshnessStatus: "profile_only", CreatedAt: capturedAt,
	}
	return AccountObservation{
		Patch: AccountPatch{
			Name: &name, ExternalID: &externalID, Status: &status, HealthStatus: &health, HealthNotes: &notes, SyncEnabled: &enabled,
			LastProfileSyncedAt: &capturedAt, LastCheckedAt: &capturedAt,
			MatrixMetadataPatch: map[string]any{
				"platformMetadata": map[string]any{
					"displayName": result.Metadata.DisplayName, "accountId": result.Metadata.AccountID, "orgId": result.Metadata.OrgID,
					"userId": result.Metadata.UserID, "userCode": result.Metadata.UserCode, "avatarUrl": result.Metadata.AvatarURL,
					"profileUrl": result.Metadata.ProfileURL, "accountType": result.Metadata.AccountType,
					"accountTypeName": result.Metadata.AccountTypeName, "statusCode": result.Metadata.StatusCode,
					"statusName": result.Metadata.StatusName, "registerStatus": result.Metadata.RegisterStatus,
					"securityScore": result.Metadata.SecurityScore, "riskLevel": result.Metadata.RiskLevel,
					"newUser": result.Metadata.NewUser, "admin": result.Metadata.Admin, "hasOperator": result.Metadata.HasOperator,
					"userIsOperator": result.Metadata.UserIsOperator, "orgStatusName": result.Metadata.OrgStatusName,
					"provinceName": result.Metadata.ProvinceName, "cityName": result.Metadata.CityName,
					"source": result.DataSource, "pageUrl": result.PageURL, "profileDir": profileDir, "capturedAt": capturedAt,
					"normalization": normalization(coverage, map[string]any{}, "unknown"),
				},
				"lastMetadataSync": map[string]any{"source": result.DataSource, "status": result.Status, "capturedAt": capturedAt, "requestedAt": requestedAt},
			},
		},
		Snapshot: snapshot,
		Summary: map[string]any{
			"displayName": result.Metadata.DisplayName, "accountId": result.Metadata.AccountID, "orgId": result.Metadata.OrgID,
			"statusName": result.Metadata.StatusName, "snapshotId": snapshot.ID, "capturedAt": capturedAt, "dataSource": result.DataSource,
		},
	}
}

func MapXiaohongshuContent(account model.MediaAccount, platform model.MediaPlatform, content model.Content, publishJob model.PublishJob, result xiaohongshu.ContentMetadataCollectResult, requestedAt time.Time) ContentObservation {
	if result.Metadata == nil {
		summary := XHSContentSummary(result, "")
		summary["riskObservation"] = XHSPublishRisk(result, observedAt(result.CapturedAt)).Metadata()
		return ContentObservation{Summary: summary}
	}
	capturedAt := result.Metadata.CapturedAt
	if capturedAt.IsZero() {
		capturedAt = observedAt(result.CapturedAt)
	}
	metadata, values := result.Metadata, result.Metadata.Metrics
	externalID := firstNonEmpty(metadata.ExternalContentID, result.ExternalContentID)
	externalURL := firstNonEmpty(metadata.ExternalURL, result.ExternalURL, publishJob.ExternalURL)
	coverage := map[string]any{}
	aggregation := map[string]any{}
	for key, value := range map[string]int{
		"impressionCount": values.ImpressionCount, "viewCount": values.ViewCount, "likeCount": values.LikeCount,
		"commentCount": values.CommentCount, "shareCount": values.ShareCount, "favoriteCount": values.FavoriteCount, "clickCount": values.ClickCount,
	} {
		coverage[key] = coverageValue(value != 0 || rawContainsKey(metadata.RawMetrics, key))
		aggregation[key] = AggregationLifetime
	}
	coverage["engagementRate"] = coverageValue(values.EngagementRate != 0 || rawContainsKey(metadata.RawMetrics, "engagementRate"))
	aggregation["engagementRate"] = AggregationUnknown
	metricDate := capturedAt.Format("2006-01-02")
	metric := model.ContentMetric{
		ID: fmt.Sprintf("cm_xhs_%s_%s", externalID, metricDate), WorkspaceID: account.WorkspaceID, ContentID: content.ID,
		PublishJobID: publishJob.ID, MediaAccountID: account.ID, PlatformID: platform.ID, ExternalContentID: externalID,
		ExternalURL: externalURL, MetricDate: metricDate, CapturedAt: capturedAt, ImpressionCount: values.ImpressionCount,
		ViewCount: values.ViewCount, LikeCount: values.LikeCount, CommentCount: values.CommentCount, ShareCount: values.ShareCount,
		FavoriteCount: values.FavoriteCount, ClickCount: values.ClickCount, EngagementRate: values.EngagementRate,
		AttributionMetadata: map[string]any{
			"platform": xiaohongshu.PlatformType, "source": result.DataSource, "collectorStatus": result.Status,
			"confidence": metadata.Confidence, "matchStrategy": metadata.MatchStrategy, "matchScore": metadata.MatchScore,
			"matchKeyword": metadata.MatchKeyword, "sourceUrl": metadata.SourceURL, "title": metadata.Title,
			"publishedAt": metadata.PublishedAt, "requestedAt": requestedAt, "publishJobStatus": publishJob.Status,
			"attributionSource": "xiaohongshu_content_metadata_sync",
			"normalization":     normalization(coverage, aggregation, rateBasis(coverage["engagementRate"] == CoverageObserved)),
		},
		RawMetrics: map[string]any{
			"collector":  map[string]any{"status": result.Status, "dataSource": result.DataSource, "pageUrl": result.PageURL, "externalContentId": result.ExternalContentID, "capturedAt": result.CapturedAt},
			"rawMetrics": metadata.RawMetrics, "status": metadata.Status, "statusText": metadata.StatusText, "diagnostics": result.Diagnostics,
		},
		CreatedAt: capturedAt,
	}
	summary := XHSContentSummary(result, metric.ID)
	summary["riskObservation"] = XHSPublishRisk(result, capturedAt).Metadata()
	return ContentObservation{Metric: metric, Summary: summary}
}

func XHSPublishRisk(result xiaohongshu.ContentMetadataCollectResult, observedAt time.Time) service.PublishRiskObservation {
	signals := service.PublishRiskSignals{Platform: xiaohongshu.PlatformType, CollectorStatus: result.Status, EvidenceSource: "xiaohongshu_content_metadata_sync", ObservedAt: observedAt}
	if result.Metadata != nil {
		signals.ContentStatus = result.Metadata.Status
		signals.StatusText = result.Metadata.StatusText
		signals.ContentVisible = result.Metadata.ExternalContentID != ""
	}
	return service.EvaluatePublishRisk(signals)
}

func XHSContentSummary(result xiaohongshu.ContentMetadataCollectResult, metricID string) map[string]any {
	summary := map[string]any{"status": result.Status, "externalContentId": result.ExternalContentID, "externalUrl": result.ExternalURL, "capturedAt": result.CapturedAt, "dataSource": result.DataSource, "pageUrl": result.PageURL, "metricId": metricID}
	if result.Metadata != nil {
		summary["viewCount"], summary["likeCount"], summary["commentCount"] = result.Metadata.Metrics.ViewCount, result.Metadata.Metrics.LikeCount, result.Metadata.Metrics.CommentCount
		summary["shareCount"], summary["favoriteCount"] = result.Metadata.Metrics.ShareCount, result.Metadata.Metrics.FavoriteCount
		summary["confidence"], summary["matchStrategy"] = result.Metadata.Confidence, result.Metadata.MatchStrategy
	}
	if value := stringFromAny(result.Diagnostics["error"]); value != "" {
		summary["diagnosticError"] = value
	}
	return summary
}

func SohuHealthStatus(metadata sohu.AccountMetadataSnapshot) string {
	if strings.Contains(strings.TrimSpace(metadata.StatusName), "新手") || strings.Contains(metadata.VisibleText, "实名认证可解锁") {
		return "warning"
	}
	return "healthy"
}

func SohuHealthNotes(metadata sohu.AccountMetadataSnapshot) string {
	if SohuHealthStatus(metadata) == "warning" {
		return "搜狐号当前处于新手期或未完成实名认证，发布和数据能力可能受限。"
	}
	return ""
}

func normalization(coverage map[string]any, aggregation map[string]any, rateBasis any) map[string]any {
	return map[string]any{"metricCoverage": coverage, "aggregationMode": aggregation, "engagementRateBasis": rateBasis}
}

func rateBasis(observed bool) string {
	if observed {
		return "platform_reported"
	}
	return "unknown"
}

func xhsMetricObserved(metrics map[string]xiaohongshu.CollectedMetric, key string) bool {
	metric, ok := metrics[key]
	return ok && metric.Value != nil
}

func toutiaoMetricObserved(result toutiao.AccountMetadataCollectResult, keys ...string) bool {
	for _, key := range keys {
		if metric, ok := result.Metadata.VisibleMetrics[key]; ok && metric.Value != nil {
			return true
		}
		if rawContainsKey(result.Metadata.UserInfo, key) || rawContainsKey(result.Metadata.HomeStatistic, key) || rawContainsKey(result.Metadata.WorksSummary, key) || rawContainsKey(result.Metadata.WorksListSummary, key) {
			return true
		}
	}
	return false
}

func coverageValue(observed bool) string {
	if observed {
		return CoverageObserved
	}
	return CoverageUnavailable
}

func observedAt(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value.UTC()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func stringFromAny(value any) string {
	result, _ := value.(string)
	return strings.TrimSpace(result)
}

func rawContainsKey(value any, target string) bool {
	target = normalizedMetricKey(target)
	switch current := value.(type) {
	case map[string]any:
		for key, item := range current {
			if normalizedMetricKey(key) == target || rawContainsKey(item, target) {
				return true
			}
		}
	case []any:
		for _, item := range current {
			if rawContainsKey(item, target) {
				return true
			}
		}
	}
	return false
}

func normalizedMetricKey(value string) string {
	value = strings.ToLower(value)
	value = strings.NewReplacer("_", "", "-", "", " ", "").Replace(value)
	return value
}

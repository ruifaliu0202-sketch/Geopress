package handler

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

const campaignReportMetricStaleAfter = 72 * time.Hour

type campaignReportInput struct {
	Campaign        model.Campaign
	CampaignTopics  []model.CampaignTopic
	CalendarItems   []model.CampaignCalendarItem
	Contents        []model.Content
	Schedules       []model.PublishSchedule
	Jobs            []model.PublishJob
	Accounts        []model.MediaAccount
	Platforms       []model.MediaPlatform
	ContentMetrics  []model.ContentMetric
	CampaignMetrics []model.CampaignMetric
	CampaignRollups []model.CampaignRollup
	Now             time.Time
}

type campaignReportItemContext struct {
	item               model.CampaignCalendarItem
	resolvedContentID  string
	effectiveAccountID string
	accountConflict    bool
	conflictAccountIDs []string
	publishJobIDs      []string
	category           string
	title              string
	externalURL        string
}

type campaignMetricAttribution struct {
	key           string
	path          string
	contentRowKey string
	contextIndex  int
	metric        model.ContentMetric
}

type campaignReportAccumulator struct {
	totals              model.CampaignAttributionMetricTotals
	metricSnapshotCount int
	firstMetricDate     string
	lastMetricDate      string
	latestCapturedAt    *time.Time
	calendarItemIDs     map[string]bool
	contentIDs          map[string]bool
	publishJobIDs       map[string]bool
	accountIDs          map[string]bool
	scheduledItemIDs    map[string]bool
	publishedItemIDs    map[string]bool
	failedItemIDs       map[string]bool
}

type campaignReportContentRow struct {
	calendarItemID string
	contentID      string
	publishJobID   string
	mediaAccountID string
	platformID     string
	title          string
	status         string
	externalURL    string
	acc            *campaignReportAccumulator
}

type campaignReportWindowRow struct {
	key         string
	label       string
	start       time.Time
	end         time.Time
	granularity string
	acc         *campaignReportAccumulator
}

func buildCampaignReportSummary(input campaignReportInput) model.CampaignReportSummary {
	if input.Now.IsZero() {
		input.Now = time.Now().UTC()
	} else {
		input.Now = input.Now.UTC()
	}

	workspaceID := input.Campaign.WorkspaceID
	campaignID := input.Campaign.ID
	calendarItems := filterCampaignReportCalendarItems(input.CalendarItems, workspaceID, campaignID)
	contents := filterCampaignReportContents(input.Contents, workspaceID)
	schedules := filterCampaignReportSchedules(input.Schedules, workspaceID)
	jobs := filterCampaignReportJobs(input.Jobs, workspaceID)
	accounts := filterCampaignReportAccounts(input.Accounts, workspaceID)
	contentMetrics := filterCampaignReportContentMetrics(input.ContentMetrics, workspaceID)
	campaignMetrics := filterCampaignMetrics(input.CampaignMetrics, workspaceID, campaignID)
	campaignRollups := filterCampaignRollups(input.CampaignRollups, workspaceID, campaignID)

	contentByID := map[string]model.Content{}
	for _, item := range contents {
		contentByID[item.ID] = item
	}
	scheduleByID := map[string]model.PublishSchedule{}
	for _, item := range schedules {
		scheduleByID[item.ID] = item
	}
	jobByID := map[string]model.PublishJob{}
	jobsByScheduleID := map[string][]model.PublishJob{}
	for _, item := range jobs {
		jobByID[item.ID] = item
		if item.ScheduleID != "" {
			jobsByScheduleID[item.ScheduleID] = append(jobsByScheduleID[item.ScheduleID], item)
		}
	}
	accountByID := map[string]model.MediaAccount{}
	for _, item := range accounts {
		accountByID[item.ID] = item
	}
	platformByID := map[string]model.MediaPlatform{}
	for _, item := range input.Platforms {
		platformByID[item.ID] = item
	}

	statusCounts := map[string]int{}
	contentIDs := map[string]bool{}
	publishJobIDs := map[string]bool{}
	scheduledItemCount := 0
	publishedItemCount := 0
	failedItemCount := 0
	warnings := newCampaignReportWarningSet()

	contexts := make([]campaignReportItemContext, 0, len(calendarItems))
	jobContextIndexes := map[string][]int{}
	contentAccountContextIndexes := map[string][]int{}
	ambiguousContentAccountKeys := map[string]bool{}
	reportAccountIDs := map[string]bool{}

	for _, item := range calendarItems {
		statusCounts[string(item.Status)]++
		context := buildCampaignReportItemContext(item, contentByID, scheduleByID, jobByID, jobsByScheduleID)
		context.category = classifyCampaignReportItem(item, context.publishJobIDs, jobByID)
		switch context.category {
		case "scheduled":
			scheduledItemCount++
		case "published":
			publishedItemCount++
		case "failed":
			failedItemCount++
		}
		if context.resolvedContentID != "" {
			contentIDs[context.resolvedContentID] = true
		}
		for _, jobID := range context.publishJobIDs {
			if jobID == "" {
				continue
			}
			publishJobIDs[jobID] = true
			jobContextIndexes[jobID] = append(jobContextIndexes[jobID], len(contexts))
		}
		if context.effectiveAccountID != "" {
			reportAccountIDs[context.effectiveAccountID] = true
		}
		if context.accountConflict {
			warnings.add(fmt.Sprintf("排期 %s 的账号与发布链路账号不一致，content/account 指标不会自动归因。", item.ID))
			for _, accountID := range context.conflictAccountIDs {
				if context.resolvedContentID != "" && accountID != "" {
					ambiguousContentAccountKeys[campaignContentAccountKey(context.resolvedContentID, accountID)] = true
				}
			}
		} else if context.resolvedContentID != "" && context.effectiveAccountID != "" {
			key := campaignContentAccountKey(context.resolvedContentID, context.effectiveAccountID)
			contentAccountContextIndexes[key] = append(contentAccountContextIndexes[key], len(contexts))
		}
		contexts = append(contexts, context)
	}

	for _, accountID := range input.Campaign.MediaAccountIDs {
		if strings.TrimSpace(accountID) != "" {
			reportAccountIDs[accountID] = true
		}
	}

	campaignAcc := newCampaignReportAccumulator()
	platformAccs := map[string]*campaignReportAccumulator{}
	accountAccs := map[string]*campaignReportAccumulator{}
	contentRows := map[string]*campaignReportContentRow{}
	windowRows := map[string]*campaignReportWindowRow{}
	deduped := map[string]campaignMetricAttribution{}
	rawAttributedCount := 0
	rawUnattributedCount := 0
	ambiguousMetricCount := 0

	for _, context := range contexts {
		if len(context.publishJobIDs) == 0 {
			accountID := context.effectiveAccountID
			platformID := campaignAccountPlatformID(accountID, accountByID)
			row := ensureCampaignContentRow(contentRows, campaignContentRowKey(context.item.ID, "", accountID), context, "", accountID, platformID, context.externalURL)
			row.acc.addContext(context, "", accountID)
			addCampaignReportAccountStructure(accountAccs, accountID, context, "")
			addCampaignReportPlatformStructure(platformAccs, platformID, context, "", accountID)
			continue
		}
		for _, jobID := range context.publishJobIDs {
			accountID := context.effectiveAccountID
			if job, ok := jobByID[jobID]; ok && job.MediaAccountID != "" {
				accountID = job.MediaAccountID
			}
			platformID := campaignAccountPlatformID(accountID, accountByID)
			row := ensureCampaignContentRow(contentRows, campaignContentRowKey(context.item.ID, jobID, accountID), context, jobID, accountID, platformID, context.externalURL)
			row.acc.addContext(context, jobID, accountID)
			addCampaignReportAccountStructure(accountAccs, accountID, context, jobID)
			addCampaignReportPlatformStructure(platformAccs, platformID, context, jobID, accountID)
		}
	}
	for accountID := range reportAccountIDs {
		if accountAccs[accountID] == nil {
			accountAccs[accountID] = newCampaignReportAccumulator()
		}
	}
	reportWindowFrom, reportWindowTo := campaignReportWindow(input.Campaign, calendarItems, campaignScopedPublishJobs(jobs, publishJobIDs), contentMetrics)

	for _, metric := range contentMetrics {
		if !campaignMetricInsideWindow(metric, reportWindowFrom, reportWindowTo) {
			continue
		}
		attribution, ok, ambiguous := attributeCampaignContentMetric(metric, input.Campaign.ID, contexts, jobByID, jobContextIndexes, contentAccountContextIndexes, ambiguousContentAccountKeys)
		if !ok {
			rawUnattributedCount++
			if ambiguous {
				ambiguousMetricCount++
			}
			continue
		}
		rawAttributedCount++
		groupKey := attribution.key + "|" + campaignMetricDateKey(metric)
		existing, exists := deduped[groupKey]
		if !exists || campaignMetricNewer(metric, existing.metric) {
			deduped[groupKey] = attribution
		}
	}

	for _, attribution := range deduped {
		context := contexts[attribution.contextIndex]
		metric := attribution.metric
		platformID := metric.PlatformID
		if platformID == "" {
			platformID = campaignAccountPlatformID(metric.MediaAccountID, accountByID)
		}
		if platformID == "" {
			warnings.add(fmt.Sprintf("指标 %s 缺少平台信息，已排除在平台维度合计之外。", metric.ID))
		}
		attributionAccountID := campaignReportFirstString(metric.MediaAccountID, context.effectiveAccountID)

		campaignAcc.addMetric(metric, context, metric.PublishJobID, attributionAccountID)
		if attributionAccountID != "" {
			if accountAccs[attributionAccountID] == nil {
				accountAccs[attributionAccountID] = newCampaignReportAccumulator()
			}
			accountAccs[attributionAccountID].addMetric(metric, context, metric.PublishJobID, attributionAccountID)
		}
		if platformID != "" {
			if platformAccs[platformID] == nil {
				platformAccs[platformID] = newCampaignReportAccumulator()
			}
			platformAccs[platformID].addMetric(metric, context, metric.PublishJobID, attributionAccountID)
		}
		rowKey := attribution.contentRowKey
		rowAccountID := attributionAccountID
		rowPublishJobID := metric.PublishJobID
		if rowPublishJobID == "" && attribution.path == "content_account" && len(context.publishJobIDs) == 1 {
			rowPublishJobID = context.publishJobIDs[0]
		}
		ensureCampaignContentRow(contentRows, rowKey, context, rowPublishJobID, rowAccountID, platformID, campaignReportFirstString(metric.ExternalURL, context.externalURL))
		if contentRows[rowKey].externalURL == "" {
			contentRows[rowKey].externalURL = campaignReportFirstString(metric.ExternalURL, context.externalURL)
		}
		contentRows[rowKey].acc.addMetric(metric, context, metric.PublishJobID, rowAccountID)

		windowKey, window := campaignMetricWindowRow(metric, reportWindowFrom, reportWindowTo)
		if windowRows[windowKey] == nil {
			windowRows[windowKey] = window
		}
		windowRows[windowKey].acc.addMetric(metric, context, metric.PublishJobID, rowAccountID)
	}

	totals := campaignAcc.attributionTotals()
	totals.CalendarItemCount = len(calendarItems)
	totals.ContentCount = len(contentIDs)
	totals.PublishJobCount = len(publishJobIDs)
	totals.ScheduledItemCount = scheduledItemCount
	totals.PublishedItemCount = publishedItemCount
	totals.FailedItemCount = failedItemCount

	coverage := buildCampaignAttributionCoverage(contexts, accountAccs, campaignAcc, rawUnattributedCount, ambiguousMetricCount, warnings)
	metricTotals := campaignReportMetricTotalsMap(campaignMetrics, totals)
	platformTotals := buildCampaignPlatformTotals(platformAccs, platformByID)
	accountTotals, scopedAccountsWithoutMetrics := buildCampaignAccountTotals(accountAccs, accountByID, platformByID, input.Now)
	contentTotals := buildCampaignContentTotals(contentRows)
	timeWindowTotals := buildCampaignTimeWindowTotals(windowRows)
	coverage.StaleMetricAccountCount = countStaleCampaignAccountTotals(accountTotals)
	coverage.Warnings = warnings.list()
	coverage.MetricMissingContentCount, coverage.MetricMissingPublishJobCount = campaignMissingMetricCounts(contexts, jobs, publishJobIDs, contentRows, deduped)
	coverage.PublishedOrSucceededJobCount = countSucceededCampaignJobs(jobs, publishJobIDs)

	reportMeta := model.CampaignAttributionReportMeta{
		MetricSource:               "content_metrics",
		MetricSnapshotCount:        totals.MetricSnapshotCount,
		AttributedMetricRowCount:   rawAttributedCount,
		UnattributedMetricRowCount: rawUnattributedCount,
		ReportingWindowFrom:        reportWindowFrom,
		ReportingWindowTo:          reportWindowTo,
		GeneratedAt:                input.Now,
		Warnings:                   warnings.list(),
	}

	recommendations := buildCampaignReportRecommendations(input.Campaign, calendarItems, jobs, publishJobIDs, coverage, scopedAccountsWithoutMetrics, totals.MetricSnapshotCount, scheduledItemCount, publishedItemCount, failedItemCount, input.Now)

	return model.CampaignReportSummary{
		WorkspaceID:         workspaceID,
		CampaignID:          campaignID,
		Status:              input.Campaign.Status,
		CalendarItemCount:   len(calendarItems),
		ContentCount:        len(contentIDs),
		PublishJobCount:     len(publishJobIDs),
		PlannedItemCount:    statusCounts[string(model.CampaignCalendarPlanned)],
		ScheduledItemCount:  scheduledItemCount,
		PublishedItemCount:  publishedItemCount,
		FailedItemCount:     failedItemCount,
		StatusCounts:        statusCounts,
		MetricTotals:        metricTotals,
		Metrics:             campaignMetrics,
		Rollups:             campaignRollups,
		Recommendations:     recommendations,
		ReportingWindowFrom: reportWindowFrom,
		ReportingWindowTo:   reportWindowTo,
		UpdatedAt:           input.Now,
		Totals:              totals,
		PlatformTotals:      platformTotals,
		AccountTotals:       accountTotals,
		ContentTotals:       contentTotals,
		TimeWindowTotals:    timeWindowTotals,
		AttributionCoverage: coverage,
		AttributionReport:   reportMeta,
	}
}

func buildCampaignReportItemContext(
	item model.CampaignCalendarItem,
	contentByID map[string]model.Content,
	scheduleByID map[string]model.PublishSchedule,
	jobByID map[string]model.PublishJob,
	jobsByScheduleID map[string][]model.PublishJob,
) campaignReportItemContext {
	context := campaignReportItemContext{item: item, title: item.Title}
	if item.ContentID != "" {
		context.resolvedContentID = item.ContentID
	}
	if item.PublishJobID != "" {
		context.publishJobIDs = append(context.publishJobIDs, item.PublishJobID)
		if job, ok := jobByID[item.PublishJobID]; ok {
			context.resolvedContentID = campaignReportFirstString(context.resolvedContentID, job.ContentID)
			context.externalURL = campaignReportFirstString(context.externalURL, job.ExternalURL)
		}
	} else if item.PublishScheduleID != "" {
		for _, job := range jobsByScheduleID[item.PublishScheduleID] {
			context.publishJobIDs = append(context.publishJobIDs, job.ID)
			context.resolvedContentID = campaignReportFirstString(context.resolvedContentID, job.ContentID)
			context.externalURL = campaignReportFirstString(context.externalURL, job.ExternalURL)
		}
	}
	if schedule, ok := scheduleByID[item.PublishScheduleID]; ok {
		context.resolvedContentID = campaignReportFirstString(context.resolvedContentID, schedule.ContentID)
	}
	if content, ok := contentByID[context.resolvedContentID]; ok && context.title == "" {
		context.title = content.Title
	}

	accountSet := map[string]bool{}
	if item.MediaAccountID != "" {
		accountSet[item.MediaAccountID] = true
	}
	if item.PublishJobID != "" {
		if job, ok := jobByID[item.PublishJobID]; ok && job.MediaAccountID != "" {
			accountSet[job.MediaAccountID] = true
		}
	} else {
		if schedule, ok := scheduleByID[item.PublishScheduleID]; ok && schedule.MediaAccountID != "" {
			accountSet[schedule.MediaAccountID] = true
		}
		for _, job := range jobsByScheduleID[item.PublishScheduleID] {
			if job.MediaAccountID != "" {
				accountSet[job.MediaAccountID] = true
			}
		}
	}
	for accountID := range accountSet {
		context.conflictAccountIDs = append(context.conflictAccountIDs, accountID)
	}
	sort.Strings(context.conflictAccountIDs)
	if len(context.conflictAccountIDs) == 1 {
		context.effectiveAccountID = context.conflictAccountIDs[0]
	}
	if len(context.conflictAccountIDs) > 1 {
		context.accountConflict = true
	}
	context.publishJobIDs = campaignReportUniqueStrings(context.publishJobIDs)
	return context
}

func classifyCampaignReportItem(item model.CampaignCalendarItem, publishJobIDs []string, jobByID map[string]model.PublishJob) string {
	if item.Status == model.CampaignCalendarSkipped || item.Status == model.CampaignCalendarCanceled {
		return "failed"
	}
	hasActive := false
	hasSucceeded := false
	for _, jobID := range publishJobIDs {
		switch jobByID[jobID].Status {
		case model.PublishJobFailed:
			return "failed"
		case model.PublishJobSucceeded:
			hasSucceeded = true
		case model.PublishJobQueued, model.PublishJobRunning, model.PublishJobManual, model.PublishJobRetrying:
			hasActive = true
		}
	}
	if hasSucceeded {
		return "published"
	}
	switch item.Status {
	case model.CampaignCalendarPublished:
		return "published"
	case model.CampaignCalendarScheduled:
		return "scheduled"
	}
	if hasActive {
		return "scheduled"
	}
	return "planned"
}

func attributeCampaignContentMetric(
	metric model.ContentMetric,
	campaignID string,
	contexts []campaignReportItemContext,
	jobByID map[string]model.PublishJob,
	jobContextIndexes map[string][]int,
	contentAccountContextIndexes map[string][]int,
	ambiguousContentAccountKeys map[string]bool,
) (campaignMetricAttribution, bool, bool) {
	if metric.PublishJobID != "" {
		indexes := jobContextIndexes[metric.PublishJobID]
		if len(indexes) == 1 {
			context := contexts[indexes[0]]
			if !campaignDirectJobMetricMatchesContext(metric, context, jobByID[metric.PublishJobID]) {
				return campaignMetricAttribution{}, false, true
			}
			accountID := metric.MediaAccountID
			if accountID == "" {
				accountID = context.effectiveAccountID
			}
			return campaignMetricAttribution{
				key:           "job:" + metric.PublishJobID,
				path:          "job",
				contentRowKey: campaignContentRowKey(context.item.ID, metric.PublishJobID, accountID),
				contextIndex:  indexes[0],
				metric:        metric,
			}, true, false
		}
		return campaignMetricAttribution{}, false, len(indexes) > 1
	}

	key := campaignContentAccountKey(metric.ContentID, metric.MediaAccountID)
	if ambiguousContentAccountKeys[key] {
		return campaignMetricAttribution{}, false, true
	}
	indexes := contentAccountContextIndexes[key]
	if len(indexes) == 1 {
		context := contexts[indexes[0]]
		if !campaignMetricMetadataMatchesContext(metric, campaignID, context.item.ID) {
			return campaignMetricAttribution{}, false, true
		}
		rowJobID := ""
		if len(context.publishJobIDs) == 1 {
			rowJobID = context.publishJobIDs[0]
		}
		return campaignMetricAttribution{
			key:           "content_account:" + metric.ContentID + ":" + metric.MediaAccountID,
			path:          "content_account",
			contentRowKey: campaignContentRowKey(context.item.ID, rowJobID, metric.MediaAccountID),
			contextIndex:  indexes[0],
			metric:        metric,
		}, true, false
	}
	return campaignMetricAttribution{}, false, len(indexes) > 1
}

func campaignDirectJobMetricMatchesContext(metric model.ContentMetric, context campaignReportItemContext, job model.PublishJob) bool {
	if metric.ContentID != "" {
		expectedContentID := campaignReportFirstString(job.ContentID, context.resolvedContentID)
		if expectedContentID != "" && metric.ContentID != expectedContentID {
			return false
		}
	}
	if metric.MediaAccountID != "" {
		expectedAccountID := campaignReportFirstString(job.MediaAccountID, context.effectiveAccountID)
		if expectedAccountID != "" && metric.MediaAccountID != expectedAccountID {
			return false
		}
	}
	return true
}

func campaignMetricMetadataMatchesContext(metric model.ContentMetric, campaignID string, calendarItemID string) bool {
	if len(metric.AttributionMetadata) == 0 {
		return false
	}
	metadataCampaignID := campaignReportStringMetadata(metric.AttributionMetadata, "campaignId")
	metadataCalendarItemID := campaignReportStringMetadata(metric.AttributionMetadata, "campaignCalendarItemId")
	if metadataCampaignID == "" || metadataCalendarItemID == "" {
		return false
	}
	return metadataCampaignID == campaignID && metadataCalendarItemID == calendarItemID
}

func campaignContentRowKey(calendarItemID string, publishJobID string, accountID string) string {
	if publishJobID != "" {
		return "item:" + calendarItemID + ":job:" + publishJobID
	}
	return "item:" + calendarItemID + ":account:" + accountID
}

func campaignContentAccountKey(contentID string, accountID string) string {
	return contentID + "\x00" + accountID
}

func newCampaignReportAccumulator() *campaignReportAccumulator {
	return &campaignReportAccumulator{
		calendarItemIDs:  map[string]bool{},
		contentIDs:       map[string]bool{},
		publishJobIDs:    map[string]bool{},
		accountIDs:       map[string]bool{},
		scheduledItemIDs: map[string]bool{},
		publishedItemIDs: map[string]bool{},
		failedItemIDs:    map[string]bool{},
	}
}

func (acc *campaignReportAccumulator) addMetric(metric model.ContentMetric, context campaignReportItemContext, publishJobID string, accountID string) {
	if acc == nil {
		return
	}
	acc.addContext(context, publishJobID, accountID)
	acc.metricSnapshotCount++
	acc.totals.ImpressionCount += int64(metric.ImpressionCount)
	acc.totals.ViewCount += int64(metric.ViewCount)
	acc.totals.LikeCount += int64(metric.LikeCount)
	acc.totals.CommentCount += int64(metric.CommentCount)
	acc.totals.ShareCount += int64(metric.ShareCount)
	acc.totals.FavoriteCount += int64(metric.FavoriteCount)
	acc.totals.ClickCount += int64(metric.ClickCount)
	acc.totals.EngagementCount += int64(metric.LikeCount + metric.CommentCount + metric.ShareCount + metric.FavoriteCount)
	metricDate := campaignMetricDateKey(metric)
	if metricDate != "" && (acc.firstMetricDate == "" || metricDate < acc.firstMetricDate) {
		acc.firstMetricDate = metricDate
	}
	if metricDate != "" && (acc.lastMetricDate == "" || metricDate > acc.lastMetricDate) {
		acc.lastMetricDate = metricDate
	}
	if !metric.CapturedAt.IsZero() && (acc.latestCapturedAt == nil || metric.CapturedAt.After(*acc.latestCapturedAt)) {
		capturedAt := metric.CapturedAt.UTC()
		acc.latestCapturedAt = &capturedAt
	}
}

func (acc *campaignReportAccumulator) addContext(context campaignReportItemContext, publishJobID string, accountID string) {
	if acc == nil {
		return
	}
	acc.calendarItemIDs[context.item.ID] = true
	if context.resolvedContentID != "" {
		acc.contentIDs[context.resolvedContentID] = true
	}
	if accountID != "" {
		acc.accountIDs[accountID] = true
	}
	if publishJobID != "" {
		acc.publishJobIDs[publishJobID] = true
	} else {
		for _, jobID := range context.publishJobIDs {
			if jobID != "" {
				acc.publishJobIDs[jobID] = true
			}
		}
	}
	switch context.category {
	case "scheduled":
		acc.scheduledItemIDs[context.item.ID] = true
	case "published":
		acc.publishedItemIDs[context.item.ID] = true
	case "failed":
		acc.failedItemIDs[context.item.ID] = true
	}
}

func (acc *campaignReportAccumulator) metricTotals() model.CampaignAttributionMetricTotals {
	if acc == nil {
		return model.CampaignAttributionMetricTotals{}
	}
	totals := acc.totals
	totals.CalendarItemCount = len(acc.calendarItemIDs)
	totals.ContentCount = len(acc.contentIDs)
	totals.PublishJobCount = len(acc.publishJobIDs)
	totals.ScheduledItemCount = len(acc.scheduledItemIDs)
	totals.PublishedItemCount = len(acc.publishedItemIDs)
	totals.FailedItemCount = len(acc.failedItemIDs)
	denominator := totals.ViewCount
	if denominator == 0 {
		denominator = totals.ImpressionCount
	}
	if denominator > 0 {
		totals.EngagementRate = float64(totals.EngagementCount) / float64(denominator)
	}
	return totals
}

func (acc *campaignReportAccumulator) attributionTotals() model.CampaignAttributionTotals {
	if acc == nil {
		return model.CampaignAttributionTotals{}
	}
	return model.CampaignAttributionTotals{
		CampaignAttributionMetricTotals: acc.metricTotals(),
		MetricSnapshotCount:             acc.metricSnapshotCount,
		FirstMetricDate:                 acc.firstMetricDate,
		LastMetricDate:                  acc.lastMetricDate,
		LatestCapturedAt:                acc.latestCapturedAt,
	}
}

func campaignReportMetricTotalsMap(campaignMetrics []model.CampaignMetric, totals model.CampaignAttributionTotals) map[string]float64 {
	values := map[string]float64{}
	for _, metric := range campaignMetrics {
		values[metric.MetricName] += metric.MetricValue
	}
	if totals.MetricSnapshotCount == 0 {
		return values
	}
	values["impressions"] = float64(totals.ImpressionCount)
	values["views"] = float64(totals.ViewCount)
	values["likes"] = float64(totals.LikeCount)
	values["comments"] = float64(totals.CommentCount)
	values["shares"] = float64(totals.ShareCount)
	values["favorites"] = float64(totals.FavoriteCount)
	values["clicks"] = float64(totals.ClickCount)
	values["engagements"] = float64(totals.EngagementCount)
	values["engagementRate"] = totals.EngagementRate
	return values
}

func buildCampaignAttributionCoverage(
	contexts []campaignReportItemContext,
	accountAccs map[string]*campaignReportAccumulator,
	campaignAcc *campaignReportAccumulator,
	rawUnattributedCount int,
	ambiguousMetricCount int,
	warnings *campaignReportWarningSet,
) model.CampaignAttributionCoverage {
	contentBackedItemCount := 0
	for _, context := range contexts {
		if context.resolvedContentID != "" {
			contentBackedItemCount++
		}
	}
	metricBackedAccounts := map[string]bool{}
	for accountID, acc := range accountAccs {
		if acc != nil && acc.metricSnapshotCount > 0 {
			metricBackedAccounts[accountID] = true
		}
	}
	return model.CampaignAttributionCoverage{
		AttributedCalendarItemCount: len(campaignAcc.calendarItemIDs),
		ContentBackedItemCount:      contentBackedItemCount,
		MetricBackedContentCount:    len(campaignAcc.contentIDs),
		MetricBackedAccountCount:    len(metricBackedAccounts),
		AmbiguousMetricMatchCount:   ambiguousMetricCount,
		UnattributedMetricRowCount:  rawUnattributedCount,
		Warnings:                    warnings.list(),
	}
}

func buildCampaignPlatformTotals(accs map[string]*campaignReportAccumulator, platformByID map[string]model.MediaPlatform) []model.CampaignPlatformAttributionTotal {
	items := []model.CampaignPlatformAttributionTotal{}
	for platformID, acc := range accs {
		platform := platformByID[platformID]
		totals := acc.metricTotals()
		items = append(items, model.CampaignPlatformAttributionTotal{
			PlatformID:          platformID,
			PlatformName:        campaignReportFirstString(platform.Name, platformID),
			PlatformType:        platform.Type,
			AccountCount:        len(acc.accountIDs),
			MetricSnapshotCount: acc.metricSnapshotCount,
			LatestCapturedAt:    acc.latestCapturedAt,
			Totals:              totals,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Totals.ViewCount != items[j].Totals.ViewCount {
			return items[i].Totals.ViewCount > items[j].Totals.ViewCount
		}
		if items[i].Totals.EngagementCount != items[j].Totals.EngagementCount {
			return items[i].Totals.EngagementCount > items[j].Totals.EngagementCount
		}
		return items[i].PlatformName < items[j].PlatformName
	})
	return items
}

func buildCampaignAccountTotals(accs map[string]*campaignReportAccumulator, accountByID map[string]model.MediaAccount, platformByID map[string]model.MediaPlatform, now time.Time) ([]model.CampaignAccountAttributionTotal, []string) {
	items := []model.CampaignAccountAttributionTotal{}
	accountsWithoutMetrics := []string{}
	for accountID, acc := range accs {
		account := accountByID[accountID]
		platform := platformByID[account.PlatformID]
		dataFreshness := campaignAccountDataFreshness(acc, now)
		if acc.metricSnapshotCount == 0 && len(acc.calendarItemIDs) > 0 {
			accountsWithoutMetrics = append(accountsWithoutMetrics, accountID)
		}
		items = append(items, model.CampaignAccountAttributionTotal{
			MediaAccountID:      accountID,
			MediaAccountName:    campaignReportFirstString(account.Name, accountID),
			PlatformID:          account.PlatformID,
			PlatformName:        campaignReportFirstString(platform.Name, account.PlatformID),
			PlatformType:        platform.Type,
			HealthStatus:        account.HealthStatus,
			SyncStatus:          account.LastSyncStatus,
			LastMetricsSyncedAt: account.LastMetricsSyncedAt,
			DataFreshness:       dataFreshness,
			MetricSnapshotCount: acc.metricSnapshotCount,
			LatestCapturedAt:    acc.latestCapturedAt,
			Totals:              acc.metricTotals(),
		})
	}
	sort.Strings(accountsWithoutMetrics)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Totals.ViewCount != items[j].Totals.ViewCount {
			return items[i].Totals.ViewCount > items[j].Totals.ViewCount
		}
		if items[i].Totals.EngagementCount != items[j].Totals.EngagementCount {
			return items[i].Totals.EngagementCount > items[j].Totals.EngagementCount
		}
		return items[i].MediaAccountName < items[j].MediaAccountName
	})
	return items, accountsWithoutMetrics
}

func buildCampaignContentTotals(rows map[string]*campaignReportContentRow) []model.CampaignContentAttributionTotal {
	items := []model.CampaignContentAttributionTotal{}
	for _, row := range rows {
		if row.contentID == "" {
			continue
		}
		totals := row.acc.attributionTotals()
		items = append(items, model.CampaignContentAttributionTotal{
			CalendarItemID:      row.calendarItemID,
			ContentID:           row.contentID,
			PublishJobID:        row.publishJobID,
			MediaAccountID:      row.mediaAccountID,
			PlatformID:          row.platformID,
			Title:               row.title,
			Status:              row.status,
			ExternalURL:         row.externalURL,
			MetricSnapshotCount: totals.MetricSnapshotCount,
			FirstMetricDate:     totals.FirstMetricDate,
			LastMetricDate:      totals.LastMetricDate,
			LatestCapturedAt:    totals.LatestCapturedAt,
			Totals:              totals.CampaignAttributionMetricTotals,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Totals.ViewCount != items[j].Totals.ViewCount {
			return items[i].Totals.ViewCount > items[j].Totals.ViewCount
		}
		if items[i].Totals.EngagementCount != items[j].Totals.EngagementCount {
			return items[i].Totals.EngagementCount > items[j].Totals.EngagementCount
		}
		if items[i].LastMetricDate != items[j].LastMetricDate {
			return items[i].LastMetricDate > items[j].LastMetricDate
		}
		return items[i].Title < items[j].Title
	})
	return items
}

func ensureCampaignContentRow(rows map[string]*campaignReportContentRow, rowKey string, context campaignReportItemContext, publishJobID string, accountID string, platformID string, externalURL string) *campaignReportContentRow {
	if rows[rowKey] != nil {
		if rows[rowKey].externalURL == "" {
			rows[rowKey].externalURL = externalURL
		}
		if rows[rowKey].platformID == "" {
			rows[rowKey].platformID = platformID
		}
		return rows[rowKey]
	}
	rows[rowKey] = &campaignReportContentRow{
		calendarItemID: context.item.ID,
		contentID:      context.resolvedContentID,
		publishJobID:   publishJobID,
		mediaAccountID: accountID,
		platformID:     platformID,
		title:          context.title,
		status:         string(context.item.Status),
		externalURL:    externalURL,
		acc:            newCampaignReportAccumulator(),
	}
	return rows[rowKey]
}

func addCampaignReportAccountStructure(accs map[string]*campaignReportAccumulator, accountID string, context campaignReportItemContext, publishJobID string) {
	if accountID == "" {
		return
	}
	if accs[accountID] == nil {
		accs[accountID] = newCampaignReportAccumulator()
	}
	accs[accountID].addContext(context, publishJobID, accountID)
}

func addCampaignReportPlatformStructure(accs map[string]*campaignReportAccumulator, platformID string, context campaignReportItemContext, publishJobID string, accountID string) {
	if platformID == "" {
		return
	}
	if accs[platformID] == nil {
		accs[platformID] = newCampaignReportAccumulator()
	}
	accs[platformID].addContext(context, publishJobID, accountID)
}

func buildCampaignTimeWindowTotals(rows map[string]*campaignReportWindowRow) []model.CampaignTimeWindowAttributionTotal {
	items := []model.CampaignTimeWindowAttributionTotal{}
	for _, row := range rows {
		items = append(items, model.CampaignTimeWindowAttributionTotal{
			WindowKey:           row.key,
			WindowLabel:         row.label,
			WindowStart:         row.start,
			WindowEnd:           row.end,
			Granularity:         row.granularity,
			MetricSnapshotCount: row.acc.metricSnapshotCount,
			Totals:              row.acc.metricTotals(),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].WindowStart.Before(items[j].WindowStart)
	})
	return items
}

func buildCampaignReportRecommendations(
	campaign model.Campaign,
	calendarItems []model.CampaignCalendarItem,
	jobs []model.PublishJob,
	publishJobIDs map[string]bool,
	coverage model.CampaignAttributionCoverage,
	scopedAccountsWithoutMetrics []string,
	metricSnapshotCount int,
	scheduledItemCount int,
	publishedItemCount int,
	failedItemCount int,
	now time.Time,
) []model.CampaignRecommendation {
	recommendations := []model.CampaignRecommendation{}
	if len(calendarItems) == 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "planning",
			Severity:     "warning",
			RuleID:       "campaign.calendar_empty",
			Title:        "补齐内容日历",
			Reason:       "当前战役尚未创建日历项，后续无法做选题、发布窗口和账号投放复盘。",
			Evidence:     []string{"calendarItemCount=0", fmt.Sprintf("campaignStatus=%s", campaign.Status)},
			ActionLabel:  "创建战役排期",
			ActionTarget: "plan",
			Metadata:     map[string]any{"calendarItemCount": 0, "campaignStatus": campaign.Status},
		})
	}
	if campaign.ContentQuota > 0 && len(calendarItems) < campaign.ContentQuota {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "quota",
			Severity:     "info",
			RuleID:       "campaign.quota_gap",
			Title:        "增加计划内容量",
			Reason:       "已计划内容少于战役内容配额，建议补充选题或降低配额。",
			Evidence:     []string{fmt.Sprintf("calendarItemCount=%d", len(calendarItems)), fmt.Sprintf("contentQuota=%d", campaign.ContentQuota)},
			ActionLabel:  "补充选题",
			ActionTarget: "plan",
			Metadata: map[string]any{
				"contentQuota":      campaign.ContentQuota,
				"calendarItemCount": len(calendarItems),
			},
		})
	}
	if coverage.PublishedOrSucceededJobCount > 0 && (metricSnapshotCount == 0 || coverage.MetricMissingContentCount > 0 || coverage.MetricMissingPublishJobCount > 0) {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:     "metrics",
			Severity: "warning",
			RuleID:   "campaign.metrics_missing",
			Title:    "补齐已发布内容指标",
			Reason:   "部分已发布或成功的战役内容还没有可归因的内容指标，复盘结论可能不完整。",
			Evidence: []string{
				fmt.Sprintf("publishedOrSucceededJobCount=%d", coverage.PublishedOrSucceededJobCount),
				fmt.Sprintf("metricSnapshotCount=%d", metricSnapshotCount),
				fmt.Sprintf("metricMissingContentCount=%d", coverage.MetricMissingContentCount),
				fmt.Sprintf("metricMissingPublishJobCount=%d", coverage.MetricMissingPublishJobCount),
			},
			ActionLabel:  "检查指标同步",
			ActionTarget: "report",
			Metadata: map[string]any{
				"publishedOrSucceededJobCount": coverage.PublishedOrSucceededJobCount,
				"metricSnapshotCount":          metricSnapshotCount,
				"metricMissingContentCount":    coverage.MetricMissingContentCount,
				"metricMissingPublishJobCount": coverage.MetricMissingPublishJobCount,
			},
		})
	}
	if coverage.StaleMetricAccountCount > 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "metrics",
			Severity:     "warning",
			RuleID:       "campaign.metrics_stale",
			Title:        "更新账号指标快照",
			Reason:       "部分账号最近一次可用指标已经过期，建议复盘前先完成指标回流。",
			Evidence:     []string{fmt.Sprintf("staleMetricAccountCount=%d", coverage.StaleMetricAccountCount), "staleHours=72"},
			ActionLabel:  "检查账号同步状态",
			ActionTarget: "account",
			Metadata:     map[string]any{"staleMetricAccountCount": coverage.StaleMetricAccountCount},
		})
	}
	if len(scopedAccountsWithoutMetrics) > 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "account",
			Severity:     "info",
			RuleID:       "campaign.scope_account_no_metrics",
			Title:        "关注未产生指标的投放账号",
			Reason:       "战役范围内存在没有内容指标的账号，可能是未发布、未同步或归因条件不足。",
			Evidence:     []string{fmt.Sprintf("mediaAccountIds=%s", strings.Join(scopedAccountsWithoutMetrics, ","))},
			ActionLabel:  "核对账号投放",
			ActionTarget: "account",
			Metadata:     map[string]any{"mediaAccountIds": scopedAccountsWithoutMetrics},
		})
	}
	failedJobIDs := failedCampaignPublishJobs(jobs, publishJobIDs)
	if len(failedJobIDs) > 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "publish",
			Severity:     "critical",
			RuleID:       "campaign.publish_failure",
			Title:        "处理发布失败项",
			Reason:       "战役中存在失败的发布任务，可能影响最终覆盖。",
			Evidence:     []string{fmt.Sprintf("failedJobCount=%d", len(failedJobIDs)), fmt.Sprintf("jobIds=%s", strings.Join(failedJobIDs, ",")), fmt.Sprintf("failedItems=%d", failedItemCount), fmt.Sprintf("publishedItems=%d", publishedItemCount)},
			ActionLabel:  "排查发布任务",
			ActionTarget: "publish",
			Metadata:     map[string]any{"failedJobCount": len(failedJobIDs), "publishJobIds": failedJobIDs, "failedItemCount": failedItemCount},
		})
	}
	overdueJobs := overdueCampaignPublishJobs(jobs, publishJobIDs, now)
	if len(overdueJobs) > 0 {
		recommendations = append(recommendations, model.CampaignRecommendation{
			Type:         "publish",
			Severity:     "warning",
			RuleID:       "campaign.publish_overdue",
			Title:        "跟进逾期发布任务",
			Reason:       "存在已过计划时间但仍处于排队、运行、待手动确认或重试中的发布任务。",
			Evidence:     []string{fmt.Sprintf("overdueJobCount=%d", len(overdueJobs)), fmt.Sprintf("jobIds=%s", strings.Join(overdueJobs, ",")), fmt.Sprintf("scheduledItems=%d", scheduledItemCount)},
			ActionLabel:  "查看发布任务",
			ActionTarget: "publish",
			Metadata:     map[string]any{"publishJobIds": overdueJobs},
		})
	}
	return recommendations
}

func failedCampaignPublishJobs(jobs []model.PublishJob, publishJobIDs map[string]bool) []string {
	ids := []string{}
	for _, job := range jobs {
		if publishJobIDs[job.ID] && job.Status == model.PublishJobFailed {
			ids = append(ids, job.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func campaignMissingMetricCounts(contexts []campaignReportItemContext, jobs []model.PublishJob, publishJobIDs map[string]bool, contentRows map[string]*campaignReportContentRow, deduped map[string]campaignMetricAttribution) (int, int) {
	missingContent := 0
	for _, context := range contexts {
		if context.resolvedContentID == "" || context.category != "published" {
			continue
		}
		hasMetric := false
		for _, row := range contentRows {
			if row.calendarItemID == context.item.ID && row.acc.metricSnapshotCount > 0 {
				hasMetric = true
				break
			}
		}
		if !hasMetric {
			missingContent++
		}
	}
	jobHasMetric := map[string]bool{}
	for _, attr := range deduped {
		context := contexts[attr.contextIndex]
		if attr.metric.PublishJobID != "" {
			jobHasMetric[attr.metric.PublishJobID] = true
		} else {
			for _, jobID := range context.publishJobIDs {
				if jobID != "" {
					jobHasMetric[jobID] = true
				}
			}
		}
	}
	missingJobs := 0
	for _, job := range jobs {
		if publishJobIDs[job.ID] && job.Status == model.PublishJobSucceeded && !jobHasMetric[job.ID] {
			missingJobs++
		}
	}
	return missingContent, missingJobs
}

func countSucceededCampaignJobs(jobs []model.PublishJob, publishJobIDs map[string]bool) int {
	count := 0
	for _, job := range jobs {
		if publishJobIDs[job.ID] && job.Status == model.PublishJobSucceeded {
			count++
		}
	}
	return count
}

func campaignScopedPublishJobs(jobs []model.PublishJob, publishJobIDs map[string]bool) []model.PublishJob {
	items := []model.PublishJob{}
	for _, job := range jobs {
		if publishJobIDs[job.ID] {
			items = append(items, job)
		}
	}
	return items
}

func countStaleCampaignAccountTotals(items []model.CampaignAccountAttributionTotal) int {
	count := 0
	for _, item := range items {
		if item.DataFreshness == "stale" {
			count++
		}
	}
	return count
}

func overdueCampaignPublishJobs(jobs []model.PublishJob, publishJobIDs map[string]bool, now time.Time) []string {
	ids := []string{}
	for _, job := range jobs {
		if !publishJobIDs[job.ID] {
			continue
		}
		if job.ScheduledAt.IsZero() || !job.ScheduledAt.Add(24*time.Hour).Before(now) {
			continue
		}
		switch job.Status {
		case model.PublishJobQueued, model.PublishJobRunning, model.PublishJobManual, model.PublishJobRetrying:
			ids = append(ids, job.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func campaignMetricWindowRow(metric model.ContentMetric, from *time.Time, to *time.Time) (string, *campaignReportWindowRow) {
	metricDate := campaignMetricDateTime(metric)
	granularity := "daily"
	if from != nil && to != nil && to.Sub(*from) > 45*24*time.Hour {
		granularity = "weekly"
	}
	start := truncateCampaignReportDate(metricDate)
	if granularity == "weekly" {
		weekday := int(start.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start = start.AddDate(0, 0, -(weekday - 1))
	}
	end := start.AddDate(0, 0, 1)
	label := start.Format("2006-01-02")
	if granularity == "weekly" {
		end = start.AddDate(0, 0, 7)
		label = start.Format("2006-01-02") + " 周"
	}
	key := granularity + ":" + start.Format("2006-01-02")
	return key, &campaignReportWindowRow{
		key:         key,
		label:       label,
		start:       start,
		end:         end,
		granularity: granularity,
		acc:         newCampaignReportAccumulator(),
	}
}

func campaignReportWindow(campaign model.Campaign, calendarItems []model.CampaignCalendarItem, jobs []model.PublishJob, metrics []model.ContentMetric) (*time.Time, *time.Time) {
	from := cloneTimePtr(campaign.StartAt)
	to := cloneTimePtr(campaign.EndAt)
	candidates := []time.Time{}
	for _, item := range calendarItems {
		if item.PublishWindowStartAt != nil {
			candidates = append(candidates, item.PublishWindowStartAt.UTC())
		}
		if item.PublishWindowEndAt != nil {
			candidates = append(candidates, item.PublishWindowEndAt.UTC())
		}
	}
	for _, job := range jobs {
		if !job.ScheduledAt.IsZero() {
			candidates = append(candidates, job.ScheduledAt.UTC())
		}
	}
	for _, metric := range metrics {
		if !metric.CapturedAt.IsZero() {
			candidates = append(candidates, metric.CapturedAt.UTC())
		}
	}
	if from == nil && len(candidates) > 0 {
		minTime := candidates[0]
		for _, candidate := range candidates[1:] {
			if candidate.Before(minTime) {
				minTime = candidate
			}
		}
		from = &minTime
	}
	if to == nil && len(candidates) > 0 {
		maxTime := candidates[0]
		for _, candidate := range candidates[1:] {
			if candidate.After(maxTime) {
				maxTime = candidate
			}
		}
		to = &maxTime
	}
	if from != nil && to != nil && to.Before(*from) {
		normalized := *from
		to = &normalized
	}
	return from, to
}

func campaignMetricInsideWindow(metric model.ContentMetric, from *time.Time, to *time.Time) bool {
	metricTime := truncateCampaignReportDate(campaignMetricDateTime(metric))
	if from != nil && metricTime.Before(truncateCampaignReportDate(*from)) {
		return false
	}
	if to != nil && metricTime.After(truncateCampaignReportDate(*to)) {
		return false
	}
	return true
}

func campaignMetricDateTime(metric model.ContentMetric) time.Time {
	if metric.MetricDate != "" {
		if parsed, err := time.Parse("2006-01-02", metric.MetricDate); err == nil {
			return parsed.UTC()
		}
	}
	if !metric.CapturedAt.IsZero() {
		return metric.CapturedAt.UTC()
	}
	return time.Time{}.UTC()
}

func campaignMetricDateKey(metric model.ContentMetric) string {
	date := campaignMetricDateTime(metric)
	if date.IsZero() {
		return ""
	}
	return truncateCampaignReportDate(date).Format("2006-01-02")
}

func campaignMetricNewer(left model.ContentMetric, right model.ContentMetric) bool {
	if !left.CapturedAt.Equal(right.CapturedAt) {
		return left.CapturedAt.After(right.CapturedAt)
	}
	if !left.CreatedAt.Equal(right.CreatedAt) {
		return left.CreatedAt.After(right.CreatedAt)
	}
	return left.ID > right.ID
}

func campaignAccountDataFreshness(acc *campaignReportAccumulator, now time.Time) string {
	if acc == nil || acc.metricSnapshotCount == 0 || acc.latestCapturedAt == nil {
		return "missing"
	}
	if now.Sub(*acc.latestCapturedAt) > campaignReportMetricStaleAfter {
		return "stale"
	}
	return "fresh"
}

func campaignAccountPlatformID(accountID string, accountByID map[string]model.MediaAccount) string {
	if accountID == "" {
		return ""
	}
	return accountByID[accountID].PlatformID
}

func filterCampaignReportCalendarItems(items []model.CampaignCalendarItem, workspaceID string, campaignID string) []model.CampaignCalendarItem {
	filtered := []model.CampaignCalendarItem{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignReportContents(items []model.Content, workspaceID string) []model.Content {
	filtered := []model.Content{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignReportSchedules(items []model.PublishSchedule, workspaceID string) []model.PublishSchedule {
	filtered := []model.PublishSchedule{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignReportJobs(items []model.PublishJob, workspaceID string) []model.PublishJob {
	filtered := []model.PublishJob{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignReportAccounts(items []model.MediaAccount, workspaceID string) []model.MediaAccount {
	filtered := []model.MediaAccount{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterCampaignReportContentMetrics(items []model.ContentMetric, workspaceID string) []model.ContentMetric {
	filtered := []model.ContentMetric{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func campaignReportFirstString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func campaignReportStringMetadata(metadata map[string]any, key string) string {
	if metadata == nil {
		return ""
	}
	switch value := metadata[key].(type) {
	case string:
		return strings.TrimSpace(value)
	case fmt.Stringer:
		return strings.TrimSpace(value.String())
	default:
		return ""
	}
}

func campaignReportUniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func truncateCampaignReportDate(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

func cloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}

type campaignReportWarningSet struct {
	seen map[string]bool
}

func newCampaignReportWarningSet() *campaignReportWarningSet {
	return &campaignReportWarningSet{seen: map[string]bool{}}
}

func (set *campaignReportWarningSet) add(value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	set.seen[value] = true
}

func (set *campaignReportWarningSet) list() []string {
	values := []string{}
	for value := range set.seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

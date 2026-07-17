package model

import "time"

type MediaAccountPublishWorkload struct {
	Job          PublishJob           `json:"job"`
	Schedule     *PublishSchedule     `json:"schedule,omitempty"`
	Content      *Content             `json:"content,omitempty"`
	Variant      *ContentVariant      `json:"variant,omitempty"`
	LatestResult *PublishResultRecord `json:"latestResult,omitempty"`
	LatestRun    *PublishJobRun       `json:"latestRun,omitempty"`
}

type MediaAccountPublishWorkloadSummary struct {
	Total         int `json:"total"`
	Queued        int `json:"queued"`
	Running       int `json:"running"`
	ManualPending int `json:"manualPending"`
	Failed        int `json:"failed"`
	Succeeded     int `json:"succeeded"`
	Retrying      int `json:"retrying"`
}

type MediaAccountPublishWorkloadPage struct {
	Items      []MediaAccountPublishWorkload      `json:"items"`
	Summary    MediaAccountPublishWorkloadSummary `json:"summary"`
	HasMore    bool                               `json:"hasMore"`
	NextCursor string                             `json:"nextCursor,omitempty"`
}

type MediaAccountPublishWorkloadCursor struct {
	ScheduledAt time.Time `json:"scheduledAt"`
	ID          string    `json:"id"`
}

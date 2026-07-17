package mediasync

import (
	"context"
	"fmt"
	"time"

	"geopress/backend/internal/integration/browseridentity"
	"geopress/backend/internal/integration/browserplatform"
	"geopress/backend/internal/integration/sohu"
	"geopress/backend/internal/integration/toutiao"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/model"
)

type xiaohongshuConnector struct {
	accountCollector xiaohongshu.AccountMetadataCollector
	contentCollector xiaohongshu.ContentMetadataCollector
}

func NewXiaohongshuConnector() Connector {
	return &xiaohongshuConnector{
		accountCollector: xiaohongshu.NewPlaywrightAccountMetadataCollector(),
		contentCollector: xiaohongshu.NewPlaywrightContentMetadataCollector(),
	}
}

func (c *xiaohongshuConnector) PlatformType() string { return xiaohongshu.PlatformType }
func (c *xiaohongshuConnector) Capabilities() Capability {
	return Capability{Profile: true, Metrics: true, ContentMetrics: true}
}
func (c *xiaohongshuConnector) CollectAccount(ctx context.Context, req CollectRequest) (AccountObservation, error) {
	result, err := c.accountCollector.Collect(ctx, xiaohongshu.AccountMetadataCollectRequest{
		WorkspaceID: req.Account.WorkspaceID, AccountID: req.Account.ID, ProfileDir: req.ProfileDir,
		ActionTimeout: req.Timeout, RuntimeBinding: req.RuntimeBinding,
	})
	observation := MapXiaohongshuAccount(req.Account, result, req.ProfileDir, req.Job.RequestedAt)
	return observation, err
}
func (c *xiaohongshuConnector) CollectContent(ctx context.Context, req CollectRequest) (ContentObservation, error) {
	externalID := stringFromAny(req.Job.RequestPayload["externalContentId"])
	externalURL := stringFromAny(req.Job.RequestPayload["externalUrl"])
	title := stringFromAny(req.Job.RequestPayload["title"])
	result, err := c.contentCollector.CollectContent(ctx, xiaohongshu.ContentMetadataCollectRequest{
		WorkspaceID: req.Account.WorkspaceID, AccountID: req.Account.ID, ProfileDir: req.ProfileDir,
		ExternalContentID: externalID, ExternalURL: externalURL, Title: title, ContentID: req.Content.ID,
		PublishJobID: req.PublishJob.ID, ActionTimeout: req.Timeout, RuntimeBinding: req.RuntimeBinding,
	})
	return MapXiaohongshuContent(req.Account, req.Platform, req.Content, req.PublishJob, result, req.Job.RequestedAt), err
}

type toutiaoConnector struct {
	accountCollector toutiao.AccountMetadataCollector
}

func NewToutiaoConnector() Connector {
	return &toutiaoConnector{accountCollector: toutiao.NewPlaywrightAccountMetadataCollector()}
}
func (c *toutiaoConnector) PlatformType() string     { return toutiao.PlatformType }
func (c *toutiaoConnector) Capabilities() Capability { return Capability{Profile: true, Metrics: true} }
func (c *toutiaoConnector) CollectAccount(ctx context.Context, req CollectRequest) (AccountObservation, error) {
	result, err := c.accountCollector.Collect(ctx, toutiao.AccountMetadataCollectRequest{
		WorkspaceID: req.Account.WorkspaceID, AccountID: req.Account.ID, ProfileDir: req.ProfileDir,
		ActionTimeout: req.Timeout, RuntimeBinding: req.RuntimeBinding,
	})
	return MapToutiaoAccount(req.Account, result, req.ProfileDir, req.Job.RequestedAt), err
}
func (c *toutiaoConnector) CollectContent(context.Context, CollectRequest) (ContentObservation, error) {
	return ContentObservation{}, NewError("sync_unsupported", ErrorUnsupported, "toutiao does not support content_metrics sync", nil)
}

type sohuConnector struct{ accountCollector sohu.AccountMetadataCollector }

func NewSohuConnector() Connector {
	return &sohuConnector{accountCollector: sohu.NewPlaywrightAccountMetadataCollector()}
}
func (c *sohuConnector) PlatformType() string     { return sohu.PlatformType }
func (c *sohuConnector) Capabilities() Capability { return Capability{Profile: true} }
func (c *sohuConnector) CollectAccount(ctx context.Context, req CollectRequest) (AccountObservation, error) {
	result, err := c.accountCollector.Collect(ctx, sohu.AccountMetadataCollectRequest{
		WorkspaceID: req.Account.WorkspaceID, AccountID: req.Account.ID, ProfileDir: req.ProfileDir,
		ActionTimeout: req.Timeout, RuntimeBinding: req.RuntimeBinding,
	})
	return MapSohuAccount(req.Account, result, req.ProfileDir, req.Job.RequestedAt), err
}
func (c *sohuConnector) CollectContent(context.Context, CollectRequest) (ContentObservation, error) {
	return ContentObservation{}, NewError("sync_unsupported", ErrorUnsupported, "sohu does not support content_metrics sync", nil)
}

func NewDefaultRegistry() *Registry {
	return NewRegistry(NewXiaohongshuConnector(), NewToutiaoConnector(), NewSohuConnector())
}

func ResolveRuntimeBinding(workspaceID string, account model.MediaAccount) (browseridentity.Binding, error) {
	return browseridentity.FromAccount(workspaceID, account)
}

func ResolveProfileDir(workspaceID, accountID string) string {
	// API worker 始终使用账号隔离的标准 profile；请求 payload 不参与本地路径解析。
	return browserplatform.RuntimeBrowserProfilePath(workspaceID, accountID)
}

func CollectionTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return 90 * time.Second
	}
	return timeout
}

func UnsupportedPlatform(platformType string, syncType SyncType) error {
	return NewError("sync_unsupported", ErrorUnsupported, fmt.Sprintf("%s does not support %s sync", platformType, syncType), nil)
}

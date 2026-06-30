package handler

import (
	"context"
	"errors"
	"strings"
	"time"

	"geopress/backend/internal/domain"
	"geopress/backend/internal/integration/browserplatform"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/model"
)

type mediaAuthStrategyKind string

const (
	mediaAuthStrategyKindQRBrowser       mediaAuthStrategyKind = "qr_browser"
	mediaAuthStrategyKindPhoneSMSBrowser mediaAuthStrategyKind = "phone_sms_browser"
)

const (
	qrBrowserLoginSessionTTL        = 5 * time.Minute
	phoneSMSBrowserLoginSessionTTL  = 12 * time.Minute
	qrBrowserLoginMaxLifetime       = 15 * time.Minute
	phoneSMSBrowserLoginMaxLifetime = 20 * time.Minute
	loginSessionHeartbeatStaleAfter = 30 * time.Second
)

var (
	errUnsupportedBrowserLogin     = errors.New("browser login is not supported by this authorization strategy")
	errUnsupportedInteractiveLogin = errors.New("interactive login is not supported by this authorization strategy")
)

type mediaAuthStrategy interface {
	Kind() mediaAuthStrategyKind
	Method() domain.AuthorizationMethod
	Mode() domain.ConnectorCapabilityMode
	SupportsBrowserLogin() bool
	SupportsInteractiveLogin() bool
	StartBrowserLogin(ctx context.Context, req xiaohongshu.BrowserLoginStartRequest) (xiaohongshu.BrowserLoginStartResult, error)
	CompleteBrowserLogin(ctx context.Context, req xiaohongshu.BrowserLoginCompleteRequest) (xiaohongshu.BrowserLoginCompleteResult, error)
	StartInteractiveLogin(ctx context.Context, req browserplatform.InteractiveLoginStartRequest) (browserplatform.InteractiveLoginState, error)
	InteractiveLoginState(ctx context.Context, sessionID string, profileDir string, stateFile string, commandFile string) (browserplatform.InteractiveLoginState, bool, error)
	InteractiveLoginAction(ctx context.Context, profileDir string, stateFile string, commandFile string, req browserplatform.InteractiveLoginActionRequest) (browserplatform.InteractiveLoginState, bool, error)
}

type interactiveLoginService interface {
	Start(ctx context.Context, req browserplatform.InteractiveLoginStartRequest) (browserplatform.InteractiveLoginState, error)
	State(ctx context.Context, sessionID string, profileDir string, stateFile string, commandFile string) (browserplatform.InteractiveLoginState, bool, error)
	Action(ctx context.Context, profileDir string, stateFile string, commandFile string, req browserplatform.InteractiveLoginActionRequest) (browserplatform.InteractiveLoginState, bool, error)
	LoginURLValue() string
}

type mediaAuthStrategyRegistry struct {
	browserLoginForPlatform     func(platformType string) (xiaohongshu.BrowserLoginService, string)
	interactiveLoginForPlatform func(platformType string) (interactiveLoginService, bool)
}

func (registry mediaAuthStrategyRegistry) Resolve(platform model.MediaPlatform, account model.MediaAccount) (mediaAuthStrategy, bool) {
	if !platform.Enabled || account.LoginMethod == "" {
		return nil, false
	}
	platform.EnsureCapabilities()

	for _, method := range platform.Capabilities.AuthorizationMethods {
		switch method {
		case domain.AuthorizationMethodQRLogin:
			if account.LoginMethod != "qr" || !platformAuthorizationUsesMode(platform, domain.ConnectorCapabilityModeBrowser) {
				continue
			}
			if registry.browserLoginForPlatform == nil {
				continue
			}
			service, loginURL := registry.browserLoginForPlatform(platform.Type)
			if service == nil || strings.TrimSpace(loginURL) == "" {
				continue
			}
			return qrBrowserAuthStrategy{
				service:  service,
				loginURL: loginURL,
			}, true
		case domain.AuthorizationMethodPhoneSMS:
			if account.LoginMethod != "phone" || !platformAuthorizationUsesMode(platform, domain.ConnectorCapabilityModeBrowser) {
				continue
			}
			if registry.interactiveLoginForPlatform == nil {
				continue
			}
			service, ok := registry.interactiveLoginForPlatform(platform.Type)
			if !ok || strings.TrimSpace(service.LoginURLValue()) == "" {
				continue
			}
			return phoneSMSBrowserAuthStrategy{service: service}, true
		}
	}
	return nil, false
}

type qrBrowserAuthStrategy struct {
	service  xiaohongshu.BrowserLoginService
	loginURL string
}

func (strategy qrBrowserAuthStrategy) Kind() mediaAuthStrategyKind {
	return mediaAuthStrategyKindQRBrowser
}

func (strategy qrBrowserAuthStrategy) Method() domain.AuthorizationMethod {
	return domain.AuthorizationMethodQRLogin
}

func (strategy qrBrowserAuthStrategy) Mode() domain.ConnectorCapabilityMode {
	return domain.ConnectorCapabilityModeBrowser
}

func (strategy qrBrowserAuthStrategy) SupportsBrowserLogin() bool {
	return true
}

func (strategy qrBrowserAuthStrategy) SupportsInteractiveLogin() bool {
	return false
}

func (strategy qrBrowserAuthStrategy) StartBrowserLogin(ctx context.Context, req xiaohongshu.BrowserLoginStartRequest) (xiaohongshu.BrowserLoginStartResult, error) {
	req.LoginURL = firstNonEmptyString(req.LoginURL, strategy.loginURL)
	return strategy.service.Start(ctx, req)
}

func (strategy qrBrowserAuthStrategy) CompleteBrowserLogin(ctx context.Context, req xiaohongshu.BrowserLoginCompleteRequest) (xiaohongshu.BrowserLoginCompleteResult, error) {
	req.LoginURL = firstNonEmptyString(req.LoginURL, strategy.loginURL)
	return strategy.service.Complete(ctx, req)
}

func (strategy qrBrowserAuthStrategy) StartInteractiveLogin(context.Context, browserplatform.InteractiveLoginStartRequest) (browserplatform.InteractiveLoginState, error) {
	return browserplatform.InteractiveLoginState{}, errUnsupportedInteractiveLogin
}

func (strategy qrBrowserAuthStrategy) InteractiveLoginState(context.Context, string, string, string, string) (browserplatform.InteractiveLoginState, bool, error) {
	return browserplatform.InteractiveLoginState{}, false, errUnsupportedInteractiveLogin
}

func (strategy qrBrowserAuthStrategy) InteractiveLoginAction(context.Context, string, string, string, browserplatform.InteractiveLoginActionRequest) (browserplatform.InteractiveLoginState, bool, error) {
	return browserplatform.InteractiveLoginState{}, false, errUnsupportedInteractiveLogin
}

type phoneSMSBrowserAuthStrategy struct {
	service interactiveLoginService
}

func (strategy phoneSMSBrowserAuthStrategy) Kind() mediaAuthStrategyKind {
	return mediaAuthStrategyKindPhoneSMSBrowser
}

func (strategy phoneSMSBrowserAuthStrategy) Method() domain.AuthorizationMethod {
	return domain.AuthorizationMethodPhoneSMS
}

func (strategy phoneSMSBrowserAuthStrategy) Mode() domain.ConnectorCapabilityMode {
	return domain.ConnectorCapabilityModeBrowser
}

func (strategy phoneSMSBrowserAuthStrategy) SupportsBrowserLogin() bool {
	return false
}

func (strategy phoneSMSBrowserAuthStrategy) SupportsInteractiveLogin() bool {
	return true
}

func (strategy phoneSMSBrowserAuthStrategy) StartBrowserLogin(context.Context, xiaohongshu.BrowserLoginStartRequest) (xiaohongshu.BrowserLoginStartResult, error) {
	return xiaohongshu.BrowserLoginStartResult{}, errUnsupportedBrowserLogin
}

func (strategy phoneSMSBrowserAuthStrategy) CompleteBrowserLogin(context.Context, xiaohongshu.BrowserLoginCompleteRequest) (xiaohongshu.BrowserLoginCompleteResult, error) {
	return xiaohongshu.BrowserLoginCompleteResult{}, errUnsupportedBrowserLogin
}

func (strategy phoneSMSBrowserAuthStrategy) StartInteractiveLogin(ctx context.Context, req browserplatform.InteractiveLoginStartRequest) (browserplatform.InteractiveLoginState, error) {
	return strategy.service.Start(ctx, req)
}

func (strategy phoneSMSBrowserAuthStrategy) InteractiveLoginState(ctx context.Context, sessionID string, profileDir string, stateFile string, commandFile string) (browserplatform.InteractiveLoginState, bool, error) {
	return strategy.service.State(ctx, sessionID, profileDir, stateFile, commandFile)
}

func (strategy phoneSMSBrowserAuthStrategy) InteractiveLoginAction(ctx context.Context, profileDir string, stateFile string, commandFile string, req browserplatform.InteractiveLoginActionRequest) (browserplatform.InteractiveLoginState, bool, error) {
	return strategy.service.Action(ctx, profileDir, stateFile, commandFile, req)
}

func platformAuthorizationUsesMode(platform model.MediaPlatform, mode domain.ConnectorCapabilityMode) bool {
	for _, capability := range platform.Capabilities.Capabilities {
		if capability.Name == domain.ConnectorCapabilityAuthorization && capability.Enabled && capability.Mode == mode {
			return true
		}
	}
	return false
}

func (h *WorkspaceHandler) mediaAuthStrategyRegistry() mediaAuthStrategyRegistry {
	interactiveFactory := h.interactiveLoginForPlatform
	if interactiveFactory == nil {
		interactiveFactory = h.interactiveLoginServiceForPlatform
	}
	return mediaAuthStrategyRegistry{
		browserLoginForPlatform:     h.browserLoginServiceForPlatform,
		interactiveLoginForPlatform: interactiveFactory,
	}
}

func loginSessionExpiresAt(now time.Time, strategy mediaAuthStrategy) time.Time {
	return now.Add(loginSessionTTLForStrategy(strategy))
}

func loginSessionTTLForStrategy(strategy mediaAuthStrategy) time.Duration {
	if strategy == nil {
		return qrBrowserLoginSessionTTL
	}
	return loginSessionTTLForStrategyKind(strategy.Kind())
}

func loginSessionTTLForStrategyKind(kind mediaAuthStrategyKind) time.Duration {
	switch kind {
	case mediaAuthStrategyKindPhoneSMSBrowser:
		// 手机/SMS watcher 默认约 10 分钟，后端多留 2 分钟缓冲，避免浏览器仍占用 profile 时会话已过期。
		return phoneSMSBrowserLoginSessionTTL
	default:
		return qrBrowserLoginSessionTTL
	}
}

func loginSessionRenewedExpiresAt(now time.Time, session model.MediaAccountLoginSession, strategy mediaAuthStrategy) time.Time {
	expiresAt := now.Add(loginSessionTTLForStrategy(strategy))
	maxExpiresAt := session.CreatedAt.Add(loginSessionMaxLifetimeForStrategy(strategy))
	if !session.CreatedAt.IsZero() && expiresAt.After(maxExpiresAt) {
		return maxExpiresAt
	}
	return expiresAt
}

func loginSessionMaxLifetimeForStrategy(strategy mediaAuthStrategy) time.Duration {
	if strategy == nil {
		return qrBrowserLoginMaxLifetime
	}
	switch strategy.Kind() {
	case mediaAuthStrategyKindPhoneSMSBrowser:
		return phoneSMSBrowserLoginMaxLifetime
	default:
		return qrBrowserLoginMaxLifetime
	}
}

func loginSessionTTLForStoredAccount(account model.MediaAccount) time.Duration {
	if account.CredentialMeta != nil {
		if kind := mediaAuthStrategyKind(strings.TrimSpace(account.CredentialMeta["authorizationStrategy"])); kind != "" {
			return loginSessionTTLForStrategyKind(kind)
		}
	}
	switch strings.TrimSpace(account.LoginMethod) {
	case "phone":
		return phoneSMSBrowserLoginSessionTTL
	default:
		return qrBrowserLoginSessionTTL
	}
}

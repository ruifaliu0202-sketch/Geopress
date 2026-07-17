package domain

type ConnectorCapability string

const (
	ConnectorCapabilityAuthorization          ConnectorCapability = "authorization"
	ConnectorCapabilityProfileSync            ConnectorCapability = "profile_sync"
	ConnectorCapabilityContentPublish         ConnectorCapability = "content_publish"
	ConnectorCapabilityMetricIngestion        ConnectorCapability = "metric_ingestion"
	ConnectorCapabilityCommentIngestion       ConnectorCapability = "comment_ingestion"
	ConnectorCapabilityDirectMessageIngestion ConnectorCapability = "direct_message_ingestion"
	ConnectorCapabilityCommentReply           ConnectorCapability = "comment_reply"
	ConnectorCapabilityDirectMessageReply     ConnectorCapability = "direct_message_reply"
	ConnectorCapabilityManualPublish          ConnectorCapability = "manual_publish"
	ConnectorCapabilityManualMetricInput      ConnectorCapability = "manual_metric_input"
)

var supportedConnectorCapabilities = map[ConnectorCapability]bool{
	ConnectorCapabilityAuthorization:          true,
	ConnectorCapabilityProfileSync:            true,
	ConnectorCapabilityContentPublish:         true,
	ConnectorCapabilityMetricIngestion:        true,
	ConnectorCapabilityCommentIngestion:       true,
	ConnectorCapabilityDirectMessageIngestion: true,
	ConnectorCapabilityCommentReply:           true,
	ConnectorCapabilityDirectMessageReply:     true,
	ConnectorCapabilityManualPublish:          true,
	ConnectorCapabilityManualMetricInput:      true,
}

type ConnectorCapabilityMode string

const (
	ConnectorCapabilityModeDisabled ConnectorCapabilityMode = "disabled"
	ConnectorCapabilityModeManual   ConnectorCapabilityMode = "manual"
	ConnectorCapabilityModeBrowser  ConnectorCapabilityMode = "browser"
	ConnectorCapabilityModeAPI      ConnectorCapabilityMode = "api"
)

var supportedConnectorCapabilityModes = map[ConnectorCapabilityMode]bool{
	ConnectorCapabilityModeDisabled: true,
	ConnectorCapabilityModeManual:   true,
	ConnectorCapabilityModeBrowser:  true,
	ConnectorCapabilityModeAPI:      true,
}

type AuthorizationMethod string

const (
	AuthorizationMethodNone       AuthorizationMethod = "none"
	AuthorizationMethodQRLogin    AuthorizationMethod = "qr_login"
	AuthorizationMethodPhoneSMS   AuthorizationMethod = "phone_sms"
	AuthorizationMethodOAuth      AuthorizationMethod = "oauth"
	AuthorizationMethodAPIToken   AuthorizationMethod = "api_token"
	AuthorizationMethodManualOnly AuthorizationMethod = "manual_only"
)

var supportedAuthorizationMethods = map[AuthorizationMethod]bool{
	AuthorizationMethodNone:       true,
	AuthorizationMethodQRLogin:    true,
	AuthorizationMethodPhoneSMS:   true,
	AuthorizationMethodOAuth:      true,
	AuthorizationMethodAPIToken:   true,
	AuthorizationMethodManualOnly: true,
}

type PublishMode string

const (
	PublishModeDisabled PublishMode = "disabled"
	PublishModeManual   PublishMode = "manual"
	PublishModeBrowser  PublishMode = "browser"
	PublishModeAPI      PublishMode = "api"
)

var supportedPublishModes = map[PublishMode]bool{
	PublishModeDisabled: true,
	PublishModeManual:   true,
	PublishModeBrowser:  true,
	PublishModeAPI:      true,
}

type ConnectorRateLimit struct {
	WindowSeconds int `json:"windowSeconds"`
	MaxRequests   int `json:"maxRequests"`
}

type ConnectorCapabilityContract struct {
	Name           ConnectorCapability     `json:"name"`
	Mode           ConnectorCapabilityMode `json:"mode"`
	Enabled        bool                    `json:"enabled"`
	ManualFallback bool                    `json:"manualFallback"`
	RateLimit      ConnectorRateLimit      `json:"rateLimit,omitempty"`
	Notes          string                  `json:"notes,omitempty"`
}

type ConnectMethod struct {
	ID             string                  `json:"id"`
	Label          string                  `json:"label"`
	Description    string                  `json:"description,omitempty"`
	Type           AuthorizationMethod     `json:"type"`
	Mode           ConnectorCapabilityMode `json:"mode"`
	Recommended    bool                    `json:"recommended,omitempty"`
	RequiredFields []string                `json:"requiredFields"`
	Unlocks        []ConnectorCapability   `json:"unlocks"`
	Notes          string                  `json:"notes,omitempty"`
	RateLimit      ConnectorRateLimit      `json:"rateLimit,omitempty"`
}

type MediaPlatformCapabilities struct {
	AuthorizationMethods []AuthorizationMethod         `json:"authorizationMethods"`
	ConnectMethods       []ConnectMethod               `json:"connectMethods"`
	PublishModes         []PublishMode                 `json:"publishModes"`
	ContentFormats       []string                      `json:"contentFormats"`
	Capabilities         []ConnectorCapabilityContract `json:"capabilities"`
	RateLimits           map[string]ConnectorRateLimit `json:"rateLimits,omitempty"`
}

func (caps MediaPlatformCapabilities) WithDefaults() MediaPlatformCapabilities {
	caps.AuthorizationMethods = uniqueAuthorizationMethods(caps.AuthorizationMethods)
	caps.ConnectMethods = normalizeConnectMethods(caps.ConnectMethods)
	if len(caps.AuthorizationMethods) == 0 && len(caps.ConnectMethods) > 0 {
		caps.AuthorizationMethods = authorizationMethodsFromConnectMethods(caps.ConnectMethods)
	}
	if len(caps.ConnectMethods) == 0 {
		caps.ConnectMethods = defaultConnectMethodsForAuthorization(caps.AuthorizationMethods)
	}
	caps.PublishModes = uniquePublishModes(caps.PublishModes)
	caps.ContentFormats = uniqueStrings(caps.ContentFormats)
	caps.Capabilities = normalizeCapabilityContracts(caps.Capabilities)
	if caps.RateLimits == nil {
		caps.RateLimits = map[string]ConnectorRateLimit{}
	}
	return caps
}

func (caps MediaPlatformCapabilities) IsZero() bool {
	return len(caps.AuthorizationMethods) == 0 &&
		len(caps.ConnectMethods) == 0 &&
		len(caps.PublishModes) == 0 &&
		len(caps.ContentFormats) == 0 &&
		len(caps.Capabilities) == 0 &&
		len(caps.RateLimits) == 0
}

func (caps MediaPlatformCapabilities) HasCapability(name ConnectorCapability) bool {
	for _, item := range caps.Capabilities {
		if item.Name == name && item.Enabled && item.Mode != ConnectorCapabilityModeDisabled {
			return true
		}
	}
	return false
}

func DefaultXiaohongshuCapabilities() MediaPlatformCapabilities {
	caps := MediaPlatformCapabilities{
		AuthorizationMethods: []AuthorizationMethod{AuthorizationMethodQRLogin},
		ConnectMethods: []ConnectMethod{
			{
				ID:             "qr_browser",
				Label:          "扫码登录",
				Description:    "使用平台 App 扫码确认，由 Geopress 托管浏览器登录态。",
				Type:           AuthorizationMethodQRLogin,
				Mode:           ConnectorCapabilityModeBrowser,
				Recommended:    true,
				RequiredFields: []string{},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityAuthorization, ConnectorCapabilityProfileSync, ConnectorCapabilityMetricIngestion, ConnectorCapabilityContentPublish},
				Notes:          "不保存动态平台请求头，失败时保留人工发布确认路径。",
			},
			{
				ID:             "manual_publish",
				Label:          "手动发布",
				Description:    "只创建渠道账号资产，系统生成发布包，由用户复制到平台后台。",
				Type:           AuthorizationMethodManualOnly,
				Mode:           ConnectorCapabilityModeManual,
				RequiredFields: []string{},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityManualPublish},
				Notes:          "适合暂不希望保存浏览器登录态或账号风控较高的场景。",
			},
		},
		PublishModes:   []PublishMode{PublishModeManual, PublishModeBrowser},
		ContentFormats: []string{"article", "image"},
		Capabilities: []ConnectorCapabilityContract{
			{
				Name:           ConnectorCapabilityAuthorization,
				Mode:           ConnectorCapabilityModeBrowser,
				Enabled:        true,
				ManualFallback: true,
				Notes:          "通过服务端托管浏览器完成二维码登录；不保存动态平台请求头。",
			},
			{
				Name:           ConnectorCapabilityProfileSync,
				Mode:           ConnectorCapabilityModeManual,
				Enabled:        false,
				ManualFallback: true,
				Notes:          "通过已登录浏览器采集账号资料。",
			},
			{
				Name:           ConnectorCapabilityContentPublish,
				Mode:           ConnectorCapabilityModeBrowser,
				Enabled:        true,
				ManualFallback: true,
				Notes:          "浏览器发布只走已登录页面能力，失败时保留人工确认路径。",
			},
			{
				Name:           ConnectorCapabilityMetricIngestion,
				Mode:           ConnectorCapabilityModeManual,
				Enabled:        false,
				ManualFallback: true,
				Notes:          "通过已登录浏览器采集账号矩阵指标。",
			},
			{
				Name:           ConnectorCapabilityCommentIngestion,
				Mode:           ConnectorCapabilityModeDisabled,
				Enabled:        false,
				ManualFallback: false,
				Notes:          "评论采集涉及平台权限和合规边界，默认关闭。",
			},
		},
		RateLimits: map[string]ConnectorRateLimit{},
	}
	return EnsureMediaSyncCapabilities("xiaohongshu", caps)
}

// EnsureMediaSyncCapabilities aligns persisted platform contracts with the collectors that are actually shipped.
func EnsureMediaSyncCapabilities(platformType string, caps MediaPlatformCapabilities) MediaPlatformCapabilities {
	targets := map[ConnectorCapability]bool{}
	switch platformType {
	case "xiaohongshu", "toutiao":
		targets[ConnectorCapabilityProfileSync] = true
		targets[ConnectorCapabilityMetricIngestion] = true
	case "sohu":
		targets[ConnectorCapabilityProfileSync] = true
	}
	if len(targets) == 0 {
		return caps.WithDefaults()
	}
	seen := map[ConnectorCapability]bool{}
	for index := range caps.Capabilities {
		item := &caps.Capabilities[index]
		if !targets[item.Name] {
			continue
		}
		item.Enabled = true
		item.Mode = ConnectorCapabilityModeBrowser
		item.ManualFallback = true
		seen[item.Name] = true
	}
	for name := range targets {
		if seen[name] {
			continue
		}
		caps.Capabilities = append(caps.Capabilities, ConnectorCapabilityContract{
			Name: name, Mode: ConnectorCapabilityModeBrowser, Enabled: true, ManualFallback: true,
			Notes: "由已登录浏览器采集账号矩阵数据。",
		})
	}
	for index := range caps.ConnectMethods {
		method := &caps.ConnectMethods[index]
		if method.Mode != ConnectorCapabilityModeBrowser {
			continue
		}
		method.Unlocks = uniqueConnectorCapabilities(append(method.Unlocks, MediaSyncUnlocks(platformType)...))
	}
	return caps.WithDefaults()
}

func MediaSyncUnlocks(platformType string) []ConnectorCapability {
	switch platformType {
	case "xiaohongshu", "toutiao":
		return []ConnectorCapability{ConnectorCapabilityProfileSync, ConnectorCapabilityMetricIngestion}
	case "sohu":
		return []ConnectorCapability{ConnectorCapabilityProfileSync}
	default:
		return []ConnectorCapability{}
	}
}

func LegacyCapabilities(supportsArticle, supportsImage, supportsScheduling bool, credentialFields []string) MediaPlatformCapabilities {
	authorizationMethods := []AuthorizationMethod{AuthorizationMethodManualOnly}
	for _, field := range credentialFields {
		if field == "qrLogin" {
			authorizationMethods = []AuthorizationMethod{AuthorizationMethodQRLogin}
			break
		}
		if field == "phoneNumber" {
			authorizationMethods = []AuthorizationMethod{AuthorizationMethodPhoneSMS}
			break
		}
	}

	contentFormats := make([]string, 0, 2)
	if supportsArticle {
		contentFormats = append(contentFormats, "article")
	}
	if supportsImage {
		contentFormats = append(contentFormats, "image")
	}

	publishModes := []PublishMode{PublishModeManual}
	publishCapabilityMode := ConnectorCapabilityModeManual
	if supportsScheduling {
		publishModes = append(publishModes, PublishModeAPI)
		publishCapabilityMode = ConnectorCapabilityModeAPI
	}

	return MediaPlatformCapabilities{
		AuthorizationMethods: authorizationMethods,
		ConnectMethods:       defaultConnectMethodsForAuthorization(authorizationMethods),
		PublishModes:         publishModes,
		ContentFormats:       contentFormats,
		Capabilities: []ConnectorCapabilityContract{
			{
				Name:           ConnectorCapabilityAuthorization,
				Mode:           connectorModeForAuthorization(authorizationMethods),
				Enabled:        len(authorizationMethods) > 0,
				ManualFallback: true,
			},
			{
				Name:           ConnectorCapabilityContentPublish,
				Mode:           publishCapabilityMode,
				Enabled:        supportsArticle || supportsImage,
				ManualFallback: true,
			},
		},
		RateLimits: map[string]ConnectorRateLimit{},
	}.WithDefaults()
}

func connectorModeForAuthorization(methods []AuthorizationMethod) ConnectorCapabilityMode {
	for _, method := range methods {
		switch method {
		case AuthorizationMethodQRLogin, AuthorizationMethodPhoneSMS:
			return ConnectorCapabilityModeBrowser
		case AuthorizationMethodOAuth, AuthorizationMethodAPIToken:
			return ConnectorCapabilityModeAPI
		}
	}
	return ConnectorCapabilityModeManual
}

func ConnectMethodByID(methods []ConnectMethod, id string) (ConnectMethod, bool) {
	for _, method := range methods {
		if method.ID == id {
			return method, true
		}
	}
	return ConnectMethod{}, false
}

func LoginMethodForConnectMethod(method ConnectMethod) string {
	switch method.Type {
	case AuthorizationMethodQRLogin:
		return "qr"
	case AuthorizationMethodPhoneSMS:
		return "phone"
	case AuthorizationMethodOAuth, AuthorizationMethodAPIToken:
		return "api"
	default:
		return "manual"
	}
}

func LoginMethodForConnectMethodID(id string) string {
	switch id {
	case "qr_browser":
		return "qr"
	case "phone_sms_browser":
		return "phone"
	case "oauth", "api_token":
		return "api"
	default:
		return "manual"
	}
}

func normalizeConnectMethods(items []ConnectMethod) []ConnectMethod {
	if len(items) == 0 {
		return []ConnectMethod{}
	}
	seen := map[string]bool{}
	normalized := make([]ConnectMethod, 0, len(items))
	for _, item := range items {
		if item.ID == "" || seen[item.ID] || !supportedAuthorizationMethods[item.Type] {
			continue
		}
		if !supportedConnectorCapabilityModes[item.Mode] {
			item.Mode = connectorModeForAuthorization([]AuthorizationMethod{item.Type})
		}
		item.RequiredFields = uniqueStrings(item.RequiredFields)
		item.Unlocks = uniqueConnectorCapabilities(item.Unlocks)
		if item.Label == "" {
			item.Label = connectMethodLabel(item.Type, item.Mode)
		}
		seen[item.ID] = true
		normalized = append(normalized, item)
	}
	return normalized
}

func authorizationMethodsFromConnectMethods(items []ConnectMethod) []AuthorizationMethod {
	methods := make([]AuthorizationMethod, 0, len(items))
	for _, item := range items {
		methods = append(methods, item.Type)
	}
	return uniqueAuthorizationMethods(methods)
}

func defaultConnectMethodsForAuthorization(methods []AuthorizationMethod) []ConnectMethod {
	if len(methods) == 0 {
		return []ConnectMethod{}
	}
	result := make([]ConnectMethod, 0, len(methods))
	for _, method := range methods {
		switch method {
		case AuthorizationMethodQRLogin:
			result = append(result, ConnectMethod{
				ID:             "qr_browser",
				Label:          "扫码登录",
				Description:    "使用平台 App 扫码确认，由 Geopress 托管浏览器登录态。",
				Type:           AuthorizationMethodQRLogin,
				Mode:           ConnectorCapabilityModeBrowser,
				Recommended:    len(result) == 0,
				RequiredFields: []string{},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityAuthorization, ConnectorCapabilityContentPublish},
			})
		case AuthorizationMethodPhoneSMS:
			result = append(result, ConnectMethod{
				ID:             "phone_sms_browser",
				Label:          "手机号验证码",
				Description:    "在 Geopress 托管浏览器中提交手机号、图形验证码和短信验证码。",
				Type:           AuthorizationMethodPhoneSMS,
				Mode:           ConnectorCapabilityModeBrowser,
				Recommended:    len(result) == 0,
				RequiredFields: []string{"phoneNumber"},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityAuthorization, ConnectorCapabilityContentPublish},
			})
		case AuthorizationMethodOAuth:
			result = append(result, ConnectMethod{
				ID:             "oauth",
				Label:          "OAuth 授权",
				Description:    "跳转平台官方授权页后回到 Geopress。",
				Type:           AuthorizationMethodOAuth,
				Mode:           ConnectorCapabilityModeAPI,
				Recommended:    len(result) == 0,
				RequiredFields: []string{},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityAuthorization, ConnectorCapabilityContentPublish, ConnectorCapabilityProfileSync},
			})
		case AuthorizationMethodAPIToken:
			result = append(result, ConnectMethod{
				ID:             "api_token",
				Label:          "API Token",
				Description:    "使用平台后台生成的接口令牌连接。",
				Type:           AuthorizationMethodAPIToken,
				Mode:           ConnectorCapabilityModeAPI,
				Recommended:    len(result) == 0,
				RequiredFields: []string{"apiToken"},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityAuthorization, ConnectorCapabilityContentPublish, ConnectorCapabilityProfileSync},
			})
		case AuthorizationMethodManualOnly:
			result = append(result, ConnectMethod{
				ID:             "manual_publish",
				Label:          "手动发布",
				Description:    "只创建渠道账号资产，系统生成发布包，由用户复制到平台后台。",
				Type:           AuthorizationMethodManualOnly,
				Mode:           ConnectorCapabilityModeManual,
				Recommended:    len(result) == 0,
				RequiredFields: []string{},
				Unlocks:        []ConnectorCapability{ConnectorCapabilityManualPublish},
			})
		}
	}
	return normalizeConnectMethods(result)
}

func connectMethodLabel(method AuthorizationMethod, mode ConnectorCapabilityMode) string {
	switch method {
	case AuthorizationMethodQRLogin:
		return "扫码登录"
	case AuthorizationMethodPhoneSMS:
		return "手机号验证码"
	case AuthorizationMethodOAuth:
		return "OAuth 授权"
	case AuthorizationMethodAPIToken:
		return "API Token"
	case AuthorizationMethodManualOnly:
		return "手动发布"
	default:
		if mode == ConnectorCapabilityModeManual {
			return "手动连接"
		}
		return string(method)
	}
}

func normalizeCapabilityContracts(items []ConnectorCapabilityContract) []ConnectorCapabilityContract {
	if len(items) == 0 {
		return []ConnectorCapabilityContract{}
	}
	seen := map[ConnectorCapability]bool{}
	normalized := make([]ConnectorCapabilityContract, 0, len(items))
	for _, item := range items {
		if item.Name == "" || seen[item.Name] || !supportedConnectorCapabilities[item.Name] {
			continue
		}
		if !supportedConnectorCapabilityModes[item.Mode] {
			item.Mode = ""
		}
		if item.Mode == "" {
			if item.Enabled {
				item.Mode = ConnectorCapabilityModeManual
			} else {
				item.Mode = ConnectorCapabilityModeDisabled
			}
		}
		if item.Mode == ConnectorCapabilityModeDisabled {
			item.Enabled = false
		}
		seen[item.Name] = true
		normalized = append(normalized, item)
	}
	return normalized
}

func uniqueAuthorizationMethods(values []AuthorizationMethod) []AuthorizationMethod {
	if len(values) == 0 {
		return []AuthorizationMethod{}
	}
	seen := map[AuthorizationMethod]bool{}
	result := make([]AuthorizationMethod, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] || !supportedAuthorizationMethods[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func uniquePublishModes(values []PublishMode) []PublishMode {
	if len(values) == 0 {
		return []PublishMode{}
	}
	seen := map[PublishMode]bool{}
	result := make([]PublishMode, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] || !supportedPublishModes[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func uniqueConnectorCapabilities(values []ConnectorCapability) []ConnectorCapability {
	if len(values) == 0 {
		return []ConnectorCapability{}
	}
	seen := map[ConnectorCapability]bool{}
	result := make([]ConnectorCapability, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] || !supportedConnectorCapabilities[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

package domain

import "testing"

func TestDefaultXiaohongshuCapabilities(t *testing.T) {
	caps := DefaultXiaohongshuCapabilities()

	if !caps.HasCapability(ConnectorCapabilityAuthorization) {
		t.Fatalf("default xiaohongshu capabilities should include enabled authorization")
	}
	if !caps.HasCapability(ConnectorCapabilityContentPublish) {
		t.Fatalf("default xiaohongshu capabilities should include enabled content publishing")
	}
	if !caps.HasCapability(ConnectorCapabilityProfileSync) || !caps.HasCapability(ConnectorCapabilityMetricIngestion) {
		t.Fatalf("default xiaohongshu capabilities should expose account sync: %#v", caps.Capabilities)
	}
	if caps.HasCapability(ConnectorCapabilityCommentIngestion) {
		t.Fatalf("comment ingestion should remain disabled by default")
	}
	if len(caps.AuthorizationMethods) != 1 || caps.AuthorizationMethods[0] != AuthorizationMethodQRLogin {
		t.Fatalf("authorization methods = %#v, want qr_login", caps.AuthorizationMethods)
	}
	if len(caps.ConnectMethods) == 0 || caps.ConnectMethods[0].ID != "qr_browser" {
		t.Fatalf("connect methods = %#v, want qr_browser first", caps.ConnectMethods)
	}
	for _, method := range caps.ConnectMethods {
		if method.ID == "manual_publish" && (containsConnectorCapability(method.Unlocks, ConnectorCapabilityProfileSync) || containsConnectorCapability(method.Unlocks, ConnectorCapabilityMetricIngestion)) {
			t.Fatalf("manual publish method must not unlock metric ingestion: %#v", method)
		}
	}
}

func TestEnsureMediaSyncCapabilitiesMatchesCollectors(t *testing.T) {
	for _, platformType := range []string{"toutiao", "sohu"} {
		caps := LegacyCapabilities(true, false, false, []string{"qrLogin"})
		caps = EnsureMediaSyncCapabilities(platformType, caps)
		if !caps.HasCapability(ConnectorCapabilityProfileSync) {
			t.Fatalf("%s should expose profile sync: %#v", platformType, caps.Capabilities)
		}
		if platformType == "toutiao" && !caps.HasCapability(ConnectorCapabilityMetricIngestion) {
			t.Fatalf("toutiao should expose metric ingestion: %#v", caps.Capabilities)
		}
		if platformType == "sohu" && caps.HasCapability(ConnectorCapabilityMetricIngestion) {
			t.Fatalf("sohu must not claim numeric metric ingestion: %#v", caps.Capabilities)
		}
		if len(caps.ConnectMethods) == 0 || !containsConnectorCapability(caps.ConnectMethods[0].Unlocks, ConnectorCapabilityProfileSync) {
			t.Fatalf("%s connect method should unlock profile sync: %#v", platformType, caps.ConnectMethods)
		}
	}
	caps := EnsureMediaSyncCapabilities("netease", LegacyCapabilities(true, false, false, []string{"qrLogin"}))
	if caps.HasCapability(ConnectorCapabilityProfileSync) || caps.HasCapability(ConnectorCapabilityMetricIngestion) {
		t.Fatalf("netease should not claim unsupported sync capabilities: %#v", caps.Capabilities)
	}
}

func containsConnectorCapability(items []ConnectorCapability, target ConnectorCapability) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func TestLegacyCapabilitiesFromOldMediaPlatformFields(t *testing.T) {
	caps := LegacyCapabilities(true, false, true, []string{"qrLogin", "ignored"})

	if !caps.HasCapability(ConnectorCapabilityAuthorization) {
		t.Fatalf("legacy capabilities should enable authorization when credentials exist")
	}
	if !caps.HasCapability(ConnectorCapabilityContentPublish) {
		t.Fatalf("legacy capabilities should enable content publishing when article/image is supported")
	}
	if len(caps.PublishModes) != 2 || caps.PublishModes[1] != PublishModeAPI {
		t.Fatalf("publish modes = %#v, want manual and api", caps.PublishModes)
	}
	if len(caps.ConnectMethods) == 0 || caps.ConnectMethods[0].ID != "qr_browser" {
		t.Fatalf("legacy connect methods = %#v, want qr_browser", caps.ConnectMethods)
	}
	if len(caps.ContentFormats) != 1 || caps.ContentFormats[0] != "article" {
		t.Fatalf("content formats = %#v, want article", caps.ContentFormats)
	}
}

func TestCapabilitiesWithDefaultsFiltersUnknownValues(t *testing.T) {
	caps := MediaPlatformCapabilities{
		AuthorizationMethods: []AuthorizationMethod{AuthorizationMethodQRLogin, AuthorizationMethod("unknown"), AuthorizationMethodQRLogin},
		ConnectMethods: []ConnectMethod{
			{ID: "qr_browser", Type: AuthorizationMethodQRLogin, Mode: ConnectorCapabilityModeBrowser},
			{ID: "bad", Type: AuthorizationMethod("unknown"), Mode: ConnectorCapabilityModeBrowser},
			{ID: "qr_browser", Type: AuthorizationMethodQRLogin, Mode: ConnectorCapabilityModeBrowser},
		},
		PublishModes:   []PublishMode{PublishModeManual, PublishMode("unknown"), PublishModeManual},
		ContentFormats: []string{"article", "", "article"},
		Capabilities: []ConnectorCapabilityContract{
			{Name: ConnectorCapabilityAuthorization, Enabled: true},
			{Name: ConnectorCapabilityAuthorization, Enabled: true, Mode: ConnectorCapabilityModeAPI},
			{Name: ConnectorCapability("unknown"), Enabled: true},
		},
	}.WithDefaults()

	if len(caps.AuthorizationMethods) != 1 || caps.AuthorizationMethods[0] != AuthorizationMethodQRLogin {
		t.Fatalf("authorization methods = %#v, want one qr_login", caps.AuthorizationMethods)
	}
	if len(caps.ConnectMethods) != 1 || caps.ConnectMethods[0].ID != "qr_browser" {
		t.Fatalf("connect methods = %#v, want one qr_browser", caps.ConnectMethods)
	}
	if len(caps.PublishModes) != 1 || caps.PublishModes[0] != PublishModeManual {
		t.Fatalf("publish modes = %#v, want one manual", caps.PublishModes)
	}
	if len(caps.ContentFormats) != 1 || caps.ContentFormats[0] != "article" {
		t.Fatalf("content formats = %#v, want one article", caps.ContentFormats)
	}
	if len(caps.Capabilities) != 1 || caps.Capabilities[0].Mode != ConnectorCapabilityModeManual {
		t.Fatalf("capability contracts = %#v, want one manual authorization", caps.Capabilities)
	}
	if caps.RateLimits == nil {
		t.Fatalf("rate limits should default to an empty map")
	}
}

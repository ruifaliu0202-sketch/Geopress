package xiaohongshu

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/model"
)

func TestBrowserLongArticlePublisherPrepare(t *testing.T) {
	prepared, err := NewBrowserLongArticlePublisher().Prepare(context.Background(), publisher.PrepareRequest{
		Platform:        model.MediaPlatform{Name: "小红书", Type: PlatformType},
		PublishFormatID: LongArticleFormatID,
		Content: model.Content{
			Title:    "独立顾问如何搭建内容飞轮",
			Summary:  "用稳定输出和案例沉淀提升获客效率。",
			Body:     "先确定目标读者。\n\n再把案例拆成可复用素材。",
			Keywords: []string{"独立顾问", "内容飞轮"},
		},
	})
	if err != nil {
		t.Fatalf("Prepare returned error: %v", err)
	}
	if prepared.Mode != publisher.ModeBrowserAutomation {
		t.Fatalf("mode = %q, want %q", prepared.Mode, publisher.ModeBrowserAutomation)
	}
	if prepared.PublishFormatID != LongArticleFormatID {
		t.Fatalf("format = %q, want %q", prepared.PublishFormatID, LongArticleFormatID)
	}
	if prepared.PublishMode != "long_article" {
		t.Fatalf("publish mode = %q, want long_article", prepared.PublishMode)
	}
	if prepared.Title == "" || prepared.Body == "" {
		t.Fatalf("expected title/body, got %#v", prepared)
	}
	if len(prepared.Checklist) == 0 {
		t.Fatal("expected checklist")
	}
	var payload LongArticlePlatformPayload
	if err := json.Unmarshal(prepared.PlatformPayload, &payload); err != nil {
		t.Fatalf("decode platform payload: %v", err)
	}
	if payload.NoteTitle == "" || len([]rune(payload.NoteTitle)) > 20 || payload.TemplateIntent != LongArticleTemplateAuto {
		t.Fatalf("unexpected platform payload: %#v", payload)
	}
	if got := strings.Join(payload.Topics, ","); got != "独立顾问,内容飞轮" {
		t.Fatalf("topics = %q", got)
	}
}

func TestBrowserLongArticlePublisherPassesPlatformPayloadToScript(t *testing.T) {
	tempDir := t.TempDir()
	argsFile := filepath.Join(tempDir, "args.txt")
	nodeBin := filepath.Join(tempDir, "fake-node")
	fakeNode := `#!/bin/sh
printf '%s\n' "$@" > "$GEOPRESS_TEST_ARGS_FILE"
printf '%s\n' '{"type":"result","result":{"status":"submitted","message":"ok","rawStatus":{}}}'
`
	if err := os.WriteFile(nodeBin, []byte(fakeNode), 0o755); err != nil {
		t.Fatalf("write fake node: %v", err)
	}
	t.Setenv("GEOPRESS_TEST_ARGS_FILE", argsFile)

	payload := LongArticlePlatformPayload{
		NoteTitle:      "最终标题",
		Caption:        "最终描述",
		Topics:         []string{"增长"},
		TemplateIntent: LongArticleTemplateMinimal,
		Cover:          LongArticleCover{},
		ContentDeclaration: LongArticleContentDeclaration{
			Type: LongArticleDeclarationNone,
		},
		Visibility: LongArticleVisibilityPrivate,
		AllowRemix: boolPointer(false),
		AllowCopy:  boolPointer(true),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	publisherUnderTest := BrowserLongArticlePublisher{
		NodeBin:       nodeBin,
		ScriptPath:    "fake-script.mjs",
		ActionTimeout: 5 * time.Second,
	}
	result, err := publisherUnderTest.Publish(context.Background(), publisher.PublishRequest{
		Workspace: model.Workspace{ID: "wks_test"},
		Account: model.MediaAccount{
			ID: "acc_test",
			CredentialMeta: map[string]string{
				"browserEngine":           "fingerprint_desktop_chromium",
				"browserPersona":          "cn_home_linux_desktop",
				"browserIdentityRevision": "v2",
				"browserEgress":           "datacenter_direct",
			},
		},
		PreparedPost: publisher.PreparedPost{
			PublishFormatID: LongArticleFormatID,
			Title:           "长文标题",
			Body:            "长文正文",
			PlatformPayload: raw,
		},
		ProfileDir: filepath.Join(tempDir, "profile"),
	})
	if err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if result.Status != "submitted" {
		t.Fatalf("status = %q", result.Status)
	}

	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read script args: %v", err)
	}
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	var encodedPayload string
	for index, arg := range args {
		if arg == "--platform-payload-json" && index+1 < len(args) {
			encodedPayload = args[index+1]
			break
		}
	}
	if encodedPayload == "" {
		t.Fatalf("platform payload argument missing: %#v", args)
	}
	var passed LongArticlePlatformPayload
	if err := json.Unmarshal([]byte(encodedPayload), &passed); err != nil {
		t.Fatalf("decode passed payload: %v", err)
	}
	if passed.NoteTitle != payload.NoteTitle || passed.Caption != payload.Caption || passed.Visibility != payload.Visibility {
		t.Fatalf("passed payload = %#v, want %#v", passed, payload)
	}
	assertArgumentPair(t, args, "--workspace-id", "wks_test")
	assertArgumentPair(t, args, "--account-id", "acc_test")
	assertArgumentPair(t, args, "--browser-engine", "fingerprint_desktop_chromium")
	assertArgumentPair(t, args, "--browser-persona", "cn_home_linux_desktop")
	assertArgumentPair(t, args, "--browser-identity-revision", "v2")
	assertArgumentPair(t, args, "--browser-egress", "datacenter_direct")
}

func assertArgumentPair(t *testing.T, args []string, key string, want string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == key {
			if args[index+1] != want {
				t.Fatalf("%s = %q, want %q", key, args[index+1], want)
			}
			return
		}
	}
	t.Fatalf("argument %s missing from %#v", key, args)
}

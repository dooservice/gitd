package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
	"github.com/dooservice/gitd/internal/audit"
	"github.com/dooservice/gitd/internal/config"
	"github.com/dooservice/gitd/internal/publishing"
)

func TestSettingsAreSetThroughTheAPIAndRecorded(t *testing.T) {
	directory := t.TempDir()
	auditLog, err := audit.New(filepath.Join(directory, "audit"), 1<<20, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := publishing.FromFile(config.Publish{Settings: []config.PublishSetting{{Prefix: "https://github.com/file"}}})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := publishing.Open(filepath.Join(directory, "publishing"), fromFile)
	if err != nil {
		t.Fatal(err)
	}
	handlers := &publishingHandlers{server: &Server{AuditLog: auditLog, Publishing: settings}}
	ctx := context.Background()
	set, err := handlers.SetSettings(ctx, connect.NewRequest(&gitdv1.SetSettingsRequest{Settings: &gitdv1.PublishSettings{
		UrlPrefix: "https://github.com/acme/", Preset: "recommended",
	}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Msg.GetSettings(); got.GetUrlPrefix() != "https://github.com/acme" || got.GetPreset() != "recommended" {
		t.Errorf("set = %v", got)
	}
	var refused *connect.Error
	if _, err := handlers.SetSettings(ctx, connect.NewRequest(&gitdv1.SetSettingsRequest{Settings: &gitdv1.PublishSettings{
		UrlPrefix: "https://github.com/file",
	}})); !errors.As(err, &refused) || refused.Code() != connect.CodeFailedPrecondition {
		t.Errorf("setting the file's settings: %v", err)
	}
	if _, err := handlers.SetSettings(ctx, connect.NewRequest(&gitdv1.SetSettingsRequest{Settings: &gitdv1.PublishSettings{
		Preset: "missing",
	}})); !errors.As(err, &refused) || refused.Code() != connect.CodeInvalidArgument {
		t.Errorf("settings taking a missing preset: %v", err)
	}
	recorded, err := os.ReadFile(filepath.Join(directory, "audit", "publishes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(recorded)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `"action":"ACTION_SETTINGS_SET"`) ||
		!strings.Contains(lines[0], `"urlPrefix":"https://github.com/acme"`) {
		t.Errorf("audit = %q", recorded)
	}
}

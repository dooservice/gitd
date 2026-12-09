package strategy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDetectionClonesTemplatesWhereItCanAndCopiesWithTheReasonOtherwise(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	maker, reason := Detect("", state, []string{root})
	switch err := probeReflink(state, []string{root}); {
	case err == nil && (maker == nil || maker.Name() != Reflink):
		t.Errorf("Detect = %v, %q; want templates cloned", maker, reason)
	case err != nil && (maker != nil || !strings.Contains(reason, "cannot be cloned")):
		t.Errorf("Detect = %v, %q; want copy, with why", maker, reason)
	}
	if maker, reason := Detect(Copy, state, []string{root}); maker != nil || reason != "configured" {
		t.Errorf("Detect(copy) = %v, %q", maker, reason)
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Errorf("the probes left %v in %s", entries, state)
	}
}

func TestAReflinkCopyKeepsContentAndModificationTimeOrSaysItCannot(t *testing.T) {
	root := t.TempDir()
	template, dest := filepath.Join(root, "template"), filepath.Join(root, "agent-1")
	if err := os.MkdirAll(filepath.Join(template, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(template, "src", "main.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src/main.go", filepath.Join(template, "link")); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}

	err := ReflinkMaker{}.Make(context.Background(), template, dest)
	if errors.Is(err, ErrUnsupported) {
		if _, statErr := os.Stat(dest); statErr == nil {
			t.Error("an unsupported clone left its directory")
		}
		t.Skipf("this filesystem cannot reflink: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dest, "src", "main.go"))
	if err != nil || !info.ModTime().Equal(old) {
		t.Errorf("modification time = %v, %v; want %v", info.ModTime(), err, old)
	}
	if link, err := os.Readlink(filepath.Join(dest, "link")); err != nil || link != "src/main.go" {
		t.Errorf("link = %q, %v", link, err)
	}
}

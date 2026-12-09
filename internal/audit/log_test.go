package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
)

// clock is a time that moves only when a test moves it.
type clock struct{ now time.Time }

func (moving *clock) read() time.Time { return moving.now }

func newLog(t *testing.T, rotateBytes int64, keep time.Duration) (*Log, *clock) {
	t.Helper()
	auditLog, err := New(t.TempDir(), rotateBytes, keep)
	if err != nil {
		t.Fatal(err)
	}
	moving := &clock{now: time.Date(2026, 10, 17, 9, 0, 0, 0, time.UTC)}
	auditLog.now = moving.read
	return auditLog, moving
}

func published(url, branch string) *Entry {
	return &Entry{
		Workspace:  "/var/lib/gitd/workspaces/agent-1",
		URL:        url,
		Branch:     branch,
		Repository: &gitdv1.PublishedRepository{Url: url, Commit: "abc123", Subjects: []string{"Fix the login"}},
	}
}

// written is an entry as it was written.
type written struct {
	Time       time.Time `json:"time"`
	URL        string    `json:"url"`
	Branch     string    `json:"branch"`
	Repository struct {
		Commit string `json:"commit"`
	} `json:"repository"`
}

// readBack is every entry of the log, oldest first, across rotations; a line that is not
// one is skipped.
func readBack(t *testing.T, auditLog *Log) []written {
	t.Helper()
	rotated, err := auditLog.rotated()
	if err != nil {
		t.Fatal(err)
	}
	var entries []written
	for _, path := range append(rotated, auditLog.current()) {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		lines := bufio.NewScanner(file)
		for lines.Scan() {
			var entry written
			if json.Unmarshal(lines.Bytes(), &entry) == nil {
				entries = append(entries, entry)
			}
		}
		_ = file.Close()
	}
	return entries
}

func TestEveryEntryIsWrittenStampedInOrder(t *testing.T) {
	auditLog, moving := newLog(t, 1<<20, time.Hour)
	for _, branch := range []string{"agents/one", "agents/two", "agents/three"} {
		if err := auditLog.Record(published("https://github.com/acme/web", branch)); err != nil {
			t.Fatal(err)
		}
		moving.now = moving.now.Add(time.Minute)
	}
	entries := readBack(t, auditLog)
	if len(entries) != 3 || entries[0].Branch != "agents/one" || entries[2].Branch != "agents/three" {
		t.Fatalf("read %v, want the three in order", entries)
	}
	if got := entries[0].Time; !got.Equal(time.Date(2026, 10, 17, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("the first entry is stamped %v", got)
	}
	if entries[0].URL != "https://github.com/acme/web" || entries[0].Repository.Commit != "abc123" {
		t.Fatalf("the first entry is %+v", entries[0])
	}
}

func TestTheFileIsRotatedAtItsSizeAndNothingIsLost(t *testing.T) {
	auditLog, moving := newLog(t, 300, 24*time.Hour)
	for index := range 6 {
		entry := published("https://github.com/acme/web", "agents/x")
		entry.Branch = "agents/" + string(rune('a'+index))
		if err := auditLog.Record(entry); err != nil {
			t.Fatal(err)
		}
		moving.now = moving.now.Add(time.Second)
	}
	rotated, _ := auditLog.rotated()
	if len(rotated) == 0 {
		t.Fatal("nothing was rotated")
	}
	for _, path := range append(rotated, auditLog.current()) {
		if info, _ := os.Stat(path); info.Size() > 300 {
			t.Fatalf("%s is %d bytes, past the rotation size", filepath.Base(path), info.Size())
		}
	}
	entries := readBack(t, auditLog)
	if len(entries) != 6 || entries[0].Branch != "agents/a" || entries[5].Branch != "agents/f" {
		t.Fatalf("read %d entries across rotations", len(entries))
	}
}

func TestRotatedFilesOlderThanKeepAreDeleted(t *testing.T) {
	auditLog, moving := newLog(t, 1, time.Hour)
	old := filepath.Join(auditLog.directory, rotatedPrefix+"20260101T000000.000000000Z"+rotatedSuffix)
	if err := os.WriteFile(old, []byte("{}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old, moving.now.Add(-2*time.Hour), moving.now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := auditLog.Record(published("https://github.com/acme/web", "agents/x")); err != nil {
			t.Fatal(err)
		}
		moving.now = moving.now.Add(time.Second)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("a rotated file older than keep is still there")
	}
}

func TestAHalfWrittenLineStaysOnItsOwnAndTheNextEntryIsKept(t *testing.T) {
	auditLog, _ := newLog(t, 1<<20, time.Hour)
	if err := auditLog.Record(published("https://github.com/acme/web", "agents/x")); err != nil {
		t.Fatal(err)
	}
	file, _ := os.OpenFile(auditLog.current(), os.O_APPEND|os.O_WRONLY, 0)
	_, _ = file.WriteString(`{"workspace":"/torn`)
	_ = file.Close()
	if err := auditLog.Record(published("https://github.com/acme/web", "agents/y")); err != nil {
		t.Fatal(err)
	}
	if entries := readBack(t, auditLog); len(entries) != 2 || entries[1].Branch != "agents/y" {
		t.Fatalf("read %v, want the two whole ones", entries)
	}
}

func TestAnEntryKeepsTheTimeItCameWith(t *testing.T) {
	auditLog, _ := newLog(t, 1<<20, time.Hour)
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	entry := published("https://github.com/acme/web", "agents/x")
	entry.Time = when
	if err := auditLog.Record(entry); err != nil {
		t.Fatal(err)
	}
	if entries := readBack(t, auditLog); !entries[0].Time.Equal(when) {
		t.Fatalf("time %v, want %v", entries[0].Time, when)
	}
}

package audit

import (
	"bytes"
	"encoding/json"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
)

// Entry is one publish, done or refused: when, the workspace's path as the caller gave it,
// its repository (empty when the workspace could not be opened) and the branch; what was
// pushed, or Refusal, why it was not; who asked for the work and where it came from, as the
// publish said; and the pull requests opened, or why they could not be. An entry of a
// Change to the publishing settings has none of those.
type Entry struct {
	Time                  time.Time
	Workspace             string
	URL                   string
	Branch                string
	Repository            *gitdv1.PublishedRepository
	Submodules            []*gitdv1.PublishedRepository
	Refusal               *gitdv1.GitFailure
	RequestedBy           string
	PullRequest           *gitdv1.OpenedPullRequest
	PullRequestFailure    *gitdv1.GitFailure
	Provenance            *gitdv1.Provenance
	SubmodulePullRequests []*gitdv1.SubmodulePullRequest
	Change                *Change
}

// SettingsSet is the action of a Change that set the publishing settings of a prefix.
const SettingsSet = "ACTION_SETTINGS_SET"

// Change is a change to the publishing settings: what was done, to what, and the prefix it
// applies to.
type Change struct {
	Action    string `json:"action"`
	Subject   string `json:"subject,omitempty"`
	URLPrefix string `json:"urlPrefix,omitempty"`
}

// line is the entry as one line of JSON, each field named and written as the contract writes
// its messages, and the empty ones left out.
func (entry *Entry) line() ([]byte, error) {
	var line bytes.Buffer
	var failed error
	write := func(name string, value []byte, err error) {
		if err != nil {
			failed = err
			return
		}
		if line.Len() > 0 {
			line.WriteByte(',')
		}
		quoted, _ := json.Marshal(name)
		line.Write(quoted)
		line.WriteByte(':')
		line.Write(value)
	}
	text := func(name, value string) {
		if value != "" {
			quoted, err := json.Marshal(value)
			write(name, quoted, err)
		}
	}
	message := func(name string, value proto.Message) {
		if value != nil && value.ProtoReflect().IsValid() {
			written, err := protojson.Marshal(value)
			write(name, written, err)
		}
	}
	messages := func(name string, values []proto.Message) {
		if len(values) == 0 {
			return
		}
		list := []byte{'['}
		for index, value := range values {
			written, err := protojson.Marshal(value)
			if err != nil {
				write(name, nil, err)
				return
			}
			if index > 0 {
				list = append(list, ',')
			}
			list = append(list, written...)
		}
		write(name, append(list, ']'), nil)
	}
	message("time", timestamppb.New(entry.Time))
	text("workspace", entry.Workspace)
	text("url", entry.URL)
	text("branch", entry.Branch)
	message("repository", entry.Repository)
	messages("submodules", listOf(entry.Submodules))
	message("refusal", entry.Refusal)
	text("requestedBy", entry.RequestedBy)
	message("pullRequest", entry.PullRequest)
	message("pullRequestFailure", entry.PullRequestFailure)
	if entry.Change != nil {
		written, err := json.Marshal(entry.Change)
		write("change", written, err)
	}
	message("provenance", entry.Provenance)
	messages("submodulePullRequests", listOf(entry.SubmodulePullRequests))
	if failed != nil {
		return nil, failed
	}
	return append(append([]byte{'{'}, line.Bytes()...), '}'), nil
}

// listOf is a list of messages of one kind as messages of any.
func listOf[Message proto.Message](values []Message) []proto.Message {
	listed := make([]proto.Message, len(values))
	for index, value := range values {
		listed[index] = value
	}
	return listed
}

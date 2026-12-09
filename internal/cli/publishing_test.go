package cli

import (
	"bytes"
	"testing"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
)

func TestSettingsReadAsTheirRules(t *testing.T) {
	var out bytes.Buffer
	fifty := int32(50)
	settingsLines(&out, &gitdv1.PublishSettings{
		UrlPrefix: "https://github.com/acme", Preset: "recommended", ProtectedPaths: []string{"deploy/**"},
		MaxChangedFiles: &fifty, BranchPrefix: "agents/",
		PullRequests: &gitdv1.PullRequestSettings{Open: gitdv1.PullRequestSettings_OPEN_WHEN_ASKED, Draft: true,
			Labels: []string{"agent"}, RequestReviewFromRequester: true},
	})
	settingsLines(&out, &gitdv1.PublishSettings{BranchPrefix: "agents/", FromFile: true})
	want := "https://github.com/acme\n  preset: recommended\n  protected: deploy/**\n  at most 50 files\n  branches: agents/…\n" +
		"  pull requests: when asked, drafts, labelled agent, the requester asked to review\n" +
		"every repository  (gitd.toml)\n  branches: agents/…\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestPullRequestsReadAsUpdatedOrNotAndPerSubmodule(t *testing.T) {
	var out bytes.Buffer
	pullRequestLine(&out, &gitdv1.OpenedPullRequest{Url: "https://github.com/acme/web/pull/7", Number: 7, Updated: true}, nil)
	submodulePullRequestLines(&out, []*gitdv1.SubmodulePullRequest{
		{Path: "libs/auth", PullRequest: &gitdv1.OpenedPullRequest{Url: "https://github.com/acme/auth/pull/3", Number: 3}},
		{Path: "tools", Failure: &gitdv1.GitFailure{Reason: gitdv1.GitFailure_REASON_UNSUPPORTED, GitSaid: "not GitHub"}},
	})
	want := "  pull request #7, updated: https://github.com/acme/web/pull/7\n" +
		"  libs/auth: pull request #3: https://github.com/acme/auth/pull/3\n" +
		"  tools: no pull request, UNSUPPORTED: not GitHub\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

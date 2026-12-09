package client_test

import (
	"context"
	"fmt"
	"os"

	"github.com/dooservice/gitd/client"
	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
)

// An agent's round trip: a workspace, the agent's work in it with plain git, its commits
// published as a branch, and the workspace removed. Every call that reaches the repository
// brings the credential; gitd keeps none.
func Example() {
	ctx := context.Background()
	gitd := client.New("")
	path := "/var/lib/gitd/workspaces/agent-1"
	credentials := []*gitdv1.Credential{{
		UrlPrefix: "https://github.com/acme", Secret: &gitdv1.Credential_HttpsToken{HttpsToken: os.Getenv("GITHUB_TOKEN")},
	}}
	workspace, err := gitd.Prepare(ctx, &gitdv1.PrepareRequest{
		Url: "https://github.com/acme/web", Path: path, Credentials: credentials,
	}, nil)
	if reason, said := client.Reason(err); reason != "" {
		fmt.Println("refused:", reason, said)
		return
	}
	fmt.Println(path, workspace.GetCommit(), workspace.GetStrategy())

	published, err := gitd.Publish(ctx, &gitdv1.PublishRequest{Path: path, Branch: "agents/fix-login", Credentials: credentials})
	if err != nil {
		panic(err)
	}
	fmt.Println(published.GetBranch())
	_ = gitd.Remove(ctx, path)
}

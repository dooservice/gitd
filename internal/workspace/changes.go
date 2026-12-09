package workspace

import (
	"context"
	"os"
	"slices"

	"github.com/dooservice/gitd/internal/git"
	"github.com/dooservice/gitd/internal/repo"
)

// changeSet is what was changed in a workspace: against which commit, and each file
// changed, as compared with that commit.
type changeSet struct {
	path       string
	repository repo.Repo
	base       string
	files      []changed
}

// changeSet reads what was changed in the workspace at path since gitd last put it on a
// commit, committed or not: git lists the candidates in the workspace, after the same
// checks of its .git as every other call that runs git there.
func (workspaces *Workspaces) changeSet(ctx context.Context, requested string, includeIgnored bool) (changeSet, error) {
	path, err := workspaces.allowed(requested)
	if err != nil {
		return changeSet{}, err
	}
	release, err := workspaces.hold(ctx, path)
	if err != nil {
		return changeSet{}, err
	}
	defer release()
	held, err := workspaces.madeFor(ctx, path)
	if err != nil {
		return changeSet{}, err
	}
	if held == nil {
		return changeSet{}, git.Fail(git.PathRefused, "%s is not a workspace gitd made", path)
	}
	set := changeSet{path: path, repository: *held}
	root, err := os.OpenRoot(path)
	if err != nil {
		return changeSet{}, err
	}
	defer root.Close()
	candidates, base, err := workspaces.gitCandidates(ctx, set.repository, path, includeIgnored)
	if err != nil {
		return changeSet{}, err
	}
	set.base = base
	set.files, err = workspaces.compare(ctx, set.repository, set.base, slices.Compact(sortedCopy(candidates)), root)
	return set, err
}

func sortedCopy(paths []string) []string {
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	return sorted
}

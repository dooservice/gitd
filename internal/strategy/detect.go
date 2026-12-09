package strategy

import (
	"fmt"
	"os"
	"path/filepath"
)

// Detect picks how workspaces are made on this machine, from what is wanted — Reflink or
// Copy by name, or "" for the best there is — and says why. A nil Maker is Copy: the
// workspace package writes the files, as it always has. Nothing fails here: a strategy that
// cannot run falls back to copy, with the reason.
//
// state is where templates live, and roots are where workspaces are made: templates are
// cloned only when a probe clones a file under state and every root is on its filesystem.
func Detect(want Name, state string, roots []string) (Maker, string) {
	if want == Copy {
		return nil, "configured"
	}
	err := probeReflink(state, roots)
	switch {
	case want == Reflink && err != nil:
		return nil, "reflink cannot run here: " + err.Error()
	case want == Reflink:
		return ReflinkMaker{}, "configured"
	case err != nil:
		return nil, "templates cannot be cloned here: " + err.Error()
	}
	return ReflinkMaker{}, "templates are cloned here"
}

// probeReflink clones a file under state, and wants every root on state's filesystem:
// blocks are shared only within one.
func probeReflink(state string, roots []string) error {
	probe, err := os.MkdirTemp(state, "reflink-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(probe)
	source := filepath.Join(probe, "source")
	if err := os.WriteFile(source, []byte("blocks"), 0o644); err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if err := clone(source, filepath.Join(probe, "clone"), info); err != nil {
		return err
	}
	for _, root := range roots {
		if !sameFilesystem(state, root) {
			return fmt.Errorf("%s is not on %s's filesystem", root, state)
		}
	}
	return nil
}

func sameFilesystem(one, other string) bool {
	first, ok := deviceOf(one)
	if !ok {
		return false
	}
	second, ok := deviceOf(other)
	return ok && first == second
}

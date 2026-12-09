package workspace

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// largestCopied is the largest file copied aside whole; a larger one is copied as one byte
// that makes it binary.
const largestCopied = 16 << 20

// aside is a private directory where the changed files are copied — the base commit's
// under a/, the workspace's under b/ — for git to compare with --no-index: git never reads
// in the workspace itself, and a link there is copied as what it points at, never followed.
type aside struct {
	directory string
}

// copyAside copies the given files of a change set aside.
func (workspaces *Workspaces) copyAside(ctx context.Context, set changeSet, files []changed) (*aside, error) {
	copied, err := newAside()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(set.path)
	if err != nil {
		copied.remove()
		return nil, err
	}
	defer root.Close()
	for _, file := range files {
		if file.baseObject != "" {
			content, err := workspaces.pools.Blob(ctx, set.repository, file.baseObject)
			if err != nil {
				copied.remove()
				return nil, err
			}
			if err := copied.write("a", file.path, strings.NewReader(content)); err != nil {
				copied.remove()
				return nil, err
			}
		}
		if !file.deleted {
			if err := copied.fromWorkspace(root, "b", file.path); err != nil {
				copied.remove()
				return nil, err
			}
		}
	}
	return copied, nil
}

// newAside makes a private directory to copy files aside into, with both sides: git
// compares nothing, and says so as it says a difference, when one is missing — as when
// every change adds a file.
func newAside() (*aside, error) {
	directory, err := os.MkdirTemp("", "gitd-changes-*")
	if err != nil {
		return nil, err
	}
	for _, side := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(directory, side), 0o700); err != nil {
			_ = os.RemoveAll(directory)
			return nil, err
		}
	}
	return &aside{directory: directory}, nil
}

// fromWorkspace copies a workspace's file under side (a/ or b/): a link as the path it
// names, a file too large to count as one byte that makes it binary.
func (copied *aside) fromWorkspace(root *os.Root, side, path string) error {
	native := filepath.FromSlash(path)
	info, err := root.Lstat(native)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := root.Readlink(native)
		if err != nil {
			return err
		}
		return copied.write(side, path, strings.NewReader(target))
	}
	if info.Size() > largestCopied {
		return copied.write(side, path, strings.NewReader("\x00"))
	}
	file, err := root.Open(native)
	if err != nil {
		return err
	}
	defer file.Close()
	return copied.write(side, path, file)
}

func (copied *aside) write(side, path string, content io.Reader) error {
	target := filepath.Join(copied.directory, side, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, content); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// side is a file's path in a/ or b/, or /dev/null when that side has none.
func (copied *aside) side(side, path string) string {
	if _, err := os.Lstat(filepath.Join(copied.directory, side, filepath.FromSlash(path))); err != nil {
		return "/dev/null"
	}
	return side + "/" + path
}

func (copied *aside) remove() {
	_ = os.RemoveAll(copied.directory)
}

// Package config reads gitd's configuration, a TOML file whose every key has a default.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/dooservice/gitd/internal/repo"
)

// Config is how one gitd runs: the Unix socket it answers on, the State directory that
// holds its pools, lock files and host keys, the Roots that are the only directories a
// workspace may be made in, the Git binary it runs, where Metrics are served, if
// anywhere, and the KnownHosts files whose SSH host keys are trusted besides the ones
// built in (GitHub, GitLab, Bitbucket and Codeberg): a self-hosted GitLab, Gitea or
// Forgejo goes there; and the Hosts reached on other ports, or over SSH as another user,
// than the usual ones: `[hosts."git.example.com"] https_port = 3000, ssh_port = 2222`. A
// host whose SSH is on another port has its key in a known_hosts file as
// `[git.example.com]:2222 ssh-ed25519 …`.
type Config struct {
	Socket       string       `toml:"socket"`
	State        string       `toml:"state"`
	Roots        []string     `toml:"roots"`
	Git          string       `toml:"git"`
	Metrics      string       `toml:"metrics"`
	KnownHosts   []string     `toml:"known_hosts"`
	Hosts        repo.Hosts   `toml:"hosts"`
	Workspaces   Workspaces   `toml:"workspaces"`
	Publish      Publish      `toml:"publish"`
	Audit        Audit        `toml:"audit"`
	Limits       Limits       `toml:"limits"`
	Housekeeping Housekeeping `toml:"housekeeping"`
}

// Workspaces is how new workspaces are made. Strategy "" (or "auto") lets gitd pick: the
// template cloned block by block where the filesystem can, else every file written;
// "reflink" and "copy" ask for one.
type Workspaces struct {
	Strategy string `toml:"strategy"`
}

// Publish is the rules of publishing. BranchPrefix, when set, is what every published
// branch must start with, e.g. "agents/": with publishing already limited to new branches
// and never forced, it keeps agents off every branch people use. Settings are the rules of
// the repositories under a prefix, and Presets the named sets of rules settings take; those
// of the file are never changed through the API.
type Publish struct {
	BranchPrefix string           `toml:"branch_prefix"`
	Presets      []PublishPreset  `toml:"presets"`
	Settings     []PublishSetting `toml:"settings"`
}

// PublishPreset is a named set of rules: paths a publish may not change, paths it may not
// delete, and at most how many files it may change. One named "recommended" replaces gitd's.
type PublishPreset struct {
	Name            string   `toml:"name"`
	ProtectedPaths  []string `toml:"protected_paths"`
	KeptPaths       []string `toml:"kept_paths"`
	MaxChangedFiles *int32   `toml:"max_changed_files"`
}

// PublishSetting is the rules of publishing for the repositories under Prefix (empty for
// every one): the Preset it takes, by name, paths a publish may not change and paths it may
// not delete, as git's glob pathspecs, paths its own rules leave free, at most how many
// files it may change, the branch prefix, and how pull requests are opened.
type PublishSetting struct {
	Prefix          string       `toml:"prefix"`
	Preset          string       `toml:"preset"`
	ProtectedPaths  []string     `toml:"protected_paths"`
	KeptPaths       []string     `toml:"kept_paths"`
	AllowedPaths    []string     `toml:"allowed_paths"`
	MaxChangedFiles *int32       `toml:"max_changed_files"`
	BranchPrefix    string       `toml:"branch_prefix"`
	PullRequests    PullRequests `toml:"pull_requests"`
}

// PullRequests is how publishes open pull requests: Open is "when_asked" or "always", and
// RequestReviewFromRequester asks the person a publish names to review it.
type PullRequests struct {
	Open                       string   `toml:"open"`
	Draft                      bool     `toml:"draft"`
	Labels                     []string `toml:"labels"`
	RequestReviewFromRequester bool     `toml:"request_review_from_requester"`
}

// Audit is how the audit log, every publish done or refused, is kept under the state
// directory: its file is rotated when it reaches RotateBytes, and a rotated file is deleted
// once older than Keep.
type Audit struct {
	RotateBytes int64         `toml:"rotate_bytes"`
	Keep        time.Duration `toml:"keep"`
}

// Limits bound how much gitd does at once and for how long: fetches and writes running,
// operations queued behind them and for how long, and how long one call may take.
type Limits struct {
	Fetches   int           `toml:"fetches"`
	Writes    int           `toml:"writes"`
	Queued    int           `toml:"queued"`
	QueueWait time.Duration `toml:"queue_wait"`
	Operation time.Duration `toml:"operation"`
}

// Housekeeping is how often the pools are maintained, how long a pool no workspace
// borrows from is kept, how old a git `.lock` must be to be taken as left behind, and how
// many directories below a root the deepest workspace sits, which is how far down a
// start-up looks for what a crash left half built.
type Housekeeping struct {
	Every       time.Duration `toml:"every"`
	RetireAfter time.Duration `toml:"retire_after"`
	StaleLock   time.Duration `toml:"stale_lock"`
	SweepDepth  int           `toml:"sweep_depth"`
	// TemplateGrace is how long a template no workspace uses is kept, in case one is made
	// from it again soon.
	TemplateGrace time.Duration `toml:"template_grace"`
}

// Default is the configuration every key falls back to.
func Default() Config {
	return Config{
		Socket: DefaultSocket,
		State:  DefaultState,
		Roots:  []string{filepath.Join(DefaultState, "workspaces")},
		Git:    "git",
		Audit: Audit{
			RotateBytes: 16 << 20,
			Keep:        365 * 24 * time.Hour,
		},
		Limits: Limits{
			Fetches:   4,
			Writes:    8,
			Queued:    32,
			QueueWait: 5 * time.Minute,
			Operation: 30 * time.Minute,
		},
		Housekeeping: Housekeeping{
			Every:         6 * time.Hour,
			RetireAfter:   30 * 24 * time.Hour,
			StaleLock:     time.Hour,
			SweepDepth:    4,
			TemplateGrace: time.Hour,
		},
	}
}

// Load reads the file at path over the defaults. A file that is not there is the defaults.
func Load(path string) (Config, error) {
	settings := Default()
	if _, err := toml.DecodeFile(path, &settings); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return settings, err
	}
	return settings, settings.normalize()
}

// branchPrefix is what a branch prefix may be: the start of a branch name git accepts, in
// letters, digits and . _ - /, never starting with one that reads as an option or a path.
var branchPrefix = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]*$`)

// name is what a host or an SSH user may be: nothing that reads as an option, or as part
// of an address or of a shell word.
var name = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// normalize lowercases the hosts, as repositories name them, and refuses one that is not a
// host name, is written twice, or has a port or user it could not be reached with.
func (settings *Config) normalize() error {
	hosts := make(repo.Hosts, len(settings.Hosts))
	for written, host := range settings.Hosts {
		lowered := strings.ToLower(written)
		if !name.MatchString(lowered) {
			return fmt.Errorf("hosts: %q is not a host name", written)
		}
		if _, twice := hosts[lowered]; twice {
			return fmt.Errorf("hosts: %q is written twice", lowered)
		}
		for _, port := range []int{host.HTTPSPort, host.SSHPort} {
			if port < 0 || port > 65535 {
				return fmt.Errorf("hosts.%q: port %d is not one", written, port)
			}
		}
		if host.SSHUser != "" && !name.MatchString(host.SSHUser) {
			return fmt.Errorf("hosts.%q: %q is not a user name", written, host.SSHUser)
		}
		hosts[lowered] = host
	}
	settings.Hosts = hosts
	switch settings.Workspaces.Strategy {
	case "", "auto", "copy", "reflink":
	default:
		return fmt.Errorf("workspaces: strategy %q is none of auto, copy and reflink", settings.Workspaces.Strategy)
	}
	if prefix := settings.Publish.BranchPrefix; !ValidBranchPrefix(prefix) {
		return fmt.Errorf("publish: branch_prefix %q cannot start a branch name", prefix)
	}
	if settings.Audit.RotateBytes <= 0 || settings.Audit.Keep <= 0 {
		return fmt.Errorf("audit: rotate_bytes and keep must be more than zero")
	}
	return nil
}

// ValidBranchPrefix says whether prefix can start a branch name git accepts; empty is no
// prefix, and valid.
func ValidBranchPrefix(prefix string) bool {
	return prefix == "" ||
		branchPrefix.MatchString(prefix) && !strings.Contains(prefix, "..") && !strings.Contains(prefix, "//")
}

// Pools is where the pools live.
func (settings Config) Pools() string {
	return filepath.Join(settings.State, "pools")
}

// Templates is where the templates copy-on-write workspaces are made from live.
func (settings Config) Templates() string {
	return filepath.Join(settings.State, "templates")
}

// AuditLog is where the audit log is kept.
func (settings Config) AuditLog() string {
	return filepath.Join(settings.State, "audit")
}

// PublishingSettings is where the publishing settings set through the API are kept.
func (settings Config) PublishingSettings() string {
	return filepath.Join(settings.State, "publishing")
}

// Locks is where the lock files live.
func (settings Config) Locks() string {
	return filepath.Join(settings.State, "locks")
}

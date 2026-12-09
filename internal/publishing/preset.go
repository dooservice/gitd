// Package publishing keeps the rules publishing follows for the repositories under each
// prefix, and the presets — named sets of rules — those settings take: gitd's own and those
// of the configuration file. Settings come from the file, shown and never changed through
// the API, and from a platform through it, kept under the state directory and applied at
// once.
package publishing

import (
	"fmt"
	"regexp"
	"slices"
)

// RecommendedName is the name of gitd's own preset.
const RecommendedName = "recommended"

// recommendedFiles is at most how many files the recommended preset lets a publish change.
const recommendedFiles = 200

// presetName is what a preset may be called.
var presetName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// Preset is a named set of rules: paths a publish may not change, paths it may not delete,
// and at most how many files it may change, none when nil.
type Preset struct {
	Name            string
	ProtectedPaths  []string
	KeptPaths       []string
	MaxChangedFiles *int32
}

// GetProtectedPaths are the paths a publish may not change; none for a nil preset.
func (preset *Preset) GetProtectedPaths() []string {
	if preset == nil {
		return nil
	}
	return preset.ProtectedPaths
}

// GetKeptPaths are the paths a publish may not delete; none for a nil preset.
func (preset *Preset) GetKeptPaths() []string {
	if preset == nil {
		return nil
	}
	return preset.KeptPaths
}

// GetMaxChangedFiles is at most how many files a publish may change, zero for no limit.
func (preset *Preset) GetMaxChangedFiles() int32 {
	if preset == nil || preset.MaxChangedFiles == nil {
		return 0
	}
	return *preset.MaxChangedFiles
}

// builtIn is gitd's own preset, which most organisations want: the CI and who owns what
// untouched, no test deleted, and a publish small enough to review. A preset of its name
// in the file replaces it.
func builtIn() *Preset {
	files := int32(recommendedFiles)
	return &Preset{
		Name:            RecommendedName,
		ProtectedPaths:  []string{".github/workflows/**", ".gitlab-ci.yml", "CODEOWNERS", ".gitmodules"},
		KeptPaths:       []string{"**/*_test.*", "**/*.test.*", "**/test/**", "**/tests/**", "**/__tests__/**"},
		MaxChangedFiles: &files,
	}
}

// named is the preset of a name as it applies — the file's, else gitd's own — and whether
// there is one.
func (store *Store) named(name string) (bool, *Preset) {
	if index := slices.IndexFunc(store.filePresets, func(preset *Preset) bool { return preset.Name == name }); index >= 0 {
		return true, store.filePresets[index]
	}
	if name == RecommendedName {
		return true, builtIn()
	}
	return false, nil
}

// normalizedPreset checks a preset.
func normalizedPreset(preset *Preset) error {
	if !presetName.MatchString(preset.Name) {
		return invalid("a preset's name is 1 to 64 lowercase letters, digits, '.', '_' or '-', not %q", preset.Name)
	}
	for name, paths := range map[string][]string{"protected": preset.ProtectedPaths, "kept": preset.KeptPaths} {
		if err := validPaths(name, paths); err != nil {
			return fmt.Errorf("preset %q: %w", preset.Name, err)
		}
	}
	if preset.MaxChangedFiles != nil && *preset.MaxChangedFiles < 1 {
		return invalid("preset %q: max_changed_files must be at least 1, or unset", preset.Name)
	}
	return nil
}

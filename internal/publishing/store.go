package publishing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
	"github.com/dooservice/gitd/internal/files"
)

// ErrFromFile is settings of a prefix the configuration file has, which the API may not
// change.
var ErrFromFile = errors.New("these settings are the configuration file's: change them there")

// settingsFile is where the settings set through the API are kept.
const settingsFile = "settings.json"

// Store is every setting: the configuration file's, then those set through the API; and the
// presets they take.
type Store struct {
	path        string
	fromFile    []*gitdv1.PublishSettings
	filePresets []*Preset
	guard       sync.RWMutex
	set         []*gitdv1.PublishSettings
}

// keptSettings is how the settings set through the API are written: each as the contract
// writes it in JSON, under "settings".
type keptSettings struct {
	Settings []json.RawMessage `json:"settings"`
}

// Open reads the settings kept in directory, making it if it is not there, beside those of
// the configuration file (FromFile).
func Open(directory string, fromFile File) (*Store, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("publishing settings: %w", err)
	}
	store := &Store{path: filepath.Join(directory, settingsFile), fromFile: fromFile.Settings, filePresets: fromFile.Presets}
	data, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("publishing settings: %w", err)
	}
	var kept keptSettings
	if err := json.Unmarshal(data, &kept); err != nil {
		return nil, fmt.Errorf("publishing settings: %s: %w", store.path, err)
	}
	for _, raw := range kept.Settings {
		settings := &gitdv1.PublishSettings{}
		if err := protojson.Unmarshal(raw, settings); err != nil {
			return nil, fmt.Errorf("publishing settings: %s: %w", store.path, err)
		}
		store.set = append(store.set, settings)
	}
	return store, nil
}

// All is every setting, the file's first, as copies.
func (store *Store) All() []*gitdv1.PublishSettings {
	store.guard.RLock()
	defer store.guard.RUnlock()
	all := make([]*gitdv1.PublishSettings, 0, len(store.fromFile)+len(store.set))
	for _, settings := range append(slices.Clone(store.fromFile), store.set...) {
		all = append(all, cloned(settings))
	}
	return all
}

// Set keeps the settings of a prefix, replacing those it had, once checked alone and
// against every other, and returns them as kept.
func (store *Store) Set(settings *gitdv1.PublishSettings) (*gitdv1.PublishSettings, error) {
	kept, err := normalized(settings)
	if err != nil {
		return nil, err
	}
	kept.FromFile = false
	store.guard.Lock()
	defer store.guard.Unlock()
	if store.fileHas(kept.GetUrlPrefix()) {
		return nil, ErrFromFile
	}
	if found, _ := store.named(kept.GetPreset()); kept.GetPreset() != "" && !found {
		return nil, invalid("no preset %q", kept.GetPreset())
	}
	changed := slices.DeleteFunc(slices.Clone(store.set), func(earlier *gitdv1.PublishSettings) bool {
		return earlier.GetUrlPrefix() == kept.GetUrlPrefix()
	})
	changed = append(changed, kept)
	if err := consistent(append(slices.Clone(store.fromFile), changed...)); err != nil {
		return nil, err
	}
	if err := store.write(changed); err != nil {
		return nil, err
	}
	store.set = changed
	return cloned(kept), nil
}

func (store *Store) fileHas(prefix string) bool {
	return slices.ContainsFunc(store.fromFile, func(settings *gitdv1.PublishSettings) bool {
		return settings.GetUrlPrefix() == prefix
	})
}

func (store *Store) write(settings []*gitdv1.PublishSettings) error {
	kept := keptSettings{Settings: make([]json.RawMessage, 0, len(settings))}
	for _, each := range settings {
		data, err := protojson.Marshal(each)
		if err != nil {
			return err
		}
		kept.Settings = append(kept.Settings, data)
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return err
	}
	if err := files.WritePrivate(store.path, data); err != nil {
		return fmt.Errorf("publishing settings: %w", err)
	}
	return nil
}

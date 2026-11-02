package nativeadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// Preferences are the app's per-workspace UI settings.
type Preferences struct {
	GitIntegration      *bool   `json:"gitIntegration"`
	GroupingMode        string  `json:"groupingMode"`
	ExecutionSortOrder  string  `json:"executionSortOrder"`
	SeedSortOrder       string  `json:"seedSortOrder"`
	VisualizerZoomLevel float64 `json:"visualizerZoomLevel"`
}

// PreferencesStore keeps Preferences in .pahcer-ui/web-config.json.
// A missing file means the defaults; an unreadable one is an error, since
// defaults would overwrite the user's settings on the next update.
type PreferencesStore struct{ Root string }

func (s PreferencesStore) path() string {
	return filepath.Join(s.Root, ".pahcer-ui", "web-config.json")
}

func defaultPreferences() Preferences {
	return Preferences{GroupingMode: "byExecution", ExecutionSortOrder: "seedAsc", SeedSortOrder: "executionAsc", VisualizerZoomLevel: 1}
}

func (s PreferencesStore) Load() (Preferences, error) {
	preferences := defaultPreferences()
	content, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return preferences, nil
	}
	if err != nil {
		return preferences, err
	}
	if err := json.Unmarshal(content, &preferences); err != nil {
		return preferences, fmt.Errorf("%s: %w", s.path(), err)
	}
	return preferences, nil
}

// Update merges the given JSON fields into the saved preferences.
func (s PreferencesStore) Update(patch []byte) (Preferences, error) {
	preferences, err := s.Load()
	if err != nil {
		return preferences, err
	}
	if err := json.Unmarshal(patch, &preferences); err != nil {
		return preferences, err
	}
	preferences.VisualizerZoomLevel = math.Min(3, math.Max(0.5, preferences.VisualizerZoomLevel))
	return preferences, writeJSON(s.path(), preferences)
}

// Get and Set implement application.GitIntegrationSetting.
func (s PreferencesStore) Get() (*bool, error) {
	preferences, err := s.Load()
	return preferences.GitIntegration, err
}

func (s PreferencesStore) Set(enabled bool) error {
	patch, err := json.Marshal(map[string]bool{"gitIntegration": enabled})
	if err != nil {
		return err
	}
	_, err = s.Update(patch)
	return err
}

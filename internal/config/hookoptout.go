package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// LoadHookOptOuts reads the harness ids explicitly removed by the user.
//
// Before per-harness removals this was a plain-text presence marker: any file
// meant all hooks were opted out. Expand that marker to all known harnesses so
// installing just one can clear its opt-out without clearing the others. The
// next save replaces the legacy contents with the JSON list.
func LoadHookOptOuts(path string, all []string) (map[string]bool, error) {
	out := make(map[string]bool)
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		ids = all
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// SaveHookOptOuts replaces the record atomically, like config.json. An empty
// set removes the file entirely, so there is no global marker left to confuse
// older installations and no temporary empty record if a write is interrupted.
func SaveHookOptOuts(path string, optedOut map[string]bool) error {
	if len(optedOut) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	ids := make([]string, 0, len(optedOut))
	for id := range optedOut {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

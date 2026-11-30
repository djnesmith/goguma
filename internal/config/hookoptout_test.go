package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHookOptOutsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "hooks-opted-out")
	all := []string{"claude-code", "cursor"}
	got, err := LoadHookOptOuts(path, all)
	if err != nil || len(got) != 0 {
		t.Fatalf("absent record = %v, %v; want no opt-outs", got, err)
	}
	want := map[string]bool{"claude-code": true}
	if err := SaveHookOptOuts(path, want); err != nil {
		t.Fatal(err)
	}
	got, err = LoadHookOptOuts(path, all)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("saved record = %v, %v; want %v", got, err, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("record permissions = %o, want 600", info.Mode().Perm())
	}
	if err := SaveHookOptOuts(path, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty record was not removed: %v", err)
	}
}

func TestLegacyHookOptOutExpandsBeforeTargetedInstall(t *testing.T) {
	for _, legacy := range []string{"removed by goguma hooks remove\n", "", "x"} {
		t.Run(legacy, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hooks-opted-out")
			if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
				t.Fatal(err)
			}
			all := []string{"claude-code", "codex", "cursor", "gemini-cli"}
			got, err := LoadHookOptOuts(path, all)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range all {
				if !got[id] {
					t.Fatalf("legacy marker did not opt out %s", id)
				}
			}
			delete(got, "cursor")
			if err := SaveHookOptOuts(path, got); err != nil {
				t.Fatal(err)
			}
			migrated, err := LoadHookOptOuts(path, all)
			if err != nil || !reflect.DeepEqual(migrated, got) {
				t.Fatalf("migrated record = %v, %v; want %v", migrated, err, got)
			}
		})
	}
}

func TestUnreadableHookOptOutIsNotTreatedAsAbsent(t *testing.T) {
	if _, err := LoadHookOptOuts(t.TempDir(), []string{"cursor"}); err == nil {
		t.Fatal("reading a directory as the opt-out record succeeded")
	}
}

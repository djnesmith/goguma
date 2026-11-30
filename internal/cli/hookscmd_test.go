package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/junnam586/goguma/internal/agenthooks"
	"github.com/junnam586/goguma/internal/config"
	"github.com/junnam586/goguma/internal/render"
)

func hooksTestContext(t *testing.T) *Context {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, dir := range []string{".claude", ".cursor"} {
		if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ctx := testContext(t)
	ctx.Out = render.NewPlain(io.Discard)
	return ctx
}

func assertHookOptOuts(t *testing.T, ctx *Context, want map[string]bool) {
	t.Helper()
	got, err := config.LoadHookOptOuts(ctx.Layout.HooksOptOut(), agenthooks.SortedIDs())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("opt-outs = %v, want %v", got, want)
	}
	for id := range want {
		if !got[id] {
			t.Errorf("%s was not opted out: %v", id, got)
		}
	}
}

func TestHookRemoveAndInstallAffectOnlyNamedHarnesses(t *testing.T) {
	ctx := hooksTestContext(t)
	for _, args := range [][]string{
		{"install"},
		{"remove", "claude-code"},
		{"install", "cursor"},
	} {
		if err := cmdHooks.Run(ctx, args); err != nil {
			t.Fatal(err)
		}
	}
	assertHookOptOuts(t, ctx, map[string]bool{"claude-code": true})
	for _, h := range agenthooks.Harnesses {
		if h.ID == "claude-code" || h.ID == "cursor" {
			st := agenthooks.Inspect(h, gogumaBinDir())
			if st.Err != nil || st.Installed != (h.ID == "cursor") {
				t.Errorf("unexpected %s hooks after targeted commands: %+v", h.ID, st)
			}
		}
	}
	if err := cmdHooks.Run(ctx, []string{"install", "claude-code"}); err != nil {
		t.Fatal(err)
	}
	assertHookOptOuts(t, ctx, nil)
}

func TestBareHookRemoveOptsOutEvenAbsentHarnesses(t *testing.T) {
	ctx := hooksTestContext(t)
	if err := cmdHooks.Run(ctx, []string{"remove"}); err != nil {
		t.Fatal(err)
	}
	want := make(map[string]bool)
	for _, h := range agenthooks.Harnesses {
		want[h.ID] = true
	}
	assertHookOptOuts(t, ctx, want)
	if err := cmdHooks.Run(ctx, []string{"install", "cursor"}); err != nil {
		t.Fatal(err)
	}
	delete(want, "cursor")
	assertHookOptOuts(t, ctx, want)
}

func TestTargetedHookInstallMigratesGlobalOptOut(t *testing.T) {
	ctx := hooksTestContext(t)
	if err := os.WriteFile(ctx.Layout.HooksOptOut(), []byte("removed by goguma hooks remove\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmdHooks.Run(ctx, []string{"install", "cursor"}); err != nil {
		t.Fatal(err)
	}
	want := make(map[string]bool)
	for _, h := range agenthooks.Harnesses {
		if h.ID != "cursor" {
			want[h.ID] = true
		}
	}
	assertHookOptOuts(t, ctx, want)
	b, err := os.ReadFile(ctx.Layout.HooksOptOut())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		t.Fatalf("global marker was not migrated to a JSON list: %v", err)
	}
	if len(ids) != len(want) {
		t.Fatalf("migrated ids = %v, want %v", ids, want)
	}
}

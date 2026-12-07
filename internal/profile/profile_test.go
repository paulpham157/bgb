package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefault(t *testing.T) {
	reg, err := LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Profiles["grok-build"]; !ok {
		t.Fatal("missing grok-build")
	}
	if _, ok := reg.Profiles["cursor"]; !ok {
		t.Fatal("missing cursor")
	}
	if _, ok := reg.Profiles["agents"]; ok {
		t.Fatal("agents must not be a profile; ~/.agents is not a config home")
	}
	if _, ok := reg.Presets["all-agent-homes"]; !ok {
		t.Fatal("missing all-agent-homes")
	}
}

func TestResolvePreset(t *testing.T) {
	reg, err := LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	got, err := reg.Resolve(ResolveOptions{Preset: "legacy-cursor"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "cursor" {
		t.Fatalf("got %#v", got)
	}
}

func TestResolveUnknown(t *testing.T) {
	reg, _ := LoadDefault()
	if _, err := reg.Resolve(ResolveOptions{Profiles: []ProfileID{"nope"}}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := reg.Resolve(ResolveOptions{Preset: "nope"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveAuto(t *testing.T) {
	reg, _ := LoadDefault()
	home := t.TempDir()
	// no markers → grok-build
	got, err := reg.Resolve(ResolveOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ID != "grok-build" {
		t.Fatalf("want grok-build, got %s", got[0].ID)
	}
	// cursor when only cursor marker exists
	_ = os.MkdirAll(filepath.Join(home, ".cursor"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), []byte("{}"), 0o644)
	got, err = reg.Resolve(ResolveOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ID != "cursor" {
		t.Fatalf("want cursor, got %s", got[0].ID)
	}
	// grok-build wins when both exist
	_ = os.MkdirAll(filepath.Join(home, ".grok"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".grok", "config.toml"), []byte(""), 0o644)
	got, err = reg.Resolve(ResolveOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ID != "grok-build" {
		t.Fatalf("want grok-build, got %s", got[0].ID)
	}
}

func TestResolveAllAgentHomes(t *testing.T) {
	reg, _ := LoadDefault()
	got, err := reg.Resolve(ResolveOptions{Preset: "all-agent-homes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2, got %d", len(got))
	}
	if got[0].ID != "grok-build" || got[1].ID != "cursor" {
		t.Fatalf("got %#v", got)
	}
}

// Package profile loads the embedded registry of agent homes and presets
// (grok-build, cursor, auto, all-agent-homes) used by bgb backup and restore.
package profile

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed profiles.default.json
var defaultJSON []byte

type ProfileID string
type PresetID string

type Profile struct {
	ID      ProfileID
	Roots   []string
	Include []string
}

type Preset struct {
	ID       PresetID
	Profiles []ProfileID
}

type Registry struct {
	Profiles map[ProfileID]Profile
	Presets  map[PresetID]Preset
}

type fileShape struct {
	Profiles map[string]struct {
		Roots   []string `json:"roots"`
		Include []string `json:"include"`
	} `json:"profiles"`
	Presets map[string][]string `json:"presets"`
}

// LoadDefault returns the embedded registry.
func LoadDefault() (Registry, error) {
	return Parse(defaultJSON)
}

// LoadFile loads a registry JSON from disk.
func LoadFile(path string) (Registry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Registry{}, err
	}
	return Parse(b)
}

// Parse builds a Registry from JSON bytes.
func Parse(b []byte) (Registry, error) {
	var raw fileShape
	if err := json.Unmarshal(b, &raw); err != nil {
		return Registry{}, fmt.Errorf("parse registry: %w", err)
	}
	reg := Registry{
		Profiles: make(map[ProfileID]Profile, len(raw.Profiles)),
		Presets:  make(map[PresetID]Preset, len(raw.Presets)),
	}
	for id, p := range raw.Profiles {
		pid := ProfileID(id)
		reg.Profiles[pid] = Profile{ID: pid, Roots: p.Roots, Include: p.Include}
	}
	for id, list := range raw.Presets {
		ps := make([]ProfileID, 0, len(list))
		for _, x := range list {
			ps = append(ps, ProfileID(x))
		}
		reg.Presets[PresetID(id)] = Preset{ID: PresetID(id), Profiles: ps}
	}
	return reg, nil
}

// ResolveOptions selects profiles from CLI flags.
type ResolveOptions struct {
	Profiles []ProfileID
	Preset   PresetID
	Home     string // override home for auto-detect and ~/ expand tests; empty = os.UserHomeDir
}

// Resolve returns ordered unique profiles. Empty flags → auto.
func (r Registry) Resolve(opt ResolveOptions) ([]Profile, error) {
	var ids []ProfileID
	if len(opt.Profiles) == 0 && opt.Preset == "" {
		opt.Preset = "auto"
	}
	if opt.Preset != "" {
		if opt.Preset == "auto" {
			ids = append(ids, r.detectAuto(opt.Home))
		} else {
			ps, ok := r.Presets[opt.Preset]
			if !ok {
				return nil, fmt.Errorf("unknown preset %q", opt.Preset)
			}
			ids = append(ids, ps.Profiles...)
		}
	}
	ids = append(ids, opt.Profiles...)

	seen := map[ProfileID]bool{}
	out := make([]Profile, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		p, ok := r.Profiles[id]
		if !ok {
			return nil, fmt.Errorf("unknown profile %q", id)
		}
		seen[id] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no profiles resolved")
	}
	return out, nil
}

func (r Registry) detectAuto(home string) ProfileID {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "grok-build"
		}
		home = h
	}
	if fileExists(filepath.Join(home, ".grok", "config.toml")) {
		return "grok-build"
	}
	if fileExists(filepath.Join(home, ".cursor", "mcp.json")) {
		return "cursor"
	}
	// Default product home when neither marker exists.
	return "grok-build"
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ListIDs returns sorted profile and preset ids for display.
func (r Registry) ListIDs() (profiles []string, presets []string) {
	for id := range r.Profiles {
		profiles = append(profiles, string(id))
	}
	presets = append(presets, "auto")
	for id := range r.Presets {
		presets = append(presets, string(id))
	}
	return profiles, presets
}

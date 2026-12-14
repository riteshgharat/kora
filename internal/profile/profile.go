package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"kora/internal/models"
)

// RosterOverride customizes one agent's display name, avatar, or persona note.
type RosterOverride struct {
	Name        string `json:"name"`
	Avatar      string `json:"avatar,omitempty"`
	PersonaNote string `json:"persona_note,omitempty"`
}

// UserProfile is persisted at ~/.kora/profile.json for cross-project reuse.
type UserProfile struct {
	SchemaVersion         string                    `json:"schema_version"`
	DefaultMode           string                    `json:"default_mode"`
	RoleOnlyMode          bool                      `json:"role_only_mode"`
	GitIgnoreInstructions bool                      `json:"git_ignore_instructions"`
	AutoModeDefault       bool                      `json:"auto_mode_default"`
	Roster                map[string]RosterOverride `json:"roster"`
}

// DefaultProfile returns the default global profile settings.
func DefaultProfile() UserProfile {
	return UserProfile{
		SchemaVersion:         "1.0",
		DefaultMode:           "mvp",
		RoleOnlyMode:          false,
		GitIgnoreInstructions: true,
		AutoModeDefault:       false,
		Roster:                map[string]RosterOverride{},
	}
}

// GlobalProfilePath returns ~/.kora/profile.json.
func GlobalProfilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kora", "profile.json"), nil
}

// LoadGlobalProfile loads ~/.kora/profile.json if it exists (falling back read-only to ~/.varena/profile.json).
// Returns (nil, nil) when no global profile has been created yet.
func LoadGlobalProfile() (*UserProfile, error) {
	p, err := GlobalProfilePath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		if home, herr := os.UserHomeDir(); herr == nil {
			legacyDir := models.ResolveReadStateDir(home)
			if filepath.Base(legacyDir) == models.LegacyStateDirName {
				if lraw, lerr := os.ReadFile(filepath.Join(legacyDir, "profile.json")); lerr == nil {
					raw = lraw
					err = nil
					p = filepath.Join(legacyDir, "profile.json")
				}
			}
		}
	}
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var prof UserProfile
	if err := json.Unmarshal(raw, &prof); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if prof.Roster == nil {
		prof.Roster = map[string]RosterOverride{}
	}
	return &prof, nil
}

// SaveGlobalProfile writes prof to ~/.kora/profile.json.
func SaveGlobalProfile(prof UserProfile) (string, error) {
	p, err := GlobalProfilePath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if prof.SchemaVersion == "" {
		prof.SchemaVersion = "1.0"
	}
	if prof.DefaultMode == "" {
		prof.DefaultMode = "mvp"
	}
	if prof.Roster == nil {
		prof.Roster = map[string]RosterOverride{}
	}
	b, err := json.MarshalIndent(prof, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// ApplyProfile returns a copy of defaults with overrides from prof applied.
// Stable ID, Role, SkillFolder, Region, and Phase are preserved.
func ApplyProfile(defaults []models.AgentConfig, prof *UserProfile) []models.AgentConfig {
	out := make([]models.AgentConfig, len(defaults))
	copy(out, defaults)
	if prof == nil {
		return out
	}

	nameMap := map[string]string{}
	for i := range out {
		oldName := out[i].Name
		if prof.RoleOnlyMode {
			out[i].Name = out[i].Role
		} else if ov, ok := prof.Roster[out[i].ID]; ok {
			if strings.TrimSpace(ov.Name) != "" {
				out[i].Name = strings.TrimSpace(ov.Name)
			}
			if strings.TrimSpace(ov.Avatar) != "" {
				out[i].Avatar = strings.TrimSpace(ov.Avatar)
			}
			if strings.TrimSpace(ov.PersonaNote) != "" {
				out[i].SystemPrompt = strings.TrimSpace(out[i].SystemPrompt + " " + ov.PersonaNote)
			}
		}
		if oldName != "" && out[i].Name != "" && oldName != out[i].Name {
			nameMap[oldName] = out[i].Name
		}
	}

	// Update Collaborates references to match renamed display names.
	for i := range out {
		if len(out[i].Collaborates) == 0 {
			continue
		}
		updated := make([]string, len(out[i].Collaborates))
		for j, c := range out[i].Collaborates {
			if mapped, ok := nameMap[c]; ok {
				updated[j] = mapped
			} else {
				updated[j] = c
			}
		}
		out[i].Collaborates = updated
	}
	return out
}

// RenderText replaces default personal agent names in text with either active custom names
// or Role Titles (when roleOnly is true), using word-boundary matching.
func RenderText(input string, defaults []models.AgentConfig, active []models.AgentConfig, roleOnly bool) string {
	if input == "" {
		return input
	}

	activeByID := make(map[string]models.AgentConfig, len(active))
	for _, a := range active {
		activeByID[a.ID] = a
	}

	type pair struct {
		from string
		to   string
	}
	var pairs []pair
	for _, d := range defaults {
		if d.Name == "" {
			continue
		}
		target := d.Name
		if roleOnly {
			target = d.Role
		} else if a, ok := activeByID[d.ID]; ok && a.Name != "" {
			target = a.Name
		}
		if target != "" && target != d.Name {
			pairs = append(pairs, pair{from: d.Name, to: target})
		}
	}

	// Also handle any active custom names -> Role Title when roleOnly is requested.
	if roleOnly {
		for _, a := range active {
			if a.Name != "" && a.Role != "" && a.Name != a.Role {
				pairs = append(pairs, pair{from: a.Name, to: a.Role})
			}
		}
	}

	// Replace longest names first to avoid partial collisions.
	sort.Slice(pairs, func(i, j int) bool {
		return len(pairs[i].from) > len(pairs[j].from)
	})

	seen := map[string]bool{}
	out := input
	for _, p := range pairs {
		if seen[p.from] {
			continue
		}
		seen[p.from] = true
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(p.from) + `\b`)
		out = re.ReplaceAllString(out, p.to)
	}
	return out
}

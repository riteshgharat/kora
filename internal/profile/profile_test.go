package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"varena/internal/models"
)

func TestGlobalProfileRoundtripAndApply(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)

	prof := DefaultProfile()
	prof.DefaultMode = "hackathon"
	prof.Roster["rit"] = RosterOverride{Name: "Atlas", Avatar: "seed:atlas"}
	prof.Roster["harsh"] = RosterOverride{Name: "Oracle"}

	savedPath, err := SaveGlobalProfile(prof)
	if err != nil {
		t.Fatalf("SaveGlobalProfile: %v", err)
	}
	if !strings.HasSuffix(savedPath, filepath.Join(".varena", "profile.json")) {
		t.Fatalf("unexpected profile path: %s", savedPath)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("profile.json missing: %v", err)
	}

	loaded, err := LoadGlobalProfile()
	if err != nil || loaded == nil {
		t.Fatalf("LoadGlobalProfile: err=%v loaded=%v", err, loaded)
	}
	if loaded.DefaultMode != "hackathon" || loaded.Roster["rit"].Name != "Atlas" {
		t.Fatalf("unexpected loaded profile: %+v", loaded)
	}

	defaults := models.DefaultAgents()
	applied := ApplyProfile(defaults, loaded)
	ceo, ok := models.FindAgentByID(applied, "rit")
	if !ok || ceo.Name != "Atlas" || ceo.SkillFolder != "ceo-rit" || ceo.Role != "CEO & Orchestrator" {
		t.Fatalf("unexpected CEO after ApplyProfile: %+v", ceo)
	}
	harsh, ok := models.FindAgentByID(applied, "harsh")
	if !ok || harsh.Name != "Oracle" {
		t.Fatalf("unexpected Harsh after ApplyProfile: %+v", harsh)
	}
}

func TestRenderTextCustomAndRoleOnly(t *testing.T) {
	defaults := models.DefaultAgents()
	prof := DefaultProfile()
	prof.Roster["rit"] = RosterOverride{Name: "Atlas"}
	prof.Roster["susu"] = RosterOverride{Name: "Nova"}
	active := ApplyProfile(defaults, &prof)

	sample := "Rit chairs roundtable with Susu."
	custom := RenderText(sample, defaults, active, false)
	if custom != "Atlas chairs roundtable with Nova." {
		t.Fatalf("unexpected custom render: %q", custom)
	}

	roleOnly := RenderText(custom, defaults, active, true)
	if strings.Contains(roleOnly, "Atlas") || strings.Contains(roleOnly, "Nova") || strings.Contains(roleOnly, "Rit") {
		t.Fatalf("roleOnly render leaked personal name: %q", roleOnly)
	}
	if !strings.Contains(roleOnly, "CEO & Orchestrator") || !strings.Contains(roleOnly, "Product Manager") {
		t.Fatalf("roleOnly render missing role titles: %q", roleOnly)
	}
}

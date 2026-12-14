package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func mockAgentsFS() fstest.MapFS {
	return fstest.MapFS{
		".agents/skills/ceo-rit/SKILL.md":  {Data: []byte("# Rit\n")},
		".agents/skills/cavecrew/SKILL.md": {Data: []byte("# cavecrew\n")},
		".agents/personas/rit.md":          {Data: []byte("# Rit\n")},
		"AGENTS.md":                        {Data: []byte("# AGENTS: Rit and Susu\n")},
		"CLAUDE.md":                        {Data: []byte("# CLAUDE: Rit\n")},
		"Rules.md":                         {Data: []byte("# Rules: Susu\n")},
	}
}

func TestSetupLocalOnlyCreatesDotAgents(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var out bytes.Buffer
	if err := setupWithIO([]string{}, mockAgentsFS(), &out); err != nil {
		t.Fatalf("local setup failed: %v", err)
	}

	for _, rel := range []string{
		filepath.Join(".agents", "skills", "ceo-rit", "SKILL.md"),
		filepath.Join(".agents", "skills", "cavecrew", "SKILL.md"),
		filepath.Join(".agents", "personas", "rit.md"),
		"AGENTS.md",
		"CLAUDE.md",
		"Rules.md",
	} {
		if _, err := os.Stat(filepath.Join(tmp, rel)); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}

	for _, forbidden := range []string{".claude", ".cursor", ".gemini"} {
		if _, err := os.Stat(filepath.Join(tmp, forbidden)); !os.IsNotExist(err) {
			t.Errorf("expected %s NOT to be created during local setup", forbidden)
		}
	}

	if !strings.Contains(out.String(), "2 skill(s), 1 persona(s)") {
		t.Errorf("unexpected output: %s", out.String())
	}
}

func TestGlobalSetupInitGitignoreAndAutoToggle(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)

	proj := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(proj); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var out bytes.Buffer
	if err := setupWithIO([]string{"--global", "--mode", "hackathon", "--set", "rit=Atlas,susu=Nova"}, mockAgentsFS(), &out); err != nil {
		t.Fatalf("global setup failed: %v", err)
	}

	if err := Init([]string{}, mockAgentsFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	agentsMD, err := os.ReadFile(filepath.Join(proj, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agentsMD), "Atlas") || !strings.Contains(string(agentsMD), "Nova") {
		t.Errorf("expected custom names Atlas/Nova in AGENTS.md, got: %s", string(agentsMD))
	}

	gi, err := os.ReadFile(filepath.Join(proj, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{".kora/", "ref/", "inspirations/", "*.mp4", "*.mov", "AGENTS.md", "CLAUDE.md", "Rules.md", ".agents/", ".claude/"} {
		if !strings.Contains(string(gi), entry) {
			t.Errorf("expected %q in .gitignore, got:\n%s", entry, string(gi))
		}
	}
	for _, rel := range []string{
		filepath.Join(".kora", "inspirations", "moodboards"),
		filepath.Join(".kora", "inspirations", "competitors"),
		filepath.Join(".kora", "inspirations", "flows"),
		filepath.Join(".kora", "inspirations", "README.md"),
	} {
		if _, err := os.Stat(filepath.Join(proj, rel)); err != nil {
			t.Errorf("expected %s to exist after Init: %v", rel, err)
		}
	}
	initCfg := LoadEnvConfig(proj)
	for k, want := range map[string]string{
		"KORA_REF_DIR":              "./ref",
		"KORA_INSPIRATIONS_DIR":     "./.kora/inspirations",
		"KORA_COMPETITOR_SHOTS_DIR": "./.kora/inspirations/competitors",
		"KORA_DESIGN_STAGING":       "stitch",
		"KORA_UI_LIBRARY":           "auto",
	} {
		if initCfg[k] != want {
			t.Errorf("expected %s=%q in .kora/.env, got %q", k, want, initCfg[k])
		}
	}

	if err := Auto([]string{"on"}); err != nil {
		t.Fatalf("Auto on failed: %v", err)
	}
	cfg := LoadEnvConfig(proj)
	if cfg["KORA_AUTO_MODE"] != "true" || cfg["KORA_REQUIRE_PHASE_GATES"] != "false" {
		t.Errorf("unexpected auto-on env: %+v", cfg)
	}

	if err := Auto([]string{"off"}); err != nil {
		t.Fatalf("Auto off failed: %v", err)
	}
	cfg = LoadEnvConfig(proj)
	if cfg["KORA_AUTO_MODE"] != "false" || cfg["KORA_REQUIRE_PHASE_GATES"] != "true" {
		t.Errorf("unexpected auto-off env: %+v", cfg)
	}
}

func TestInitSharedUsesRoleTitlesOnly(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)

	proj := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(proj); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	if err := Init([]string{"--shared"}, mockAgentsFS()); err != nil {
		t.Fatalf("Init --shared failed: %v", err)
	}

	agentsMD, err := os.ReadFile(filepath.Join(proj, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(agentsMD), "Rit") || strings.Contains(string(agentsMD), "Susu") {
		t.Errorf("shared AGENTS.md should not contain personal names, got: %s", string(agentsMD))
	}
	if !strings.Contains(string(agentsMD), "CEO & Orchestrator") {
		t.Errorf("shared AGENTS.md missing Role Title, got: %s", string(agentsMD))
	}
}

func TestSetupInHomeInitializesOnlyDotKoraNotGlobalSkills(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpHome); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var out bytes.Buffer
	if err := setupWithIO([]string{}, mockAgentsFS(), &out); err != nil {
		t.Fatalf("setup in home failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpHome, ".kora", "vault", "skills")); err != nil {
		t.Errorf("expected ~/.kora/vault/skills initialized: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpHome, ".kora", ".env")); err != nil {
		t.Errorf("expected ~/.kora/.env initialized: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpHome, ".agents", "skills")); !os.IsNotExist(err) {
		t.Errorf("expected setup in HOME NOT to dump skills into ~/.agents/skills")
	}
}

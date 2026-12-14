package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"kora/internal/hr"
	"kora/internal/models"
	"kora/internal/retro"
	"kora/internal/soul"
)

func fullCoreMockFS() fstest.MapFS {
	fsMap := fstest.MapFS{
		"AGENTS.md": {Data: []byte("# AGENTS: Rit and Susu\n")},
		"CLAUDE.md": {Data: []byte("# CLAUDE: Rit\n")},
		"Rules.md":  {Data: []byte("# Rules: Susu\n")},
	}
	for _, skill := range hr.CoreProtocolSkills {
		fsMap[".agents/skills/"+skill+"/SKILL.md"] = &fstest.MapFile{
			Data: []byte("# " + skill + "\n"),
		}
	}
	for _, a := range models.DefaultAgents() {
		if a.SkillFolder != "" {
			fsMap[".agents/skills/"+a.SkillFolder+"/SKILL.md"] = &fstest.MapFile{
				Data: []byte("# " + a.SkillFolder + "\n"),
			}
		}
		for _, s := range a.Skills {
			p := ".agents/skills/" + s + "/SKILL.md"
			if _, exists := fsMap[p]; !exists {
				fsMap[p] = &fstest.MapFile{Data: []byte("# " + s + "\n")}
			}
		}
		fsMap[".agents/personas/"+a.ID+".md"] = &fstest.MapFile{
			Data: []byte("# " + a.Name + " (" + a.Role + ")\n"),
		}
	}
	return fsMap
}

func chdirTemp(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func isolateHome(t *testing.T) string {
	t.Helper()
	tmpHome := t.TempDir()
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("HOME", tmpHome)
	return tmpHome
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	fnErr := fn()
	_ = w.Close()

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), fnErr
}

func TestSetupVaultOnlyDoesNotModifyWorkspace(t *testing.T) {
	home := isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	var out bytes.Buffer
	if err := setupWithIO([]string{"--vault-only"}, fullCoreMockFS(), &out); err != nil {
		t.Fatalf("setup --vault-only failed: %v", err)
	}

	vaultDir := filepath.Join(home, ".kora", "vault")
	for _, rel := range []string{
		filepath.Join("skills", "kora", "SKILL.md"),
		filepath.Join("skills", "ponytail-audit", "SKILL.md"),
		filepath.Join("skills", "explain-before-acting", "SKILL.md"),
		filepath.Join("skills", "karpathy-guidelines", "SKILL.md"),
		filepath.Join("personas", "rit.md"),
	} {
		if _, err := os.Stat(filepath.Join(vaultDir, rel)); err != nil {
			t.Errorf("expected vault file %s to exist: %v", rel, err)
		}
	}

	for _, forbidden := range []string{".agents", ".claude", ".kora", "AGENTS.md", "CLAUDE.md", "Rules.md"} {
		if _, err := os.Stat(filepath.Join(proj, forbidden)); !os.IsNotExist(err) {
			t.Errorf("expected %s NOT to be created in cwd during --vault-only setup", forbidden)
		}
	}
}

func TestInitAndHydrateSyncVaultClaudeToolsAndSouls(t *testing.T) {
	home := isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	// Pre-populate vault with hr-disha and aiml-tejas to verify Init still extracts newly added skills additively.
	vaultDir := filepath.Join(home, ".kora", "vault")
	for _, old := range []string{"hr-disha", "aiml-tejas"} {
		p := filepath.Join(vaultDir, "skills", old)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte("# old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// 1. Vault received all 18 CoreProtocolSkills additively.
	for _, skill := range hr.CoreProtocolSkills {
		if _, err := os.Stat(filepath.Join(vaultDir, "skills", skill, "SKILL.md")); err != nil {
			t.Errorf("expected core skill %s in vault: %v", skill, err)
		}
		if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", skill, "SKILL.md")); err != nil {
			t.Errorf("expected core skill %s linked in .agents/skills: %v", skill, err)
		}
		if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", skill, "SKILL.md")); err != nil {
			t.Errorf("expected core skill %s mirrored in .claude/skills: %v", skill, err)
		}
	}

	// 2. .claude/ agents & commands generated.
	for _, rel := range []string{
		filepath.Join(".claude", "agents", "rit.md"),
		filepath.Join(".claude", "agents", "disha.md"),
		filepath.Join(".claude", "commands", "kora.md"),
		filepath.Join(".claude", "commands", "retro.md"),
		filepath.Join(".claude", "commands", "ponytail-audit.md"),
	} {
		if _, err := os.Stat(filepath.Join(proj, rel)); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}

	// 3. tools.registry.json contains Kora Question MCP and synced structure.
	regRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "tools.registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(regRaw), "Kora Question MCP") {
		t.Errorf("expected Kora Question MCP in tools.registry.json")
	}

	// 4. Global + local SOUL.md created and injected into persona & .claude/agents.
	if _, err := os.Stat(filepath.Join(soul.GlobalSoulsDir(home), "rit.md")); err != nil {
		t.Errorf("expected global soul for rit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(soul.LocalSoulsDir(proj), "rit.md")); err != nil {
		t.Errorf("expected local soul for rit: %v", err)
	}
	ritClaude, err := os.ReadFile(filepath.Join(proj, ".claude", "agents", "rit.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ritClaude), "## Soul & Scar Memory (NEVER AGAIN)") {
		t.Errorf("expected Soul & Scar Memory injected into .claude/agents/rit.md, got:\n%s", string(ritClaude))
	}

	// 5. Delete .kora/, .agents/, and .claude/, then Hydrate() should restore all of them.
	if err := os.RemoveAll(filepath.Join(proj, ".kora")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(proj, ".agents")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(proj, ".claude")); err != nil {
		t.Fatal(err)
	}

	if err := Hydrate(); err != nil {
		t.Fatalf("Hydrate failed: %v", err)
	}
	for _, rel := range []string{
		filepath.Join(".kora", "routing.json"),
		filepath.Join(".kora", "tools.registry.json"),
		filepath.Join(".kora", "souls", "rit.md"),
		filepath.Join(".agents", "skills", "explain-before-acting", "SKILL.md"),
		filepath.Join(".claude", "agents", "rit.md"),
		filepath.Join(".claude", "commands", "retro.md"),
		filepath.Join(".claude", "skills", "karpathy-guidelines", "SKILL.md"),
	} {
		if _, err := os.Stat(filepath.Join(proj, rel)); err != nil {
			t.Errorf("expected %s to exist after Hydrate: %v", rel, err)
		}
	}
}

func TestHireAndHireCustomSyncSouls(t *testing.T) {
	home := isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if err := soul.AppendScar(proj, home, "ayush", "Always verify responsive layout at 390px"); err != nil {
		t.Fatalf("AppendScar failed: %v", err)
	}

	if err := Hire([]string{"ayush"}); err != nil {
		t.Fatalf("Hire ayush failed: %v", err)
	}
	ayushClaude, err := os.ReadFile(filepath.Join(proj, ".claude", "agents", "ayush.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ayushClaude), "Always verify responsive layout at 390px") {
		t.Errorf("expected promoted scar in .claude/agents/ayush.md after Hire, got:\n%s", string(ayushClaude))
	}

	if err := HRCmd([]string{"hire", "--id", "secops", "--name", "Kiran", "--role", "Security Specialist", "--skills", "ponytail-audit"}); err != nil {
		t.Fatalf("HRCmd custom hire failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(soul.LocalSoulsDir(proj), "secops.md")); err != nil {
		t.Errorf("expected local soul created for custom hire secops: %v", err)
	}
}

func TestEmitValidatesKindsAndWritesFromTo(t *testing.T) {
	isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, kind := range []string{"brief", "handoff", "escalation", "veto", "signoff"} {
		if err := Emit([]string{"--agent", "Prash", "--from", "Ayush", "--to", "Prash", "--kind", kind, "--msg", "msg-" + kind}); err != nil {
			t.Fatalf("Emit with valid kind %q failed: %v", kind, err)
		}
	}
	// Empty --kind normalizes to "dispatch".
	if err := Emit([]string{"--agent", "Rit", "--kind", "", "--msg", "default-kind"}); err != nil {
		t.Fatalf("Emit with empty kind failed: %v", err)
	}
	// Unrecognized --kind returns error.
	if err := Emit([]string{"--agent", "Rit", "--kind", "bogus_kind", "--msg", "bad"}); err == nil {
		t.Fatalf("expected Emit with invalid kind to return an error")
	}

	raw, err := os.ReadFile(filepath.Join(proj, ".kora", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 events in events.jsonl, got %d", len(lines))
	}

	var first models.Event
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first.From != "Ayush" || first.To != "Prash" || first.Kind != "brief" {
		t.Errorf("unexpected first event: %+v", first)
	}

	var last models.Event
	if err := json.Unmarshal([]byte(lines[5]), &last); err != nil {
		t.Fatal(err)
	}
	if last.Kind != "dispatch" {
		t.Errorf("expected empty kind normalized to dispatch, got %q", last.Kind)
	}
}

func TestPhaseAtomicSyncAndGateEnforcement(t *testing.T) {
	isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Gate enforcement blocks moving from Phase 1 (roundtable) to Phase 2 (tinkering) when PRD/SECURITY/BUDGET are boilerplate.
	if err := Phase([]string{"2"}); err == nil {
		t.Fatalf("expected Phase 2 without roundtable artifacts to be blocked by exit gate")
	}

	// Invalid phase numbers rejected.
	for _, bad := range []string{"0", "8", "abc"} {
		if err := Phase([]string{bad}); err == nil {
			t.Errorf("expected invalid phase %q to fail", bad)
		}
	}

	// Add custom notes to Active_Context.md to verify preservation.
	ctxPath := filepath.Join(proj, ".kora", "vdocs", "Active_Context.md")
	origCtx, _ := os.ReadFile(ctxPath)
	if err := os.WriteFile(ctxPath, append(origCtx, []byte("\n## Custom Notes\n- Keep zero seed data.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	// Force transition to Phase 2 (--no-retro).
	if err := Phase([]string{"2", "--force", "--no-retro"}); err != nil {
		t.Fatalf("Phase 2 --force failed: %v", err)
	}

	stRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st models.ProjectState
	if err := json.Unmarshal(stRaw, &st); err != nil {
		t.Fatal(err)
	}
	if st.CurrentPhase != 2 || st.ActiveMode != "tinkering" {
		t.Errorf("expected phase=2 mode=tinkering, got phase=%d mode=%q", st.CurrentPhase, st.ActiveMode)
	}

	phasesMD, err := os.ReadFile(filepath.Join(proj, ".kora", "vdocs", "PHASES.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(phasesMD), "| 1 | Discovery & Roundtable | `roundtable` | Susu | `war_room` | [DONE] |") ||
		!strings.Contains(string(phasesMD), "| 2 | UI/UX Research & Design | `tinkering` | Isha | `maker_lab` | [ACTIVE] |") {
		t.Errorf("unexpected PHASES.md content:\n%s", string(phasesMD))
	}

	updatedCtx, err := os.ReadFile(ctxPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedCtx), "Phase 2 — UI/UX Research & Design") ||
		!strings.Contains(string(updatedCtx), "Keep zero seed data.") {
		t.Errorf("Active_Context.md did not sync or lost custom notes:\n%s", string(updatedCtx))
	}

	// Show current phase with no args.
	out, err := captureStdout(t, func() error {
		return Phase([]string{})
	})
	if err != nil {
		t.Fatalf("Phase status failed: %v", err)
	}
	if !strings.Contains(out, "CurrentPhase=2") || !strings.Contains(out, "ActiveMode=tinkering") {
		t.Errorf("unexpected Phase status output: %s", out)
	}
}

func TestRetroExplicitAndAutoUpdatesLessonsSoulsAndReputation(t *testing.T) {
	home := isolateHome(t)
	proj := t.TempDir()
	chdirTemp(t, proj)

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if err := Hire([]string{"ayush"}); err != nil {
		t.Fatalf("Hire ayush failed: %v", err)
	}

	// Explicit retro with negative delta (-15) & scar.
	if err := Retro([]string{
		"--agent", "ayush",
		"--problem", "Shipped mock seed items on empty state",
		"--actions", "Removed mock array and verified real empty state",
		"--outcome", "Fixed empty state",
		"--learned", "Never pre-fill user lists with fake data",
		"--scar", "Never ship fake seed data in onboarding flows",
		"--delta", "-15",
	}); err != nil {
		t.Fatalf("Retro explicit failed: %v", err)
	}

	lessonsRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "vdocs", "LESSONS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lessonsRaw), "Shipped mock seed items on empty state") {
		t.Errorf("LESSONS.md missing explicit problem:\n%s", string(lessonsRaw))
	}

	globalSoul, err := os.ReadFile(filepath.Join(soul.GlobalSoulsDir(home), "ayush.md"))
	if err != nil {
		t.Fatal(err)
	}
	localSoul, err := os.ReadFile(filepath.Join(soul.LocalSoulsDir(proj), "ayush.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(globalSoul), "NEVER AGAIN: Never ship fake seed data in onboarding flows") ||
		!strings.Contains(string(localSoul), "NEVER AGAIN: Never ship fake seed data in onboarding flows") {
		t.Errorf("expected promoted scar in global & local soul files")
	}

	rep, err := retro.LoadReputation(home)
	if err != nil {
		t.Fatal(err)
	}
	ar, ok := rep.Agents["ayush"]
	if !ok {
		t.Fatalf("expected ayush entry in reputation.json")
	}
	if ar.Score != 85 || ar.Tier != "escalated" || !ar.HeavyModelRequired || !ar.MandatoryVerifyLoop {
		t.Errorf("unexpected ayush reputation: %+v", ar)
	}

	agents, err := LoadAgents(proj)
	if err != nil {
		t.Fatal(err)
	}
	foundAyush := false
	for _, a := range agents {
		if a.ID == "ayush" {
			foundAyush = true
			if a.Profile["model_tier"] != "heavy" || a.Profile["mandatory_verify_loop"] != "true" {
				t.Errorf("expected escalated profile flags in agents.config.json, got %+v", a.Profile)
			}
		}
	}
	if !foundAyush {
		t.Fatalf("ayush missing from agents.config.json")
	}

	ayushClaude, err := os.ReadFile(filepath.Join(proj, ".claude", "agents", "ayush.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ayushClaude), "[ESCALATED: KORA_HEAVY_MODEL + Mandatory Verify Loop]") {
		t.Errorf("expected escalation banner in .claude/agents/ayush.md, got:\n%s", string(ayushClaude))
	}

	// Auto retro analyzes veto event in events.jsonl.
	if err := Emit([]string{"--agent", "Shardy", "--from", "Shardy", "--to", "chetas", "--kind", "veto", "--msg", "Unvalidated SSRF URL in webhook handler"}); err != nil {
		t.Fatalf("Emit veto failed: %v", err)
	}
	if err := Retro([]string{"--auto"}); err != nil {
		t.Fatalf("Retro --auto failed: %v", err)
	}
	rep2, err := retro.LoadReputation(home)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Agents["chetas"].Score != 80 || !rep2.Agents["chetas"].HeavyModelRequired {
		t.Errorf("expected chetas veto score=80 and heavy escalation, got %+v", rep2.Agents["chetas"])
	}
}

func TestToolsDoctorOutputFormat(t *testing.T) {
	isolateHome(t)
	proj := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(proj, func(p string, d os.DirEntry, err error) error {
			if err == nil {
				_ = os.Chmod(p, 0o777)
			}
			return nil
		})
	})
	chdirTemp(t, proj)

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	out, err := captureStdout(t, func() error {
		return ToolsCmd([]string{"doctor", "--phase", "5"})
	})
	if err != nil {
		t.Fatalf("tools doctor failed: %v", err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatalf("expected non-empty tools doctor output")
	}

	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "OK (") && !strings.Contains(line, "OK (Native)") {
			t.Errorf("forbidden fallback masquerading as OK in tools doctor line: %q", line)
		}
		if strings.Contains(line, "FALLBACK") && !strings.Contains(line, "fallback:") {
			t.Errorf("expected FALLBACK line to contain 'fallback:': %q", line)
		}
	}
}

func TestInitSkipsUtilitySkillsPresentGlobally(t *testing.T) {
	home := isolateHome(t)
	// Pre-install caveman and ponytail-review globally in ~/.agents/skills/
	for _, util := range []string{"caveman", "ponytail-review"} {
		dir := filepath.Join(home, ".agents", "skills", util)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# "+util+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	proj := t.TempDir()
	chdirTemp(t, proj)

	if err := Init([]string{"--mode", "mvp"}, fullCoreMockFS()); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	for _, util := range []string{"caveman", "ponytail-review"} {
		if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", util)); !os.IsNotExist(err) {
			t.Errorf("expected %s NOT duplicated locally when present globally", util)
		}
	}
	// Persona & studio skills must still be linked locally.
	for _, mustHave := range []string{"ceo-rit", "kora"} {
		if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", mustHave, "SKILL.md")); err != nil {
			t.Errorf("expected %s linked locally: %v", mustHave, err)
		}
	}
}

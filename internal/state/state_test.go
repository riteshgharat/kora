package state

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kora/internal/models"
)

func setupStateWorkspace(t *testing.T) string {
	t.Helper()
	proj := t.TempDir()
	for _, d := range []string{".kora", filepath.Join(".kora", "vdocs"), "docs"} {
		if err := os.MkdirAll(filepath.Join(proj, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st := models.ProjectState{
		Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon",
		ActiveMode: "roundtable", CurrentPhase: 1,
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), b, 0o644)
	return proj
}

func TestModeExitGateEnforcement(t *testing.T) {
	proj := setupStateWorkspace(t)

	// 1. Advancing roundtable -> tinkering fails without PRD/SECURITY/BUDGET content
	if _, err := TransitionMode(proj, "tinkering", false); err == nil {
		t.Fatalf("expected roundtable exit gate to block without PRD/SECURITY/BUDGET")
	}

	// 2. Populate required docs and retry
	_ = os.WriteFile(filepath.Join(proj, "docs", "PRD.md"), []byte("# PRD\nBuild fast CLI.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "SECURITY.md"), []byte("# Security\nNo plaintext keys.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "BUDGET.md"), []byte("# Budget\n$0 hackathon cap.\n"), 0o644)

	res, err := TransitionMode(proj, "tinkering", false)
	if err != nil {
		t.Fatalf("expected transition to tinkering to succeed, got: %v", err)
	}
	if res.ToMode != "tinkering" {
		t.Errorf("expected tinkering, got %s", res.ToMode)
	}

	// 3. Populate tinkering docs -> advance to evaluation
	_ = os.WriteFile(filepath.Join(proj, "docs", "DESIGN.md"), []byte("# Design\n4 regions.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "ARCHITECTURE.md"), []byte("# Arch\nGo binary.\n"), 0o644)
	if _, err := TransitionMode(proj, "evaluation", false); err != nil {
		t.Fatalf("expected transition to evaluation to succeed, got: %v", err)
	}

	// 4. Evaluation -> launch blocked if AUDIT.md has open Critical
	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "EVAL_REPORT.md"), []byte("# Eval\nPassed beta.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "AUDIT.md"), []byte("# Audit\n- [CRITICAL] Unmasked key\n"), 0o644)
	if _, err := TransitionMode(proj, "launch", false); err == nil {
		t.Fatalf("expected evaluation exit gate to block on Critical audit finding")
	}

	// 5. Loop back to tinkering is allowed without force
	if _, err := TransitionMode(proj, "tinkering", false); err != nil {
		t.Fatalf("expected loop-back to tinkering to succeed: %v", err)
	}
}

func TestScrubNamesAuditAndSecrets(t *testing.T) {
	proj := setupStateWorkspace(t)
	_ = os.WriteFile(filepath.Join(proj, "docs", "PRD.md"), []byte("# PRD\nSusu and Tejas scoped this.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "AUDIT.md"), []byte("# Leak\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "API.md"), []byte("# API\nkey=sk-1234567890abcdef1234\nSTITCH_API_KEY=stitch_secret_987654\nFIRECRAWL_API_KEY=fc-abcdef1234567890abcd\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "demo.mp4"), []byte("fakevideo"), 0o644)

	res, err := Scrub(proj, models.DefaultAgents())
	if err != nil {
		t.Fatalf("Scrub failed: %v", err)
	}
	if res.NamesReplaced != 2 {
		t.Errorf("expected 2 names replaced, got %d", res.NamesReplaced)
	}
	if !res.AuditBlocked {
		t.Errorf("expected AuditBlocked=true when docs/AUDIT.md exists")
	}
	if len(res.SecretsFound) != 3 {
		t.Errorf("expected 3 masked secrets (sk-, STITCH_API_KEY, FIRECRAWL_API_KEY), got %+v", res.SecretsFound)
	}
	if len(res.MediaFiles) != 1 || res.MediaFiles[0] != "docs/demo.mp4" {
		t.Errorf("expected MediaFiles=[docs/demo.mp4], got %+v", res.MediaFiles)
	}
}

func TestScrubDetectsTrackedInstructionLeaks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(tmp, func(p string, d os.DirEntry, err error) error {
			if err == nil {
				_ = os.Chmod(p, 0o777)
			}
			return nil
		})
	})
	if err := os.MkdirAll(filepath.Join(tmp, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "AGENTS.md"), []byte("# Agents: Rit and Susu\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", tmp, "init").Run(); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", tmp, "add", "AGENTS.md").Run(); err != nil {
		t.Fatal(err)
	}

	res, err := Scrub(tmp, models.DefaultAgents())
	if err != nil {
		t.Fatalf("Scrub failed: %v", err)
	}
	if len(res.InstructionLeaks) != 1 || res.InstructionLeaks[0] != "AGENTS.md" {
		t.Errorf("expected InstructionLeaks=[AGENTS.md], got %+v", res.InstructionLeaks)
	}
}

func TestSetPhaseAtomicSyncAndGateEnforcement(t *testing.T) {
	proj := setupStateWorkspace(t)

	// Invalid phase numbers must fail
	for _, bad := range []int{0, 8, -1} {
		if _, err := SetPhase(proj, bad, true); err == nil {
			t.Fatalf("expected SetPhase(%d) to fail", bad)
		}
	}

	// Seed custom notes in Active_Context.md before SetPhase
	activeCtxPath := filepath.Join(proj, ".kora", "vdocs", "Active_Context.md")
	initialCtx := "# Active Context\n\n- **Studio**: `kora`\n- **Active Lead**: Rit (CEO)\n- **Current Phase**: Phase 1 — Discovery\n\n## Custom Notes\n- Keep latency < 100ms.\n- Do not delete this reminder.\n"
	if err := os.WriteFile(activeCtxPath, []byte(initialCtx), 0o644); err != nil {
		t.Fatal(err)
	}

	// Phase 1 -> Phase 2 blocked without roundtable exit gate artifacts
	if _, err := SetPhase(proj, 2, false); err == nil {
		t.Fatalf("expected SetPhase(2, false) to block without PRD/SECURITY/BUDGET")
	}

	// Populate roundtable gate artifacts and advance 1 -> 2
	_ = os.WriteFile(filepath.Join(proj, "docs", "PRD.md"), []byte("# PRD\nReal scope.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "SECURITY.md"), []byte("# Security\nRed lines.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "BUDGET.md"), []byte("# Budget\n$0 cap.\n"), 0o644)

	// Multi-mode jump 1 -> 5 must still block on tinkering exit gate
	if _, err := SetPhase(proj, 5, false); err == nil {
		t.Fatalf("expected multi-mode jump 1 -> 5 to enforce tinkering exit gate")
	}

	res2, err := SetPhase(proj, 2, false)
	if err != nil {
		t.Fatalf("SetPhase(2) failed: %v", err)
	}
	if res2.ToPhase != 2 || res2.ToMode != "tinkering" || res2.Lead != "Isha" {
		t.Fatalf("unexpected PhaseResult for phase 2: %+v", res2)
	}

	// Advance within tinkering (2 -> 3 -> 4) without needing tinkering exit gate
	res3, err := SetPhase(proj, 3, false)
	if err != nil {
		t.Fatalf("SetPhase(3) failed: %v", err)
	}
	if res3.ToPhase != 3 || res3.ToMode != "tinkering" || res3.Lead != "Prash" {
		t.Fatalf("unexpected PhaseResult for phase 3: %+v", res3)
	}
	if _, err := SetPhase(proj, 4, false); err != nil {
		t.Fatalf("SetPhase(4) failed: %v", err)
	}

	// Populate tinkering & evaluation docs and step through 5, 6, 7
	_ = os.WriteFile(filepath.Join(proj, "docs", "DESIGN.md"), []byte("# Design\nApproved.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, "docs", "ARCHITECTURE.md"), []byte("# Arch\nApproved.\n"), 0o644)
	if _, err := SetPhase(proj, 5, false); err != nil {
		t.Fatalf("SetPhase(5) failed: %v", err)
	}

	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "EVAL_REPORT.md"), []byte("# Eval\nAll green.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, ".kora", "vdocs", "AUDIT.md"), []byte("# Audit\nVerdict: PASS\n"), 0o644)
	if _, err := SetPhase(proj, 6, false); err != nil {
		t.Fatalf("SetPhase(6) failed: %v", err)
	}
	if _, err := SetPhase(proj, 7, false); err != nil {
		t.Fatalf("SetPhase(7) failed: %v", err)
	}

	// Verify PROJECT_STATE.json synced to phase 7 / launch
	stRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st models.ProjectState
	if err := json.Unmarshal(stRaw, &st); err != nil {
		t.Fatal(err)
	}
	if st.CurrentPhase != 7 || st.ActiveMode != "launch" {
		t.Errorf("expected phase=7 active_mode=launch, got phase=%d active_mode=%q", st.CurrentPhase, st.ActiveMode)
	}

	// Verify PHASES.md has [DONE] for 1..6 and [ACTIVE] for 7
	phasesRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "vdocs", "PHASES.md"))
	if err != nil {
		t.Fatal(err)
	}
	phasesStr := string(phasesRaw)
	if !strings.Contains(phasesStr, "| 1 | Discovery & Roundtable | `roundtable` | Susu | `war_room` | [DONE] |") {
		t.Errorf("expected Phase 1 [DONE] in PHASES.md, got:\n%s", phasesStr)
	}
	if !strings.Contains(phasesStr, "| 7 | Growth, GTM & Retro | `launch` | Hritik | `mission_control` | [ACTIVE] |") {
		t.Errorf("expected Phase 7 [ACTIVE] in PHASES.md, got:\n%s", phasesStr)
	}

	// Verify Active_Context.md updated metadata AND preserved custom notes
	ctxRaw, err := os.ReadFile(activeCtxPath)
	if err != nil {
		t.Fatal(err)
	}
	ctxStr := string(ctxRaw)
	if !strings.Contains(ctxStr, "Phase 7 — Growth, GTM & Retro") || !strings.Contains(ctxStr, "**Active Lead**: Hritik") {
		t.Errorf("expected Active_Context.md to reflect Phase 7 and Hritik, got:\n%s", ctxStr)
	}
	if !strings.Contains(ctxStr, "## Custom Notes\n- Keep latency < 100ms.\n- Do not delete this reminder.") {
		t.Errorf("expected custom notes to be preserved in Active_Context.md, got:\n%s", ctxStr)
	}

	// Verify events.jsonl recorded valid mode_changed and handoff events
	evRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(evRaw)), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 phase events, got %d:\n%s", len(lines), string(evRaw))
	}
	sawModeChanged := false
	sawHandoff := false
	for _, line := range lines {
		var ev models.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("invalid event JSON %q: %v", line, err)
		}
		if !models.IsValidEventKind(ev.Kind) {
			t.Errorf("invalid event kind %q", ev.Kind)
		}
		if ev.Kind == "mode_changed" {
			sawModeChanged = true
		}
		if ev.Kind == "handoff" {
			sawHandoff = true
		}
	}
	if !sawModeChanged || !sawHandoff {
		t.Errorf("expected both mode_changed and handoff events, got mode_changed=%v handoff=%v", sawModeChanged, sawHandoff)
	}
}

func TestDefaultRoutingConfigChainOfCommandSymmetry(t *testing.T) {
	cfg := models.DefaultRoutingConfig()
	if cfg.SchemaVersion != "3.0" {
		t.Errorf("expected schema_version 3.0, got %q", cfg.SchemaVersion)
	}
	expectedEsc := []string{"specialist", "department_lead", "disha", "rit"}
	if len(cfg.EscalationPath) != len(expectedEsc) {
		t.Fatalf("expected escalation_path %v, got %v", expectedEsc, cfg.EscalationPath)
	}
	for i := range expectedEsc {
		if cfg.EscalationPath[i] != expectedEsc[i] {
			t.Errorf("escalation_path[%d] = %q, want %q", i, cfg.EscalationPath[i], expectedEsc[i])
		}
	}

	// Verify every default agent is represented in ChainOfCommand
	for _, a := range models.DefaultAgents() {
		if _, ok := cfg.ChainOfCommand[a.ID]; !ok {
			t.Errorf("agent %q missing from DefaultRoutingConfig().ChainOfCommand", a.ID)
		}
	}

	// Verify bidirectional Lead <-> Reports symmetry
	for id, node := range cfg.ChainOfCommand {
		if node.Lead != "" {
			leadNode, ok := cfg.ChainOfCommand[node.Lead]
			if !ok {
				t.Errorf("%s references unknown lead %q", id, node.Lead)
				continue
			}
			found := false
			for _, rep := range leadNode.Reports {
				if rep == id {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("asymmetry: %s has lead=%q, but %q.Reports (%v) does not contain %s", id, node.Lead, node.Lead, leadNode.Reports, id)
			}
		}
		for _, rep := range node.Reports {
			repNode, ok := cfg.ChainOfCommand[rep]
			if !ok {
				t.Errorf("%s lists unknown report %q", id, rep)
				continue
			}
			if repNode.Lead != id {
				t.Errorf("asymmetry: %s lists report %q, but %s.Lead = %q (want %q)", id, rep, rep, repNode.Lead, id)
			}
		}
	}

	// Verify specific required links (hritik <-> deven, rit -> leads)
	hritik, ok := cfg.ChainOfCommand["hritik"]
	if !ok || hritik.Tier != "department_lead" || len(hritik.Reports) != 1 || hritik.Reports[0] != "deven" {
		t.Errorf("expected hritik department_lead with reports [deven], got %+v", hritik)
	}
	if deven := cfg.ChainOfCommand["deven"]; deven.Lead != "hritik" || deven.Tier != "specialist" {
		t.Errorf("expected deven specialist with lead hritik, got %+v", deven)
	}
	rit := cfg.ChainOfCommand["rit"]
	if rit.Tier != "executive" || rit.Lead != "" {
		t.Errorf("expected rit executive with no lead, got %+v", rit)
	}
	for _, expectedLead := range []string{"susu", "isha", "prash", "shardy", "raj", "disha", "prem", "hritik"} {
		found := false
		for _, r := range rit.Reports {
			if r == expectedLead {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected rit.Reports to contain %q, got %v", expectedLead, rit.Reports)
		}
	}

	// Verify valid event kinds
	for _, k := range []string{"brief", "handoff", "escalation", "veto", "signoff", "dispatch", "artifact_ready", "tool_blocked", "mode_changed", "hired", "fired"} {
		if !models.IsValidEventKind(k) {
			t.Errorf("expected %q to be a valid event kind", k)
		}
	}
	if models.IsValidEventKind("bogus_kind") {
		t.Errorf("expected bogus_kind to be invalid")
	}
}

func TestStateBackedBySQLiteStore(t *testing.T) {
	proj := setupStateWorkspace(t)

	if _, err := TransitionMode(proj, "tinkering", true); err != nil {
		t.Fatalf("TransitionMode failed: %v", err)
	}
	if _, err := SetPhase(proj, 3, true); err != nil {
		t.Fatalf("SetPhase failed: %v", err)
	}

	st, ver, err := GetProjectState(proj)
	if err != nil {
		t.Fatalf("GetProjectState failed: %v", err)
	}
	if ver < 3 {
		t.Fatalf("expected SQLite OCC version >= 3 after seed + 2 updates, got %d", ver)
	}
	if st.CurrentPhase != 3 || st.ActiveMode != "tinkering" {
		t.Fatalf("expected phase=3 active_mode=tinkering, got phase=%d active_mode=%q", st.CurrentPhase, st.ActiveMode)
	}

	events, err := ListEventsSince(proj, 0, 10)
	if err != nil {
		t.Fatalf("ListEventsSince failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 SQLite events, got %d", len(events))
	}
}

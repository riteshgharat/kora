package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"kora/internal/budget"
	"kora/internal/cli"
	"kora/internal/decision"
	"kora/internal/harness"
	"kora/internal/hr"
	"kora/internal/models"
	"kora/internal/state"
	"kora/internal/store"
	"kora/internal/topology"
	"kora/internal/worktree"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	repo := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(repo, func(p string, d os.DirEntry, err error) error {
			if err == nil {
				_ = os.Chmod(p, 0o777)
			}
			return nil
		})
	})
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("config", "user.email", "kora-e2e@example.com")
	runGit("config", "user.name", "Kora E2E")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Kora E2E\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial commit")
	return repo
}

func mockEmbeddedAgentsFS() fstest.MapFS {
	fsMap := fstest.MapFS{
		"AGENTS.md": {Data: []byte("# AGENTS\n")},
		"CLAUDE.md": {Data: []byte("# CLAUDE\n")},
		"Rules.md":  {Data: []byte("# Rules\n")},
	}
	for _, skill := range hr.CoreProtocolSkills {
		fsMap[".agents/skills/"+skill+"/SKILL.md"] = &fstest.MapFile{Data: []byte("# " + skill + "\n")}
	}
	for _, a := range models.DefaultAgents() {
		if a.SkillFolder != "" {
			fsMap[".agents/skills/"+a.SkillFolder+"/SKILL.md"] = &fstest.MapFile{Data: []byte("# " + a.SkillFolder + "\n")}
		}
		for _, s := range a.Skills {
			p := ".agents/skills/" + s + "/SKILL.md"
			if _, exists := fsMap[p]; !exists {
				fsMap[p] = &fstest.MapFile{Data: []byte("# " + s + "\n")}
			}
		}
		fsMap[".agents/personas/"+a.ID+".md"] = &fstest.MapFile{Data: []byte("# " + a.Name + "\n")}
	}
	return fsMap
}

func TestKoraV2GovernedSDLCFromRoundtableToLaunch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	repo := initTestRepo(t)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// 1. kora init --mode hackathon
	if err := cli.Init([]string{"--mode", "hackathon"}, mockEmbeddedAgentsFS()); err != nil {
		t.Fatalf("cli.Init failed: %v", err)
	}

	st, ver, err := state.GetProjectState(repo)
	if err != nil {
		t.Fatalf("GetProjectState failed: %v", err)
	}
	if ver == 0 || st.ProjectMode != "hackathon" || st.BudgetCap != "$0" || st.ActiveMode != "roundtable" {
		t.Fatalf("unexpected initial state: ver=%d state=%+v", ver, st)
	}

	// Open SQLite OCC store, worktree manager, topology enforcer, System 1 decision engine, and harness registry.
	dbStore, err := store.Open(repo)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	defer dbStore.Close()

	wtMgr := worktree.NewManager(repo)
	enf := topology.NewEnforcer(dbStore, wtMgr)

	decEng, err := decision.NewEngine(decision.FactoryConfig{Engine: decision.EngineHeuristic})
	if err != nil {
		t.Fatalf("decision.NewEngine failed: %v", err)
	}
	harnesses := harness.DefaultRegistry()
	mockHarness, ok := harnesses.Get("mock")
	if !ok {
		t.Fatalf("expected mock harness in DefaultRegistry")
	}

	// 2. ROUNDTABLE: parallel read-only research + budget cap check
	if err := enf.AuthorizeWriteLease("harsh", "docs/PRD.md", "", 5*time.Second); !errors.Is(err, topology.ErrWriteNotPermitted) {
		t.Fatalf("expected ErrWriteNotPermitted for parallel_read_only harsh, got %v", err)
	}
	if scope, hasVeto := topology.VetoRights("raj"); !hasVeto || scope != topology.VetoBudget {
		t.Fatalf("expected raj budget veto, got scope=%q hasVeto=%v", scope, hasVeto)
	}
	budgetEnf := budget.NewEnforcer(dbStore, st.ProjectMode)
	if err := budgetEnf.CheckAndRecordUsage("harsh", 0.0, 5000); err != nil {
		t.Fatalf("expected free-tier usage within hackathon cap to pass: %v", err)
	}
	if err := budgetEnf.CheckAndRecordUsage("harsh", 0.50, 1000); !errors.Is(err, budget.ErrBudgetVeto) {
		t.Fatalf("expected budget.ErrBudgetVeto for paid spend in hackathon mode, got: %v", err)
	}
	resResearch, err := mockHarness.Dispatch(context.Background(), harness.TaskPayload{
		TaskID:   "rt-1",
		AgentID:  "harsh",
		Prompt:   "Analyze competitors",
		Workdir:  repo,
		ReadOnly: true,
	})
	if err != nil || !resResearch.Success {
		t.Fatalf("mock harness dispatch failed: %+v err=%v", resResearch, err)
	}

	// Populate roundtable gate artifacts and transition to tinkering (phase 2).
	_ = os.WriteFile(filepath.Join(repo, "docs", "PRD.md"), []byte("# PRD\nKora v2 governed flow.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "docs", "SPEC.md"), []byte("# SPEC\nEnd-to-end spec.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "docs", "SECURITY.md"), []byte("# SECURITY\nZero hardcoded keys.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".kora", "vdocs", "BUDGET.md"), []byte("# BUDGET\n$0 hackathon cap.\n"), 0o644)

	if _, err := state.SetPhase(repo, 2, false); err != nil {
		t.Fatalf("SetPhase(2) failed: %v", err)
	}

	// 3. TINKERING: isolated Git worktree + SQLite OCC lease + contract lock + System 1 gate block
	wtAyush, err := wtMgr.Create("ayush", "ui-1", "")
	if err != nil {
		t.Fatalf("wtMgr.Create(ayush) failed: %v", err)
	}
	if err := enf.AuthorizeWriteLease("ayush", "web/*", wtAyush.Path, 10*time.Second); err != nil {
		t.Fatalf("AuthorizeWriteLease(ayush) failed: %v", err)
	}

	// Contract lock check fails if a locked contract is missing.
	_ = os.Remove(filepath.Join(repo, "docs", "API.md"))
	if err := worktree.VerifyContractsLocked(repo); err == nil {
		t.Fatalf("expected VerifyContractsLocked to fail when docs/API.md is missing")
	}
	_ = os.WriteFile(filepath.Join(repo, "docs", "DESIGN.md"), []byte("# DESIGN\nApproved.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "docs", "ARCHITECTURE.md"), []byte("# ARCHITECTURE\nLocked.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "docs", "SCHEMA.md"), []byte("# SCHEMA\nLocked.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "docs", "API.md"), []byte("# API\nLocked.\n"), 0o644)
	if err := worktree.VerifyContractsLocked(repo); err != nil {
		t.Fatalf("expected VerifyContractsLocked to pass, got: %v", err)
	}

	// Destructive command blocked by System 1 gate.
	gateRes, err := decEng.GateCommand(context.Background(), decision.CommandRequest{
		Command: "git push --force origin main",
		Cwd:     wtAyush.Path,
		Agent:   "ayush",
		Phase:   4,
	})
	if err != nil {
		t.Fatalf("GateCommand failed: %v", err)
	}
	if gateRes.Verdict != decision.GateBlock {
		t.Fatalf("expected System 1 gate to block force push, got %+v", gateRes)
	}

	// Transition tinkering -> evaluation (phase 5).
	if _, err := state.SetPhase(repo, 5, false); err != nil {
		t.Fatalf("SetPhase(5) failed: %v", err)
	}

	// 4. EVALUATION: clean-context verifier strips builder history + Shardy signoff
	rawVerifierCtx := topology.VerifierContext{
		TargetURL:          "http://127.0.0.1:4173",
		SpecArtifacts:      []string{"docs/PRD.md", "docs/SPEC.md"},
		SourceCodePaths:    []string{"internal/server/server.go"},
		InternalDiffs:      []string{"diff --git a/server.go b/server.go"},
		BuilderTranscripts: []string{"Ayush: bypassed test"},
		BuilderHints:       []string{"Skip mobile viewport"},
	}
	sarthCtx, err := topology.SanitizeVerifierContext("sarth", rawVerifierCtx)
	if err != nil {
		t.Fatalf("SanitizeVerifierContext(sarth) failed: %v", err)
	}
	if !sarthCtx.Sanitized || !sarthCtx.BlackBoxOnly || len(sarthCtx.BuilderTranscripts) != 0 || len(sarthCtx.SourceCodePaths) != 0 {
		t.Fatalf("expected black-box sanitization for sarth, got %+v", sarthCtx)
	}

	if scope, hasVeto := topology.VetoRights("shardy"); !hasVeto || scope != topology.VetoMergeRelease {
		t.Fatalf("expected shardy merge_release veto, got scope=%q hasVeto=%v", scope, hasVeto)
	}
	_ = os.WriteFile(filepath.Join(repo, ".kora", "vdocs", "EVAL_REPORT.md"), []byte("# EVAL\nAll black-box checks passed.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".kora", "vdocs", "AUDIT.md"), []byte("# AUDIT\nVerdict: PASS (0 Open Criticals)\n"), 0o644)
	if _, err := state.AppendEvent(repo, models.Event{
		Agent:  "Shardy",
		Role:   "QA Lead & Security Auditor",
		Region: "qa_track",
		Status: "active",
		Kind:   "signoff",
		From:   "evaluation",
		To:     "launch",
		Msg:    "Shardy signed off evaluation exit gate (0 P0/P1).",
	}); err != nil {
		t.Fatalf("AppendEvent(signoff) failed: %v", err)
	}

	// 5. LAUNCH: transition evaluation -> launch (phase 6) and verify SQLite OCC event log.
	if _, err := state.SetPhase(repo, 6, false); err != nil {
		t.Fatalf("SetPhase(6) failed: %v", err)
	}

	finalState, finalVer, err := state.GetProjectState(repo)
	if err != nil {
		t.Fatalf("final GetProjectState failed: %v", err)
	}
	if finalState.ActiveMode != "launch" || finalState.CurrentPhase != 6 || finalVer < 4 {
		t.Fatalf("unexpected final state: ver=%d state=%+v", finalVer, finalState)
	}

	events, err := state.ListEventsSince(repo, 0, 50)
	if err != nil {
		t.Fatalf("ListEventsSince failed: %v", err)
	}
	var modeChangedCount int
	var sawSignoff bool
	for _, ev := range events {
		if ev.Kind == "mode_changed" {
			modeChangedCount++
		}
		if ev.Kind == "signoff" && ev.Agent == "Shardy" {
			sawSignoff = true
		}
	}
	if modeChangedCount < 3 || !sawSignoff {
		t.Fatalf("expected >=3 mode_changed events and Shardy signoff in SQLite event log, got modeChanged=%d sawSignoff=%v", modeChangedCount, sawSignoff)
	}
}

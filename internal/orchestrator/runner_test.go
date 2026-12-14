package orchestrator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kora/internal/decision"
	"kora/internal/harness"
	"kora/internal/models"
	"kora/internal/store"
	"kora/internal/telemetry"
)

func initGitRepo(t *testing.T) string {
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
	runGit("config", "user.email", "kora-orch@example.com")
	runGit("config", "user.name", "Kora Orchestrator")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Kora\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")
	return repo
}

func TestRunRejectsEmptyPRDStubWithRunError(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Write an unmodified empty template stub.
	_ = os.WriteFile(filepath.Join(repo, "docs", "PRD.md"), []byte("# PRD\n\n> Owner: PM\n\n## 1. Problem\n"), 0o644)

	reg := harness.NewRegistry()
	reg.Register(&harness.MockAdapter{
		Handler: func(_ context.Context, p harness.TaskPayload) (harness.TaskResult, error) {
			return harness.TaskResult{Harness: "mock", Success: true, Output: "did not populate PRD"}, nil
		},
	})

	_, err := Run(context.Background(), RunConfig{
		Prompt:          "Build a habit tracker",
		HarnessName:     "mock",
		Mode:            "hackathon",
		RepoRoot:        repo,
		HarnessRegistry: reg,
		DecisionEngine:  &decision.LocalHeuristicEngine{},
	})
	if err == nil || !strings.Contains(err.Error(), "stub") {
		t.Fatalf("expected Run to fail on empty PRD stub, got: %v", err)
	}

	dbStore, serr := store.Open(repo)
	if serr != nil {
		t.Fatal(serr)
	}
	defer dbStore.Close()

	runID, lerr := telemetry.LatestRunID(repo, dbStore)
	if lerr != nil {
		t.Fatalf("LatestRunID failed: %v", lerr)
	}
	traces, terr := telemetry.ListTracesByRun(dbStore, runID)
	if terr != nil {
		t.Fatalf("ListTracesByRun failed: %v", terr)
	}
	sawRunError := false
	for _, tr := range traces {
		if tr.AGUIType == telemetry.EventRunError {
			sawRunError = true
		}
	}
	if !sawRunError {
		t.Fatalf("expected RUN_ERROR trace event on empty PRD stub, got %+v", traces)
	}
}

func TestRunFull4StagePipelineWritesTracesAndScrubsSecrets(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "AIzaFakeSecretKeyForTest12345")
	repo := initGitRepo(t)

	reg := harness.NewRegistry()
	reg.Register(&harness.MockAdapter{
		Handler: func(_ context.Context, p harness.TaskPayload) (harness.TaskResult, error) {
			switch p.Stage {
			case "roundtable":
				_ = os.WriteFile(filepath.Join(repo, "docs", "PRD.md"), []byte("# PRD\nUsers track daily habits with streaks and reminders.\n"), 0o644)
				_ = os.WriteFile(filepath.Join(repo, "docs", "SPEC.md"), []byte("# SPEC\nCLI and SQLite persistence with streak calculations.\n"), 0o644)
				_ = os.WriteFile(filepath.Join(repo, "docs", "SECURITY.md"), []byte("# SECURITY\nNo plaintext secrets in docs.\n"), 0o644)
				_ = os.WriteFile(filepath.Join(repo, ".kora", "vdocs", "BUDGET.md"), []byte("# BUDGET\n$0 hackathon cap enforced.\n"), 0o644)
			case "tinkering":
				if p.AgentID == "prash" {
					_ = os.WriteFile(filepath.Join(repo, "docs", "DESIGN.md"), []byte("# DESIGN\nMinimalist high-contrast layout with keyboard nav.\n"), 0o644)
					_ = os.WriteFile(filepath.Join(repo, "docs", "ARCHITECTURE.md"), []byte("# ARCHITECTURE\nGo binary backed by SQLite OCC and worktrees.\n"), 0o644)
				}
			case "evaluation":
				_ = os.WriteFile(filepath.Join(repo, ".kora", "vdocs", "EVAL_REPORT.md"), []byte("# EVAL\nAll alpha and black-box beta checks passed.\n"), 0o644)
			}
			// Emit a structured JSON tool frame + a secret leak in stdout to verify scrubbing.
			out := `{"type":"TOOL_CALL_START","tool":"read_file","message":"reading docs"}` + "\n" +
				"GEMINI_API_KEY=AIzaFakeSecretKeyForTest12345 Authorization: Bearer super-secret-jwt-token\n"
			return harness.TaskResult{Harness: "mock", Success: true, Output: out}, nil
		},
	})

	res, err := Run(context.Background(), RunConfig{
		Prompt:          "Build a habit tracker",
		HarnessName:     "mock",
		Mode:            "hackathon",
		RepoRoot:        repo,
		HarnessRegistry: reg,
		DecisionEngine:  &decision.LocalHeuristicEngine{},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.FinalStage != "launch" || res.TracesCount == 0 {
		t.Fatalf("unexpected RunResult: %+v", res)
	}

	dbStore, err := store.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer dbStore.Close()

	dbTraces, err := telemetry.ListTracesByRun(dbStore, res.RunID)
	if err != nil {
		t.Fatalf("ListTracesByRun failed: %v", err)
	}
	fileTraces, err := telemetry.ListTracesFromFile(repo, res.RunID)
	if err != nil {
		t.Fatalf("ListTracesFromFile failed: %v", err)
	}
	if len(dbTraces) == 0 || len(dbTraces) != len(fileTraces) {
		t.Fatalf("expected matching SQLite (%d) and trace.jsonl (%d) counts", len(dbTraces), len(fileTraces))
	}

	seenTypes := map[string]bool{}
	for _, tr := range dbTraces {
		seenTypes[tr.AGUIType] = true
		if strings.Contains(tr.Message, "AIzaFakeSecretKeyForTest12345") || strings.Contains(tr.Message, "super-secret-jwt-token") {
			t.Fatalf("secret leaked in trace message: %s", tr.Message)
		}
	}
	for _, required := range []string{
		telemetry.EventRunStarted,
		telemetry.EventStepStarted,
		telemetry.EventToolCallStart,
		telemetry.EventTextMessageContent,
		telemetry.EventGateDecision,
		telemetry.EventArtifactVerified,
		telemetry.EventStateDelta,
		telemetry.EventStepFinished,
		telemetry.EventRunFinished,
	} {
		if !seenTypes[required] {
			t.Errorf("expected AG-UI event type %s in trace log", required)
		}
	}

	rawTrace, err := os.ReadFile(res.TracePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawTrace), "AIzaFakeSecretKeyForTest12345") || strings.Contains(string(rawTrace), "super-secret-jwt-token") {
		t.Fatalf("trace.jsonl leaked raw secrets")
	}

	// Verify final SQLite OCC state is in launch.
	st, _, err := dbStore.GetProjectState()
	if err != nil {
		t.Fatal(err)
	}
	if st.ActiveMode != models.DefaultRoutingConfig().ModeOrder[3] {
		t.Fatalf("expected active_mode=launch, got %q", st.ActiveMode)
	}
}

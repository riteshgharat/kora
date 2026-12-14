package topology

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"kora/internal/models"
	"kora/internal/store"
	"kora/internal/worktree"
)

func initGitRepoForTopology(t *testing.T) string {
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
	runGit("config", "user.email", "kora@example.com")
	runGit("config", "user.name", "Kora Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Kora\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	return repo
}

func TestAll20PersonasMappedAndConsistentWithModels(t *testing.T) {
	policies := CanonicalPolicies()
	if len(policies) != 20 {
		t.Fatalf("expected 20 canonical policies, got %d", len(policies))
	}

	defaults := models.DefaultAgents()
	if len(defaults) != 20 {
		t.Fatalf("expected 20 default agents, got %d", len(defaults))
	}

	for _, a := range defaults {
		p, ok := PolicyFor(a.ID)
		if !ok {
			t.Errorf("agent %q missing from CanonicalPolicies", a.ID)
			continue
		}
		if a.Topology != p.Topology {
			t.Errorf("agent %q models.Topology=%q != topology.PolicyFor=%q", a.ID, a.Topology, p.Topology)
		}
		if a.ReportsTo != p.ReportsTo {
			t.Errorf("agent %q models.ReportsTo=%q != topology.PolicyFor=%q", a.ID, a.ReportsTo, p.ReportsTo)
		}
		if a.ID == "sarth" && (!p.BlackBoxOnly || !a.BlackBoxOnly) {
			t.Errorf("sarth must enforce BlackBoxOnly=true")
		}
	}

	if scope, ok := VetoRights("raj"); !ok || scope != VetoBudget {
		t.Errorf("expected raj budget veto, got scope=%q ok=%v", scope, ok)
	}
	if scope, ok := VetoRights("shardy"); !ok || scope != VetoMergeRelease {
		t.Errorf("expected shardy merge_release veto, got scope=%q ok=%v", scope, ok)
	}
	if _, ok := VetoRights("ayush"); ok {
		t.Errorf("ayush should not hold a veto")
	}
}

func TestTopologyEnforcementReadOnlyWorktreeAndLeases(t *testing.T) {
	repo := initGitRepoForTopology(t)
	st, err := store.Open(repo)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	defer st.Close()

	mgr := worktree.NewManager(repo)
	enf := NewEnforcer(st, mgr)

	// 1. parallel_read_only rejects any write-lease request.
	for _, ro := range []string{"harsh", "susu", "hritik", "deven"} {
		err := enf.AuthorizeWriteLease(ro, "docs/*.md", "", 5*time.Second)
		if !errors.Is(err, ErrWriteNotPermitted) {
			t.Errorf("expected ErrWriteNotPermitted for %s, got %v", ro, err)
		}
	}

	// 2. single_writer_worktree rejects writes without a dedicated Git worktree.
	err = enf.AuthorizeWriteLease("ayush", "web/*", "", 5*time.Second)
	if !errors.Is(err, ErrWorktreeRequired) {
		t.Fatalf("expected ErrWorktreeRequired for ayush without worktree, got %v", err)
	}

	// 3. Create worktree for ayush and acquire exclusive SQLite OCC lease.
	wtAyush, err := mgr.Create("ayush", "ui-1", "")
	if err != nil {
		t.Fatalf("mgr.Create(ayush) failed: %v", err)
	}
	if err := enf.AuthorizeWriteLease("ayush", "web/*", wtAyush.Path, 10*time.Second); err != nil {
		t.Fatalf("AuthorizeWriteLease(ayush) failed: %v", err)
	}

	// 4. Second builder (chetas) with its own worktree cannot acquire the same lease glob.
	wtChetas, err := mgr.Create("chetas", "api-1", "")
	if err != nil {
		t.Fatalf("mgr.Create(chetas) failed: %v", err)
	}
	err = enf.AuthorizeWriteLease("chetas", "web/*", wtChetas.Path, 10*time.Second)
	if !errors.Is(err, store.ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld for chetas on web/*, got %v", err)
	}
}

func TestCleanContextVerifierSanitization(t *testing.T) {
	rawCtx := VerifierContext{
		TargetURL:          "http://127.0.0.1:4173",
		SpecArtifacts:      []string{"docs/PRD.md", "docs/SPEC.md"},
		SourceCodePaths:    []string{"internal/server/server.go"},
		InternalDiffs:      []string{"diff --git a/server.go b/server.go"},
		BuilderTranscripts: []string{"Ayush: I skipped validation because..."},
		BuilderHints:       []string{"Don't test edge case X"},
	}

	// Vicky (clean_context_verifier, not black_box_only): strips builder transcripts/hints, keeps source paths.
	vickyCtx, err := SanitizeVerifierContext("vicky", rawCtx)
	if err != nil {
		t.Fatalf("SanitizeVerifierContext(vicky) failed: %v", err)
	}
	if !vickyCtx.Sanitized || len(vickyCtx.BuilderTranscripts) != 0 || len(vickyCtx.BuilderHints) != 0 {
		t.Fatalf("expected builder transcripts/hints stripped for vicky, got %+v", vickyCtx)
	}
	if len(vickyCtx.SourceCodePaths) != 1 {
		t.Fatalf("expected SourceCodePaths preserved for vicky, got %+v", vickyCtx.SourceCodePaths)
	}

	// Sarth (clean_context_verifier + black_box_only): strips transcripts, hints, source code, and diffs.
	sarthCtx, err := SanitizeVerifierContext("sarth", rawCtx)
	if err != nil {
		t.Fatalf("SanitizeVerifierContext(sarth) failed: %v", err)
	}
	if !sarthCtx.Sanitized || !sarthCtx.BlackBoxOnly || len(sarthCtx.SourceCodePaths) != 0 || len(sarthCtx.InternalDiffs) != 0 || len(sarthCtx.BuilderTranscripts) != 0 {
		t.Fatalf("expected full black-box sanitization for sarth, got %+v", sarthCtx)
	}
	if sarthCtx.TargetURL != "http://127.0.0.1:4173" {
		t.Fatalf("expected TargetURL preserved for sarth, got %q", sarthCtx.TargetURL)
	}
}

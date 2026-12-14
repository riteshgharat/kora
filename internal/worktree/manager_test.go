package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestGitRepo(t *testing.T) string {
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
	runGit("commit", "-m", "initial commit")
	return repo
}

func TestWorktreeCreateListRemoveAndContracts(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(repo)

	// VerifyContractsLocked fails when docs/ARCHITECTURE.md, SCHEMA.md, API.md are missing.
	if err := VerifyContractsLocked(repo); err == nil {
		t.Fatalf("expected VerifyContractsLocked to fail when contract docs are missing")
	}

	// Create a worktree for ayush.
	wt, err := mgr.Create("ayush", "task-101", "")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if !strings.Contains(filepath.ToSlash(wt.Path), "/.kora/worktrees/ayush-task-101") {
		t.Errorf("unexpected worktree path: %s", wt.Path)
	}
	if wt.Branch != "kora/ayush/task-101" {
		t.Errorf("unexpected worktree branch: %s", wt.Branch)
	}
	if _, err := os.Stat(filepath.Join(wt.Path, "README.md")); err != nil {
		t.Errorf("expected README.md in worktree: %v", err)
	}

	// List should include the main repo and ayush's worktree.
	list, err := mgr.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	found := false
	for _, item := range list {
		if item.AgentID == "ayush" && item.TaskID == "task-101" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected ayush-task-101 in worktree list, got %+v", list)
	}

	// Remove worktree cleanly.
	if err := mgr.Remove(wt.Path, true); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if _, err := os.Stat(wt.Path); !os.IsNotExist(err) {
		t.Errorf("expected worktree dir %s to be removed", wt.Path)
	}

	// Populate locked contracts and verify VerifyContractsLocked passes.
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ARCHITECTURE.md", "SCHEMA.md", "API.md"} {
		if err := os.WriteFile(filepath.Join(repo, "docs", name), []byte("# "+name+"\nLocked.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := VerifyContractsLocked(repo); err != nil {
		t.Fatalf("expected VerifyContractsLocked to pass, got: %v", err)
	}
}

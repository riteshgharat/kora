package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"kora/internal/models"
)

var safeSlugRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// WorktreeInfo describes one Git worktree managed by Kora.
type WorktreeInfo struct {
	AgentID    string `json:"agent_id,omitempty"`
	TaskID     string `json:"task_id,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Path       string `json:"path"`
	HeadCommit string `json:"head_commit,omitempty"`
}

// Manager creates, lists, removes, and validates isolated Git worktrees under .kora/worktrees/.
type Manager struct {
	repoRoot string
}

// NewManager returns a worktree Manager rooted at repoRoot.
func NewManager(repoRoot string) *Manager {
	return &Manager{repoRoot: repoRoot}
}

// Create provisions an isolated Git worktree at .kora/worktrees/<agentID>-<taskID>
// on branch kora/<agentID>/<taskID>.
func (m *Manager) Create(agentID, taskID, baseBranch string) (WorktreeInfo, error) {
	agentID = strings.TrimSpace(agentID)
	taskID = strings.TrimSpace(taskID)
	baseBranch = strings.TrimSpace(baseBranch)

	if !safeSlugRe.MatchString(agentID) {
		return WorktreeInfo{}, fmt.Errorf("invalid agentID %q", agentID)
	}
	if !safeSlugRe.MatchString(taskID) {
		return WorktreeInfo{}, fmt.Errorf("invalid taskID %q", taskID)
	}
	if baseBranch == "" {
		baseBranch = "HEAD"
	}

	worktreesRoot := filepath.Join(models.ResolveWriteStateDir(m.repoRoot), "worktrees")
	if err := os.MkdirAll(worktreesRoot, 0o755); err != nil {
		return WorktreeInfo{}, fmt.Errorf("create worktrees dir: %w", err)
	}

	targetPath := filepath.Join(worktreesRoot, agentID+"-"+taskID)
	branch := fmt.Sprintf("kora/%s/%s", agentID, taskID)

	cmd := exec.Command("git", "-C", m.repoRoot, "worktree", "add", "-b", branch, targetPath, baseBranch)
	if out, err := cmd.CombinedOutput(); err != nil {
		return WorktreeInfo{}, fmt.Errorf("git worktree add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	headOut, _ := exec.Command("git", "-C", targetPath, "rev-parse", "HEAD").Output()
	return WorktreeInfo{
		AgentID:    agentID,
		TaskID:     taskID,
		Branch:     branch,
		Path:       targetPath,
		HeadCommit: strings.TrimSpace(string(headOut)),
	}, nil
}

// List returns all Git worktrees registered in the repository.
func (m *Manager) List() ([]WorktreeInfo, error) {
	out, err := exec.Command("git", "-C", m.repoRoot, "worktree", "list", "--porcelain").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git worktree list failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	var list []WorktreeInfo
	var cur *WorktreeInfo
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			if cur != nil {
				list = append(list, *cur)
				cur = nil
			}
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			if cur != nil {
				list = append(list, *cur)
			}
			wtPath := strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			cur = &WorktreeInfo{Path: wtPath}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "HEAD ") {
			cur.HeadCommit = strings.TrimSpace(strings.TrimPrefix(line, "HEAD "))
		} else if strings.HasPrefix(line, "branch ") {
			b := strings.TrimSpace(strings.TrimPrefix(line, "branch "))
			b = strings.TrimPrefix(b, "refs/heads/")
			cur.Branch = b
			if strings.HasPrefix(b, "kora/") {
				parts := strings.SplitN(strings.TrimPrefix(b, "kora/"), "/", 2)
				if len(parts) == 2 {
					cur.AgentID = parts[0]
					cur.TaskID = parts[1]
				}
			}
		}
	}
	if cur != nil {
		list = append(list, *cur)
	}
	return list, nil
}

// Remove deletes a Git worktree at path.
func (m *Manager) Remove(path string, force bool) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("worktree path is required")
	}
	args := []string{"-C", m.repoRoot, "worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("git worktree remove failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// VerifyContractsLocked ensures Prash's locked architecture, schema, and API contracts
// exist and are non-empty before tinkering builder branches merge.
func VerifyContractsLocked(repoRoot string) error {
	required := []string{
		filepath.Join("docs", "ARCHITECTURE.md"),
		filepath.Join("docs", "SCHEMA.md"),
		filepath.Join("docs", "API.md"),
	}
	for _, rel := range required {
		p := filepath.Join(repoRoot, rel)
		info, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("contract lock check failed: %s missing (%w)", filepath.ToSlash(rel), err)
		}
		if info.IsDir() || info.Size() == 0 {
			return fmt.Errorf("contract lock check failed: %s is empty", filepath.ToSlash(rel))
		}
	}
	return nil
}

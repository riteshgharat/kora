package topology

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"kora/internal/store"
	"kora/internal/worktree"
)

const (
	TopologyOrchestrator         = "orchestrator"
	TopologyControlPlane         = "control_plane"
	TopologyParallelReadOnly     = "parallel_read_only"
	TopologySingleWriterWorktree = "single_writer_worktree"
	TopologyCleanContextVerifier = "clean_context_verifier"

	VetoBudget       = "budget"
	VetoMergeRelease = "merge_release"
)

var (
	// ErrUnknownAgent is returned when an agent ID is not in the 20-agent roster.
	ErrUnknownAgent = errors.New("unknown agent")
	// ErrWriteNotPermitted is returned when a read-only or verifier topology requests a write lease.
	ErrWriteNotPermitted = errors.New("write lease not permitted for agent topology")
	// ErrWorktreeRequired is returned when a single_writer_worktree agent attempts writes without a dedicated Git worktree.
	ErrWorktreeRequired = errors.New("dedicated git worktree required for single_writer_worktree")
)

// AgentPolicy defines the canonical execution topology, hierarchy, and constraints for one agent.
type AgentPolicy struct {
	AgentID      string   `json:"agent_id"`
	Topology     string   `json:"topology"`
	ReportsTo    string   `json:"reports_to,omitempty"`
	Region       string   `json:"region"`
	AllowedSDLC  []string `json:"allowed_sdlc"`
	BlackBoxOnly bool     `json:"black_box_only,omitempty"`
	VetoScope    string   `json:"veto_scope,omitempty"`
}

// VerifierContext represents the context payload passed to an agent before execution.
type VerifierContext struct {
	TargetURL          string   `json:"target_url,omitempty"`
	SpecArtifacts      []string `json:"spec_artifacts,omitempty"`
	SourceCodePaths    []string `json:"source_code_paths,omitempty"`
	InternalDiffs      []string `json:"internal_diffs,omitempty"`
	BuilderTranscripts []string `json:"builder_transcripts,omitempty"`
	BuilderHints       []string `json:"builder_hints,omitempty"`
	BlackBoxOnly       bool     `json:"black_box_only"`
	Sanitized          bool     `json:"sanitized"`
}

var canonicalPolicies = map[string]AgentPolicy{
	"rit": {
		AgentID: "rit", Topology: TopologyOrchestrator, Region: "war_room",
		AllowedSDLC: []string{"roundtable", "tinkering", "evaluation", "launch"},
	},
	"raj": {
		AgentID: "raj", Topology: TopologyCleanContextVerifier, ReportsTo: "rit", Region: "war_room",
		AllowedSDLC: []string{"roundtable", "launch"}, VetoScope: VetoBudget,
	},
	"harsh": {
		AgentID: "harsh", Topology: TopologyParallelReadOnly, ReportsTo: "rit", Region: "war_room",
		AllowedSDLC: []string{"roundtable", "tinkering", "evaluation", "launch"},
	},
	"susu": {
		AgentID: "susu", Topology: TopologyParallelReadOnly, ReportsTo: "rit", Region: "war_room",
		AllowedSDLC: []string{"roundtable", "launch"},
	},
	"disha": {
		AgentID: "disha", Topology: TopologyControlPlane, ReportsTo: "rit", Region: "lounge",
		AllowedSDLC: []string{"roundtable", "tinkering", "evaluation", "launch"},
	},
	"isha": {
		AgentID: "isha", Topology: TopologySingleWriterWorktree, ReportsTo: "rit", Region: "maker_lab",
		AllowedSDLC: []string{"roundtable", "tinkering"},
	},
	"prash": {
		AgentID: "prash", Topology: TopologySingleWriterWorktree, ReportsTo: "rit", Region: "maker_lab",
		AllowedSDLC: []string{"roundtable", "tinkering"},
	},
	"shardy": {
		AgentID: "shardy", Topology: TopologyCleanContextVerifier, ReportsTo: "rit", Region: "qa_track",
		AllowedSDLC: []string{"roundtable", "evaluation"}, VetoScope: VetoMergeRelease,
	},
	"prem": {
		AgentID: "prem", Topology: TopologySingleWriterWorktree, ReportsTo: "rit", Region: "mission_control",
		AllowedSDLC: []string{"launch"},
	},
	"hritik": {
		AgentID: "hritik", Topology: TopologyParallelReadOnly, ReportsTo: "rit", Region: "mission_control",
		AllowedSDLC: []string{"roundtable", "launch"},
	},
	"sumedh": {
		AgentID: "sumedh", Topology: TopologySingleWriterWorktree, ReportsTo: "isha", Region: "mission_control",
		AllowedSDLC: []string{"tinkering", "launch"},
	},
	"ayush": {
		AgentID: "ayush", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"chetas": {
		AgentID: "chetas", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"mohit": {
		AgentID: "mohit", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"gurya": {
		AgentID: "gurya", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"tejas": {
		AgentID: "tejas", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"vish": {
		AgentID: "vish", Topology: TopologySingleWriterWorktree, ReportsTo: "prash", Region: "maker_lab",
		AllowedSDLC: []string{"tinkering"},
	},
	"vicky": {
		AgentID: "vicky", Topology: TopologyCleanContextVerifier, ReportsTo: "shardy", Region: "qa_track",
		AllowedSDLC: []string{"evaluation"},
	},
	"sarth": {
		AgentID: "sarth", Topology: TopologyCleanContextVerifier, ReportsTo: "shardy", Region: "qa_track",
		AllowedSDLC: []string{"evaluation"}, BlackBoxOnly: true,
	},
	"deven": {
		AgentID: "deven", Topology: TopologyParallelReadOnly, ReportsTo: "hritik", Region: "mission_control",
		AllowedSDLC: []string{"launch"},
	},
}

// CanonicalPolicies returns a copy of all 20 canonical agent topology policies.
func CanonicalPolicies() map[string]AgentPolicy {
	out := make(map[string]AgentPolicy, len(canonicalPolicies))
	for k, v := range canonicalPolicies {
		out[k] = v
	}
	return out
}

// PolicyFor returns the canonical policy for agentID (case-insensitive).
func PolicyFor(agentID string) (AgentPolicy, bool) {
	p, ok := canonicalPolicies[strings.ToLower(strings.TrimSpace(agentID))]
	return p, ok
}

// VetoRights returns the veto scope ("budget" or "merge_release") and whether agentID holds a veto.
func VetoRights(agentID string) (string, bool) {
	p, ok := PolicyFor(agentID)
	if !ok || p.VetoScope == "" {
		return "", false
	}
	return p.VetoScope, true
}

// Enforcer enforces topology rules, worktree isolation, SQLite OCC leases, and clean-context verification.
type Enforcer struct {
	store     *store.Store
	worktrees *worktree.Manager
}

// NewEnforcer creates an Enforcer backed by st and wt.
func NewEnforcer(st *store.Store, wt *worktree.Manager) *Enforcer {
	return &Enforcer{store: st, worktrees: wt}
}

// AuthorizeWriteLease enforces topology write constraints and acquires an exclusive SQLite OCC lease.
func (e *Enforcer) AuthorizeWriteLease(agentID, resourceGlob, worktreePath string, ttl time.Duration) error {
	id := strings.ToLower(strings.TrimSpace(agentID))
	policy, ok := PolicyFor(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownAgent, agentID)
	}

	switch policy.Topology {
	case TopologyParallelReadOnly, TopologyCleanContextVerifier:
		return fmt.Errorf("%w: agent %s (%s)", ErrWriteNotPermitted, id, policy.Topology)
	case TopologySingleWriterWorktree:
		if strings.TrimSpace(resourceGlob) == "" {
			return fmt.Errorf("resourceGlob is required")
		}
		if err := e.verifyWorktree(id, worktreePath); err != nil {
			return err
		}
		if e.store == nil {
			return fmt.Errorf("SQLite OCC store is required to acquire lease")
		}
		return e.store.AcquireLease(resourceGlob, id, policy.Topology, ttl)
	case TopologyOrchestrator, TopologyControlPlane:
		if e.store == nil {
			return fmt.Errorf("SQLite OCC store is required to acquire lease")
		}
		return e.store.AcquireLease(resourceGlob, id, policy.Topology, ttl)
	default:
		return fmt.Errorf("%w: unknown topology %q", ErrWriteNotPermitted, policy.Topology)
	}
}

func (e *Enforcer) verifyWorktree(agentID, worktreePath string) error {
	wt := strings.TrimSpace(worktreePath)
	if wt == "" {
		return fmt.Errorf("%w: empty worktree path for %s", ErrWorktreeRequired, agentID)
	}
	cleanWT := filepath.Clean(wt)
	if !strings.Contains(filepath.ToSlash(cleanWT), "/.kora/worktrees/") {
		return fmt.Errorf("%w: %q is not under .kora/worktrees/", ErrWorktreeRequired, wt)
	}
	if e.worktrees != nil {
		list, err := e.worktrees.List()
		if err != nil {
			return err
		}
		absWT, err := filepath.Abs(cleanWT)
		if err != nil {
			absWT = cleanWT
		}
		for _, item := range list {
			itemAbs, err := filepath.Abs(item.Path)
			if err != nil {
				itemAbs = item.Path
			}
			if strings.EqualFold(itemAbs, absWT) {
				return nil
			}
		}
		return fmt.Errorf("%w: %q is not an active git worktree", ErrWorktreeRequired, wt)
	}
	return nil
}

// SanitizeVerifierContext strips builder transcripts/rationalizations for clean_context_verifier
// agents, and strips source code / internal diffs for black_box_only verifiers (Sarth).
func SanitizeVerifierContext(agentID string, input VerifierContext) (VerifierContext, error) {
	id := strings.ToLower(strings.TrimSpace(agentID))
	policy, ok := PolicyFor(id)
	if !ok {
		return VerifierContext{}, fmt.Errorf("%w: %s", ErrUnknownAgent, agentID)
	}
	out := input
	if policy.Topology == TopologyCleanContextVerifier {
		out.BuilderTranscripts = nil
		out.BuilderHints = nil
		out.Sanitized = true
	}
	if policy.BlackBoxOnly {
		out.BlackBoxOnly = true
		out.SourceCodePaths = nil
		out.InternalDiffs = nil
		out.Sanitized = true
	}
	return out, nil
}

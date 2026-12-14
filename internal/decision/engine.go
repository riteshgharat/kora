package decision

import "context"

const (
	ComplexityTrivialFix          = "trivial_fix"
	ComplexityRefactor            = "refactor"
	ComplexityArchitecturalDesign = "architectural_design"

	TierLight    = "light"
	TierStandard = "standard"
	TierHeavy    = "heavy"

	GateAllow    = "allow"
	GateBlock    = "block"
	GateEscalate = "escalate"
)

// TaskRequest describes an incoming SDLC task for System 1 routing.
type TaskRequest struct {
	Task           string   `json:"task"`
	Agent          string   `json:"agent,omitempty"`
	Phase          int      `json:"phase,omitempty"`
	AvailableTools []string `json:"available_tools,omitempty"`
}

// RouteDecision is the System 1 routing classification.
type RouteDecision struct {
	Complexity   string   `json:"complexity"` // trivial_fix | refactor | architectural_design
	PrunedTools  []string `json:"pruned_tools,omitempty"`
	TargetTier   string   `json:"target_tier"` // light | standard | heavy
	Reason       string   `json:"reason,omitempty"`
	EngineUsed   string   `json:"engine_used,omitempty"`
	FallbackUsed bool     `json:"fallback_used,omitempty"`
}

// CommandRequest describes a shell, git, or lifecycle command to gate.
type CommandRequest struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Phase   int    `json:"phase,omitempty"`
}

// GateDecision is the System 1 safety verdict.
type GateDecision struct {
	Verdict      string  `json:"verdict"` // allow | block | escalate
	Confidence   float64 `json:"confidence"`
	Reason       string  `json:"reason"`
	EngineUsed   string  `json:"engine_used,omitempty"`
	FallbackUsed bool    `json:"fallback_used,omitempty"`
}

// DiffRequest describes a code diff and changed files for PR/commit triage.
type DiffRequest struct {
	Diff         string   `json:"diff"`
	ChangedFiles []string `json:"changed_files,omitempty"`
	Contracts    []string `json:"contracts,omitempty"`
}

// TriageDecision is the System 1 PR/diff triage result.
type TriageDecision struct {
	HasTests      bool    `json:"has_tests"`
	ContractDrift bool    `json:"contract_drift"`
	RiskScore     float64 `json:"risk_score"`
	Summary       string  `json:"summary,omitempty"`
	EngineUsed    string  `json:"engine_used,omitempty"`
	FallbackUsed  bool    `json:"fallback_used,omitempty"`
}

// TraceRequest describes an agent execution trace for regression grading.
type TraceRequest struct {
	Agent         string   `json:"agent,omitempty"`
	Steps         []string `json:"steps"`
	Errors        []string `json:"errors,omitempty"`
	FilesModified int      `json:"files_modified"`
}

// TraceDecision is the System 1 behavioral regression verdict.
type TraceDecision struct {
	LoopDetected    bool    `json:"loop_detected"`
	Stalled         bool    `json:"stalled"`
	PolicyViolation bool    `json:"policy_violation"`
	Passed          bool    `json:"passed"`
	Score           float64 `json:"score"`
	Reason          string  `json:"reason,omitempty"`
	EngineUsed      string  `json:"engine_used,omitempty"`
	FallbackUsed    bool    `json:"fallback_used,omitempty"`
}

// Snippet is a candidate code/doc chunk for context reranking.
type Snippet struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// RerankRequest asks System 1 to rank candidate snippets for a query.
type RerankRequest struct {
	Query    string    `json:"query"`
	Snippets []Snippet `json:"snippets"`
	TopK     int       `json:"top_k,omitempty"`
}

// ScoredSnippet is a reranked context chunk.
type ScoredSnippet struct {
	Snippet
	Score float64 `json:"score"`
}

// Engine defines Kora's System 1 control-plane decision interface.
type Engine interface {
	RouteTask(ctx context.Context, req TaskRequest) (RouteDecision, error)
	GateCommand(ctx context.Context, req CommandRequest) (GateDecision, error)
	TriageDiff(ctx context.Context, req DiffRequest) (TriageDecision, error)
	GradeTrace(ctx context.Context, req TraceRequest) (TraceDecision, error)
	RerankContext(ctx context.Context, req RerankRequest) ([]ScoredSnippet, error)
}

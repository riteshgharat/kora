package harness

import "context"

// HarnessStatus describes the local availability and protocol capabilities of a coding harness.
type HarnessStatus struct {
	Name          string `json:"name"`
	Protocol      string `json:"protocol"` // acp | mcp | cli-stdio | mock
	Binary        string `json:"binary,omitempty"`
	Available     bool   `json:"available"`
	Authenticated bool   `json:"authenticated"`
	Detail        string `json:"detail,omitempty"`
}

// StreamEvent represents a single parsed live event from a harness stdout/stderr stream.
type StreamEvent struct {
	Type      string         `json:"type"` // TOOL_CALL_START | TOOL_CALL_END | TEXT_MESSAGE_CONTENT
	ToolName  string         `json:"tool_name,omitempty"`
	Message   string         `json:"message,omitempty"`
	TokensIn  int64          `json:"tokens_in,omitempty"`
	TokensOut int64          `json:"tokens_out,omitempty"`
	CostUSD   float64        `json:"cost_usd,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

// TaskPayload is the governed execution payload dispatched to a coding harness.
type TaskPayload struct {
	TaskID       string            `json:"task_id"`
	RunID        string            `json:"run_id,omitempty"`
	Stage        string            `json:"stage,omitempty"`
	AgentID      string            `json:"agent_id"`
	Prompt       string            `json:"prompt"`
	Workdir      string            `json:"workdir"`
	LogPath      string            `json:"log_path,omitempty"`
	AllowedTools []string          `json:"allowed_tools,omitempty"`
	ReadOnly     bool              `json:"read_only,omitempty"`
	BlackBoxOnly bool              `json:"black_box_only,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	OnEvent      func(StreamEvent) `json:"-"`
}

// TaskResult captures the output from a harness execution.
type TaskResult struct {
	Harness    string `json:"harness"`
	Success    bool   `json:"success"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	LogPath    string `json:"log_path,omitempty"`
	Error      string `json:"error,omitempty"`
}

// HarnessAdapter abstracts local coding harness discovery and task dispatch.
type HarnessAdapter interface {
	Name() string
	Protocol() string
	Detect() HarnessStatus
	Dispatch(ctx context.Context, payload TaskPayload) (TaskResult, error)
}

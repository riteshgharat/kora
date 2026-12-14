package telemetry

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"kora/internal/models"
	"kora/internal/store"
)

// AG-UI Event Types.
const (
	EventRunStarted         = "RUN_STARTED"
	EventStepStarted        = "STEP_STARTED"
	EventTextMessageContent = "TEXT_MESSAGE_CONTENT"
	EventToolCallStart      = "TOOL_CALL_START"
	EventToolCallEnd        = "TOOL_CALL_END"
	EventGateDecision       = "GATE_DECISION"
	EventStateDelta         = "STATE_DELTA"
	EventArtifactVerified   = "ARTIFACT_VERIFIED"
	EventStepFinished       = "STEP_FINISHED"
	EventRunFinished        = "RUN_FINISHED"
	EventRunError           = "RUN_ERROR"
)

// Telemetry Protocols.
const (
	ProtocolAGUI     = "ag-ui"
	ProtocolACP      = "acp"
	ProtocolMCP      = "mcp"
	ProtocolCLIStdio = "cli-stdio"
	ProtocolSystem1  = "system1"
)

// TraceEvent combines AG-UI event primitives with OTel-compatible span fields.
type TraceEvent struct {
	RunID        string         `json:"run_id"`
	SpanID       string         `json:"span_id"`
	ParentSpanID string         `json:"parent_span_id,omitempty"`
	Seq          int64          `json:"seq"`
	Timestamp    time.Time      `json:"ts"`
	AGUIType     string         `json:"agui_type"`
	Stage        string         `json:"stage,omitempty"`
	Agent        string         `json:"agent,omitempty"`
	Topology     string         `json:"topology,omitempty"`
	Harness      string         `json:"harness,omitempty"`
	Protocol     string         `json:"protocol"`
	DurationMS   int64          `json:"duration_ms,omitempty"`
	ExitCode     int            `json:"exit_code,omitempty"`
	TokensIn     int64          `json:"tokens_in,omitempty"`
	TokensOut    int64          `json:"tokens_out,omitempty"`
	CostUSD      float64        `json:"cost_usd,omitempty"`
	Status       string         `json:"status,omitempty"`
	Message      string         `json:"message,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

var (
	namedSecretRe = regexp.MustCompile(`(?i)\b(GEMINI_API_KEY|STITCH_API_KEY|FIRECRAWL_API_KEY|CONTEXT7_API_KEY|GITHUB_TOKEN|HF_TOKEN|POSTHOG_API_KEY|KORA_GATEWAY_API_KEY|DATABASE_URL|SUPABASE_ACCESS_TOKEN|API_KEY|SECRET_KEY)\s*[:=]\s*["']?([^\s"']+)["']?`)
	bearerRe      = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	tokenRe       = regexp.MustCompile(`(sk-[A-Za-z0-9_-]{12,}|ghp_[A-Za-z0-9]{16,}|AIza[0-9A-Za-z_-]{16,}|fc-[A-Za-z0-9_-]{12,}|hf_[A-Za-z0-9]{12,}|AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----)`)
)

var secretEnvNames = []string{
	"GEMINI_API_KEY",
	"STITCH_API_KEY",
	"FIRECRAWL_API_KEY",
	"CONTEXT7_API_KEY",
	"GITHUB_TOKEN",
	"HF_TOKEN",
	"POSTHOG_API_KEY",
	"KORA_GATEWAY_API_KEY",
	"DATABASE_URL",
	"SUPABASE_ACCESS_TOKEN",
}

// ScrubSecrets redacts known API keys, Bearer tokens, and secret patterns before logging.
func ScrubSecrets(input string) string {
	if input == "" {
		return ""
	}
	out := input
	for _, envName := range secretEnvNames {
		if val := strings.TrimSpace(os.Getenv(envName)); len(val) >= 6 {
			out = strings.ReplaceAll(out, val, maskValue(val))
		}
	}
	out = namedSecretRe.ReplaceAllStringFunc(out, func(match string) string {
		groups := namedSecretRe.FindStringSubmatch(match)
		if len(groups) != 3 {
			return "[REDACTED]"
		}
		return groups[1] + "=" + maskValue(groups[2])
	})
	out = bearerRe.ReplaceAllString(out, "Bearer [REDACTED]")
	out = tokenRe.ReplaceAllStringFunc(out, maskValue)
	return out
}

func maskValue(val string) string {
	val = strings.TrimSpace(val)
	if len(val) <= 4 {
		return "****"
	}
	return val[:4] + "****"
}

func scrubAny(v any) any {
	switch tv := v.(type) {
	case string:
		return ScrubSecrets(tv)
	case []string:
		out := make([]string, len(tv))
		for i, item := range tv {
			out[i] = ScrubSecrets(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[k] = scrubAny(val)
		}
		return out
	default:
		return v
	}
}

// NewSpanID generates a compact 16-hex-char OTel-style span ID.
func NewSpanID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("sp-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Tracer writes protocol-native AG-UI/OTel spans atomically to SQLite,
// .kora/runs/<run_id>/trace.jsonl, and an optional live AG-UI sink.
type Tracer struct {
	mu        sync.Mutex
	repoRoot  string
	runID     string
	store     *store.Store
	tracePath string
	sink      func(TraceEvent)
}

// NewTracer creates a Tracer for runID rooted at repoRoot.
func NewTracer(repoRoot, runID string, st *store.Store, sink func(TraceEvent)) (*Tracer, error) {
	if strings.TrimSpace(runID) == "" {
		runID = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	runDir := filepath.Join(models.ResolveWriteStateDir(repoRoot), "runs", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return nil, fmt.Errorf("create run dir: %w", err)
	}
	return &Tracer{
		repoRoot:  repoRoot,
		runID:     runID,
		store:     st,
		tracePath: filepath.Join(runDir, "trace.jsonl"),
		sink:      sink,
	}, nil
}

// RunID returns the run identifier.
func (t *Tracer) RunID() string { return t.runID }

// TracePath returns the path to .kora/runs/<run_id>/trace.jsonl.
func (t *Tracer) TracePath() string { return t.tracePath }

// Emit scrubs secrets and persists ev to SQLite traces + events, trace.jsonl, and sink.
func (t *Tracer) Emit(ev TraceEvent) (TraceEvent, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if ev.RunID == "" {
		ev.RunID = t.runID
	}
	if ev.SpanID == "" {
		ev.SpanID = NewSpanID()
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	if ev.Protocol == "" {
		ev.Protocol = ProtocolAGUI
	}
	ev.Message = ScrubSecrets(ev.Message)
	if len(ev.Metadata) > 0 {
		scrubbedMeta := make(map[string]any, len(ev.Metadata))
		for k, v := range ev.Metadata {
			scrubbedMeta[k] = scrubAny(v)
		}
		ev.Metadata = scrubbedMeta
	}

	b, err := json.Marshal(ev)
	if err != nil {
		return ev, err
	}

	if t.store != nil {
		seq, err := t.store.AppendTrace(
			ev.RunID, ev.SpanID, ev.ParentSpanID, ev.AGUIType,
			ev.Stage, ev.Agent, ev.Protocol, ev.DurationMS, string(b), ev.Timestamp,
		)
		if err != nil {
			return ev, err
		}
		ev.Seq = seq
		b, _ = json.Marshal(ev)

		// Mirror high-level AG-UI event into the events table for dashboard visibility.
		_, _ = t.store.AppendEvent(models.Event{
			ID:       ev.SpanID,
			TS:       ev.Timestamp,
			Agent:    ev.Agent,
			Role:     ev.Topology,
			Status:   mapStatus(ev.Status, ev.AGUIType),
			Kind:     mapAGUIKind(ev.AGUIType),
			Tool:     ev.Harness,
			ToolType: ev.Protocol,
			Msg:      ev.Message,
		})
	}

	f, err := os.OpenFile(t.tracePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return ev, err
	}
	_, werr := f.Write(append(b, '\n'))
	_ = f.Close()
	if werr != nil {
		return ev, werr
	}

	if t.sink != nil {
		t.sink(ev)
	}
	return ev, nil
}

func mapStatus(status, aguiType string) string {
	if status != "" {
		return status
	}
	switch aguiType {
	case EventRunError:
		return "blocked"
	case EventRunFinished, EventStepFinished:
		return "idle"
	default:
		return "active"
	}
}

func mapAGUIKind(aguiType string) string {
	switch aguiType {
	case EventGateDecision:
		return "veto"
	case EventArtifactVerified:
		return "artifact_ready"
	case EventStateDelta:
		return "mode_changed"
	case EventRunFinished:
		return "signoff"
	default:
		return "dispatch"
	}
}

// ListTracesByRun loads ordered TraceEvents for runID from SQLite.
func ListTracesByRun(st *store.Store, runID string) ([]TraceEvent, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	raws, err := st.ListTracesByRun(runID)
	if err != nil {
		return nil, err
	}
	out := make([]TraceEvent, 0, len(raws))
	for _, r := range raws {
		var ev TraceEvent
		if err := json.Unmarshal([]byte(r), &ev); err == nil {
			out = append(out, ev)
		}
	}
	return out, nil
}

// ListTracesFromFile loads ordered TraceEvents from .kora/runs/<run_id>/trace.jsonl.
func ListTracesFromFile(repoRoot, runID string) ([]TraceEvent, error) {
	p := filepath.Join(models.ResolveReadStateDir(repoRoot), "runs", runID, "trace.jsonl")
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var out []TraceEvent
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		var ev TraceEvent
		if err := json.Unmarshal([]byte(t), &ev); err == nil {
			out = append(out, ev)
		}
	}
	return out, nil
}

// LatestRunID resolves the most recent run_id from SQLite or .kora/runs/.
func LatestRunID(repoRoot string, st *store.Store) (string, error) {
	if st != nil {
		if runs, err := st.ListRecentRuns(1); err == nil && len(runs) > 0 {
			return runs[0], nil
		}
	}
	runsDir := filepath.Join(models.ResolveReadStateDir(repoRoot), "runs")
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return "", fmt.Errorf("no runs found in %s", runsDir)
	}
	var dirs []os.DirEntry
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e)
		}
	}
	if len(dirs) == 0 {
		return "", fmt.Errorf("no runs found in %s", runsDir)
	}
	sort.Slice(dirs, func(i, j int) bool {
		ii, _ := dirs[i].Info()
		ij, _ := dirs[j].Info()
		if ii != nil && ij != nil && !ii.ModTime().Equal(ij.ModTime()) {
			return ii.ModTime().After(ij.ModTime())
		}
		return dirs[i].Name() > dirs[j].Name()
	})
	return dirs[0].Name(), nil
}

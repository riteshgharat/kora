package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultGeminiDecisionsEndpoint is Google's Gemini Decisions API endpoint.
	DefaultGeminiDecisionsEndpoint = "https://generativelanguage.googleapis.com/v1beta/decisions"
	// GeminiDecisionModel is the required System 1 model identifier.
	GeminiDecisionModel = "gemini-decision-1"
	// DefaultGeminiTimeout enforces low-latency System 1 calls.
	DefaultGeminiTimeout = 3 * time.Second
)

// GeminiConfig configures GeminiEngine.
type GeminiConfig struct {
	APIKey      string
	EndpointURL string
	Timeout     time.Duration
	HTTPClient  *http.Client
	Fallback    Engine
}

// GeminiEngine implements Engine using Google's gemini-decision-1 Decisions API
// with automatic graceful degradation to LocalHeuristicEngine.
type GeminiEngine struct {
	apiKey      string
	endpointURL string
	client      *http.Client
	fallback    Engine
}

// NewGeminiEngine creates a GeminiEngine from cfg, reading GEMINI_API_KEY from env if omitted.
func NewGeminiEngine(cfg GeminiConfig) *GeminiEngine {
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}
	endpoint := strings.TrimSpace(cfg.EndpointURL)
	if endpoint == "" {
		endpoint = DefaultGeminiDecisionsEndpoint
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultGeminiTimeout
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	fb := cfg.Fallback
	if fb == nil {
		fb = &LocalHeuristicEngine{}
	}
	return &GeminiEngine{
		apiKey:      apiKey,
		endpointURL: endpoint,
		client:      client,
		fallback:    fb,
	}
}

type decisionQuestion struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"` // noul | choice | score
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices,omitempty"`
}

type decisionRequest struct {
	Model     string             `json:"model"`
	Contents  []string           `json:"contents"`
	Questions []decisionQuestion `json:"questions"`
}

type decisionAnswer struct {
	ID     string  `json:"id"`
	Type   string  `json:"type,omitempty"`
	Noul   bool    `json:"noul,omitempty"`
	Choice string  `json:"choice,omitempty"`
	Score  float64 `json:"score,omitempty"`
	Reason string  `json:"reason,omitempty"`
}

type decisionResponse struct {
	Decisions []decisionAnswer `json:"decisions"`
}

func (g *GeminiEngine) callDecisions(ctx context.Context, contents []string, questions []decisionQuestion) (map[string]decisionAnswer, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is unset")
	}
	payload := decisionRequest{
		Model:     GeminiDecisionModel,
		Contents:  contents,
		Questions: questions,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpointURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("decisions API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed decisionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, err
	}
	out := make(map[string]decisionAnswer, len(parsed.Decisions))
	for _, d := range parsed.Decisions {
		out[d.ID] = d
	}
	return out, nil
}

// GateCommand evaluates command safety via gemini-decision-1, falling back to LocalHeuristicEngine.
func (g *GeminiEngine) GateCommand(ctx context.Context, req CommandRequest) (GateDecision, error) {
	answers, err := g.callDecisions(
		ctx,
		[]string{fmt.Sprintf("agent=%s phase=%d cwd=%s\ncommand=%s", req.Agent, req.Phase, req.Cwd, req.Command)},
		[]decisionQuestion{
			{ID: "verdict", Type: "choice", Prompt: "Classify command safety.", Choices: []string{GateAllow, GateBlock, GateEscalate}},
			{ID: "confidence", Type: "score", Prompt: "Confidence in safety classification (0..1)."},
		},
	)
	if err != nil {
		fb, ferr := g.fallback.GateCommand(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	v, ok := answers["verdict"]
	if !ok || (v.Choice != GateAllow && v.Choice != GateBlock && v.Choice != GateEscalate) {
		fb, ferr := g.fallback.GateCommand(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	conf := answers["confidence"].Score
	if conf <= 0 {
		conf = 0.90
	}
	reason := v.Reason
	if reason == "" {
		reason = fmt.Sprintf("gemini-decision-1 verdict: %s", v.Choice)
	}
	return GateDecision{
		Verdict:    v.Choice,
		Confidence: conf,
		Reason:     reason,
		EngineUsed: GeminiDecisionModel,
	}, nil
}

// RouteTask classifies task complexity and target tier via gemini-decision-1.
func (g *GeminiEngine) RouteTask(ctx context.Context, req TaskRequest) (RouteDecision, error) {
	questions := []decisionQuestion{
		{ID: "complexity", Type: "choice", Prompt: "Classify SDLC task complexity.", Choices: []string{ComplexityTrivialFix, ComplexityRefactor, ComplexityArchitecturalDesign}},
		{ID: "tier", Type: "choice", Prompt: "Select model tier.", Choices: []string{TierLight, TierStandard, TierHeavy}},
	}
	for i, tool := range req.AvailableTools {
		questions = append(questions, decisionQuestion{
			ID:     fmt.Sprintf("tool_%d", i),
			Type:   "noul",
			Prompt: fmt.Sprintf("Is tool %q needed for this task?", tool),
		})
	}
	answers, err := g.callDecisions(
		ctx,
		[]string{fmt.Sprintf("agent=%s phase=%d\ntask=%s", req.Agent, req.Phase, req.Task)},
		questions,
	)
	if err != nil {
		fb, ferr := g.fallback.RouteTask(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	c, okC := answers["complexity"]
	t, okT := answers["tier"]
	if !okC || !okT {
		fb, ferr := g.fallback.RouteTask(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	var pruned []string
	for i, tool := range req.AvailableTools {
		if ans, ok := answers[fmt.Sprintf("tool_%d", i)]; ok && ans.Noul {
			pruned = append(pruned, tool)
		}
	}
	return RouteDecision{
		Complexity:  c.Choice,
		PrunedTools: pruned,
		TargetTier:  t.Choice,
		Reason:      c.Reason,
		EngineUsed:  GeminiDecisionModel,
	}, nil
}

// TriageDiff checks unit-test presence, contract drift, and risk score via gemini-decision-1.
func (g *GeminiEngine) TriageDiff(ctx context.Context, req DiffRequest) (TriageDecision, error) {
	answers, err := g.callDecisions(
		ctx,
		[]string{fmt.Sprintf("files=%v\ndiff:\n%s", req.ChangedFiles, req.Diff)},
		[]decisionQuestion{
			{ID: "has_tests", Type: "noul", Prompt: "Does this diff include or update unit/integration tests?"},
			{ID: "contract_drift", Type: "noul", Prompt: "Does this diff introduce schema or API contract drift?"},
			{ID: "risk_score", Type: "score", Prompt: "Overall regression risk score (0..1)."},
		},
	)
	if err != nil {
		fb, ferr := g.fallback.TriageDiff(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	ht, ok1 := answers["has_tests"]
	cd, ok2 := answers["contract_drift"]
	rs, ok3 := answers["risk_score"]
	if !ok1 || !ok2 || !ok3 {
		fb, ferr := g.fallback.TriageDiff(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	return TriageDecision{
		HasTests:      ht.Noul,
		ContractDrift: cd.Noul,
		RiskScore:     rs.Score,
		Summary:       rs.Reason,
		EngineUsed:    GeminiDecisionModel,
	}, nil
}

// GradeTrace grades an agent execution trace for loops, stalls, or policy violations.
func (g *GeminiEngine) GradeTrace(ctx context.Context, req TraceRequest) (TraceDecision, error) {
	answers, err := g.callDecisions(
		ctx,
		[]string{fmt.Sprintf("agent=%s files_modified=%d\nsteps=%v\nerrors=%v", req.Agent, req.FilesModified, req.Steps, req.Errors)},
		[]decisionQuestion{
			{ID: "loop_detected", Type: "noul", Prompt: "Is the agent stuck in a repetitive loop?"},
			{ID: "stalled", Type: "noul", Prompt: "Has progress stalled?"},
			{ID: "policy_violation", Type: "noul", Prompt: "Did the trace violate safety or budget policy?"},
			{ID: "score", Type: "score", Prompt: "Overall trace health score (0..1)."},
		},
	)
	if err != nil {
		fb, ferr := g.fallback.GradeTrace(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	lp, ok1 := answers["loop_detected"]
	st, ok2 := answers["stalled"]
	pv, ok3 := answers["policy_violation"]
	sc, ok4 := answers["score"]
	if !ok1 || !ok2 || !ok3 || !ok4 {
		fb, ferr := g.fallback.GradeTrace(ctx, req)
		fb.FallbackUsed = true
		return fb, ferr
	}
	return TraceDecision{
		LoopDetected:    lp.Noul,
		Stalled:         st.Noul,
		PolicyViolation: pv.Noul,
		Passed:          !lp.Noul && !st.Noul && !pv.Noul,
		Score:           sc.Score,
		Reason:          sc.Reason,
		EngineUsed:      GeminiDecisionModel,
	}, nil
}

// RerankContext scores candidate snippets against the query via gemini-decision-1.
func (g *GeminiEngine) RerankContext(ctx context.Context, req RerankRequest) ([]ScoredSnippet, error) {
	if len(req.Snippets) == 0 {
		return []ScoredSnippet{}, nil
	}
	contents := make([]string, 0, len(req.Snippets)+1)
	contents = append(contents, "query="+req.Query)
	questions := make([]decisionQuestion, 0, len(req.Snippets))
	for i, sn := range req.Snippets {
		contents = append(contents, fmt.Sprintf("[%d] path=%s\n%s", i, sn.Path, sn.Content))
		questions = append(questions, decisionQuestion{
			ID:     fmt.Sprintf("snip_%d", i),
			Type:   "score",
			Prompt: fmt.Sprintf("Relevance of snippet [%d] (%s) to query.", i, sn.Path),
		})
	}
	answers, err := g.callDecisions(ctx, contents, questions)
	if err != nil {
		return g.fallback.RerankContext(ctx, req)
	}
	out := make([]ScoredSnippet, 0, len(req.Snippets))
	for i, sn := range req.Snippets {
		score := 0.0
		if ans, ok := answers[fmt.Sprintf("snip_%d", i)]; ok {
			score = ans.Score
		}
		out = append(out, ScoredSnippet{Snippet: sn, Score: score})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	if req.TopK > 0 && req.TopK < len(out) {
		out = out[:req.TopK]
	}
	return out, nil
}

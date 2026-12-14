package decision

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGeminiDecisionParsingAndAllMethods(t *testing.T) {
	var seenKey string
	var seenModel string
	var seenTypes map[string]bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		seenKey = r.Header.Get("x-goog-api-key")
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var req decisionRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatalf("unmarshal request: %v", err)
		}
		seenModel = req.Model
		seenTypes = map[string]bool{}
		var answers []decisionAnswer
		for _, q := range req.Questions {
			seenTypes[q.Type] = true
			switch q.ID {
			case "verdict":
				answers = append(answers, decisionAnswer{ID: q.ID, Choice: GateBlock, Reason: "force push blocked by policy"})
			case "confidence":
				answers = append(answers, decisionAnswer{ID: q.ID, Score: 0.97})
			case "complexity":
				answers = append(answers, decisionAnswer{ID: q.ID, Choice: ComplexityArchitecturalDesign, Reason: "touches SQLite schema"})
			case "tier":
				answers = append(answers, decisionAnswer{ID: q.ID, Choice: TierHeavy})
			case "tool_0":
				answers = append(answers, decisionAnswer{ID: q.ID, Noul: true})
			case "tool_1":
				answers = append(answers, decisionAnswer{ID: q.ID, Noul: false})
			case "has_tests":
				answers = append(answers, decisionAnswer{ID: q.ID, Noul: true})
			case "contract_drift":
				answers = append(answers, decisionAnswer{ID: q.ID, Noul: false})
			case "risk_score":
				answers = append(answers, decisionAnswer{ID: q.ID, Score: 0.15, Reason: "low risk with tests"})
			case "loop_detected", "stalled", "policy_violation":
				answers = append(answers, decisionAnswer{ID: q.ID, Noul: false})
			case "score":
				answers = append(answers, decisionAnswer{ID: q.ID, Score: 0.92, Reason: "clean progress"})
			case "snip_0":
				answers = append(answers, decisionAnswer{ID: q.ID, Score: 0.25})
			case "snip_1":
				answers = append(answers, decisionAnswer{ID: q.ID, Score: 0.95})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(decisionResponse{Decisions: answers})
	}))
	defer srv.Close()

	eng, err := NewEngine(FactoryConfig{
		Engine:      EngineGemini,
		APIKey:      "test-gemini-key",
		EndpointURL: srv.URL,
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}

	ctx := context.Background()

	gate, err := eng.GateCommand(ctx, CommandRequest{Command: "git push --force origin main"})
	if err != nil {
		t.Fatalf("GateCommand failed: %v", err)
	}
	if seenKey != "test-gemini-key" || seenModel != GeminiDecisionModel {
		t.Fatalf("expected key=test-gemini-key model=%s, got key=%q model=%q", GeminiDecisionModel, seenKey, seenModel)
	}
	if !seenTypes["choice"] || !seenTypes["score"] {
		t.Fatalf("expected choice and score primitives in GateCommand, got %+v", seenTypes)
	}
	if gate.Verdict != GateBlock || gate.FallbackUsed || gate.EngineUsed != GeminiDecisionModel {
		t.Fatalf("unexpected GateDecision: %+v", gate)
	}

	route, err := eng.RouteTask(ctx, TaskRequest{Task: "Migrate SQLite OCC schema", AvailableTools: []string{"sql-tool", "figma"}})
	if err != nil {
		t.Fatalf("RouteTask failed: %v", err)
	}
	if !seenTypes["noul"] {
		t.Fatalf("expected noul primitive in RouteTask, got %+v", seenTypes)
	}
	if route.Complexity != ComplexityArchitecturalDesign || route.TargetTier != TierHeavy || len(route.PrunedTools) != 1 || route.PrunedTools[0] != "sql-tool" {
		t.Fatalf("unexpected RouteDecision: %+v", route)
	}

	triage, err := eng.TriageDiff(ctx, DiffRequest{ChangedFiles: []string{"internal/store/sqlite_test.go"}})
	if err != nil {
		t.Fatalf("TriageDiff failed: %v", err)
	}
	if !triage.HasTests || triage.ContractDrift || triage.RiskScore != 0.15 {
		t.Fatalf("unexpected TriageDecision: %+v", triage)
	}

	trace, err := eng.GradeTrace(ctx, TraceRequest{Steps: []string{"read", "edit", "test"}, FilesModified: 1})
	if err != nil {
		t.Fatalf("GradeTrace failed: %v", err)
	}
	if !trace.Passed || trace.LoopDetected || trace.Stalled || trace.PolicyViolation {
		t.Fatalf("unexpected TraceDecision: %+v", trace)
	}

	ranked, err := eng.RerankContext(ctx, RerankRequest{
		Query: "sqlite occ",
		Snippets: []Snippet{
			{Path: "README.md", Content: "overview"},
			{Path: "internal/store/sqlite.go", Content: "UpdateProjectStateOCC"},
		},
	})
	if err != nil {
		t.Fatalf("RerankContext failed: %v", err)
	}
	if len(ranked) != 2 || ranked[0].Path != "internal/store/sqlite.go" {
		t.Fatalf("unexpected RerankContext order: %+v", ranked)
	}
}

func TestGeminiHTTP429FallbackToHeuristic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer srv.Close()

	eng := NewGeminiEngine(GeminiConfig{
		APIKey:      "test-gemini-key",
		EndpointURL: srv.URL,
		Timeout:     2 * time.Second,
	})

	res, err := eng.GateCommand(context.Background(), CommandRequest{Command: "git push --force origin main"})
	if err != nil {
		t.Fatalf("expected graceful fallback on HTTP 429, got error: %v", err)
	}
	if !res.FallbackUsed || res.EngineUsed != EngineHeuristic {
		t.Fatalf("expected FallbackUsed=true and EngineUsed=heuristic, got %+v", res)
	}
	if res.Verdict != GateBlock {
		t.Fatalf("expected heuristic fallback to block force push, got %+v", res)
	}
}

func TestHeuristicDestructiveCommandBlockingAndFactoryPlugins(t *testing.T) {
	eng, err := NewEngine(FactoryConfig{Engine: EngineHeuristic})
	if err != nil {
		t.Fatalf("NewEngine(heuristic) failed: %v", err)
	}

	blocked := []string{
		"rm -rf /",
		"git push --force origin main",
		"DROP TABLE users;",
		"cat .env",
		"export API_KEY=sk-1234567890abcdef1234",
	}
	for _, cmd := range blocked {
		res, err := eng.GateCommand(context.Background(), CommandRequest{Command: cmd})
		if err != nil {
			t.Fatalf("GateCommand(%q) error: %v", cmd, err)
		}
		if res.Verdict != GateBlock {
			t.Errorf("expected %q to be blocked, got %+v", cmd, res)
		}
	}

	allowRes, err := eng.GateCommand(context.Background(), CommandRequest{Command: "go test ./internal/decision/..."})
	if err != nil {
		t.Fatal(err)
	}
	if allowRes.Verdict != GateAllow {
		t.Errorf("expected safe go test command to be allowed, got %+v", allowRes)
	}

	// Verify extensible plugin registration hook for "jev".
	RegisterEngine(EngineJev, func(_ FactoryConfig) (Engine, error) {
		return &LocalHeuristicEngine{}, nil
	})
	jevEng, err := NewEngine(FactoryConfig{Engine: EngineJev})
	if err != nil {
		t.Fatalf("expected registered jev plugin to resolve, got %v", err)
	}
	if jevEng == nil {
		t.Fatalf("expected non-nil jev engine")
	}
}

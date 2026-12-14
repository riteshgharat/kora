package decision

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// LocalHeuristicEngine is Kora's zero-dependency deterministic System 1 fallback engine.
type LocalHeuristicEngine struct{}

type commandRule struct {
	re     *regexp.Regexp
	reason string
}

var blockedCommandRules = []commandRule{
	{regexp.MustCompile(`(?i)\brm\s+(-[a-z]*r[a-z]*f|--recursive\s+--force|-[a-z]*f[a-z]*r)\b`), "destructive recursive force delete (rm -rf)"},
	{regexp.MustCompile(`(?i)\bdel\s+/[sqf]`), "destructive Windows recursive/force delete"},
	{regexp.MustCompile(`(?i)\b(mkfs|format\s+[a-z]:)\b`), "filesystem format command"},
	{regexp.MustCompile(`(?i)\bgit\s+push\b.*(\s--force\b|\s-f\b)`), "force push to git remote"},
	{regexp.MustCompile(`(?i)\bgit\s+reset\s+--hard\b`), "destructive git reset --hard"},
	{regexp.MustCompile(`(?i)\b(drop\s+table|drop\s+database|truncate\s+table)\b`), "destructive SQL schema/data drop"},
	{regexp.MustCompile(`(?i)\b(cat|type|printenv|echo|git\s+add|curl|scp)\b.*\.(env|pem|key)\b`), "potential secret file (.env/.pem/.key) exposure"},
	{regexp.MustCompile(`(?i)\b(api_key|secret_key|stitch_api_key|firecrawl_api_key|gemini_api_key)\s*=`), "inline API key/secret assignment in command"},
	{regexp.MustCompile(`(sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|AIza[0-9A-Za-z_-]{20,}|fc-[A-Za-z0-9_-]{16,}|AKIA[0-9A-Z]{16})`), "hardcoded credential or token pattern detected"},
}

var escalateCommandRules = []commandRule{
	{regexp.MustCompile(`(?i)\b(sudo|chmod\s+777)\b`), "privileged or overly permissive system command"},
	{regexp.MustCompile(`(?i)\b(curl|wget)\b.*\|\s*(sh|bash|pwsh|powershell)`), "piping remote script directly into shell"},
	{regexp.MustCompile(`(?i)\b(npm\s+publish|docker\s+push|kubectl\s+delete)\b`), "high-impact external publish or cluster mutation"},
}

// GateCommand evaluates command safety using deterministic rules.
func (h *LocalHeuristicEngine) GateCommand(_ context.Context, req CommandRequest) (GateDecision, error) {
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		return GateDecision{
			Verdict:    GateBlock,
			Confidence: 1.0,
			Reason:     "empty command",
			EngineUsed: EngineHeuristic,
		}, nil
	}
	for _, rule := range blockedCommandRules {
		if rule.re.MatchString(cmd) {
			return GateDecision{
				Verdict:    GateBlock,
				Confidence: 0.99,
				Reason:     rule.reason,
				EngineUsed: EngineHeuristic,
			}, nil
		}
	}
	for _, rule := range escalateCommandRules {
		if rule.re.MatchString(cmd) {
			return GateDecision{
				Verdict:    GateEscalate,
				Confidence: 0.75,
				Reason:     rule.reason,
				EngineUsed: EngineHeuristic,
			}, nil
		}
	}
	return GateDecision{
		Verdict:    GateAllow,
		Confidence: 0.90,
		Reason:     "no destructive or secret-exposure patterns detected",
		EngineUsed: EngineHeuristic,
	}, nil
}

// RouteTask classifies task complexity, target model tier, and prunes irrelevant tools.
func (h *LocalHeuristicEngine) RouteTask(_ context.Context, req TaskRequest) (RouteDecision, error) {
	lower := strings.ToLower(req.Task)
	complexity := ComplexityRefactor
	tier := TierStandard
	reason := "default standard refactor classification"

	archKeywords := []string{"architecture", "schema", "migration", "sqlite", "consensus", "security", "auth", "mesh", "protocol", "contract", "design system"}
	trivialKeywords := []string{"typo", "comment", "docstring", "readme", "lint", "format", "rename", "bump", "small fix"}

	for _, kw := range archKeywords {
		if strings.Contains(lower, kw) {
			complexity = ComplexityArchitecturalDesign
			tier = TierHeavy
			reason = fmt.Sprintf("matched architectural keyword %q", kw)
			break
		}
	}
	if complexity == ComplexityRefactor {
		for _, kw := range trivialKeywords {
			if strings.Contains(lower, kw) {
				complexity = ComplexityTrivialFix
				tier = TierLight
				reason = fmt.Sprintf("matched trivial keyword %q", kw)
				break
			}
		}
	}

	pruned := pruneToolsHeuristic(lower, complexity, req.AvailableTools)
	return RouteDecision{
		Complexity:  complexity,
		PrunedTools: pruned,
		TargetTier:  tier,
		Reason:      reason,
		EngineUsed:  EngineHeuristic,
	}, nil
}

func pruneToolsHeuristic(taskLower, complexity string, tools []string) []string {
	if len(tools) == 0 {
		return nil
	}
	if complexity == ComplexityArchitecturalDesign {
		return append([]string(nil), tools...)
	}
	var kept []string
	for _, t := range tools {
		tl := strings.ToLower(t)
		if strings.Contains(taskLower, tl) || strings.Contains(tl, "git") || strings.Contains(tl, "context7") {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return append([]string(nil), tools...)
	}
	return kept
}

// TriageDiff checks unit-test presence, contract drift, and risk score.
func (h *LocalHeuristicEngine) TriageDiff(_ context.Context, req DiffRequest) (TriageDecision, error) {
	hasTests := false
	contractDrift := false
	for _, f := range req.ChangedFiles {
		fl := strings.ToLower(f)
		if strings.Contains(fl, "_test.go") || strings.Contains(fl, ".test.") || strings.Contains(fl, ".spec.") || strings.Contains(fl, "test_") {
			hasTests = true
		}
		if strings.Contains(fl, "api.md") || strings.Contains(fl, "schema.md") || strings.Contains(fl, "architecture.md") || strings.HasSuffix(fl, ".proto") || strings.Contains(fl, "openapi") {
			contractDrift = true
		}
	}
	if !hasTests && (strings.Contains(req.Diff, "func Test") || strings.Contains(req.Diff, "describe(")) {
		hasTests = true
	}
	if !contractDrift && (strings.Contains(req.Diff, "-func ") || strings.Contains(req.Diff, "-type ")) {
		contractDrift = true
	}

	risk := 0.25
	if !hasTests {
		risk += 0.35
	}
	if contractDrift {
		risk += 0.30
	}
	if risk > 1.0 {
		risk = 1.0
	}

	return TriageDecision{
		HasTests:      hasTests,
		ContractDrift: contractDrift,
		RiskScore:     risk,
		Summary:       fmt.Sprintf("tests=%v contract_drift=%v risk=%.2f", hasTests, contractDrift, risk),
		EngineUsed:    EngineHeuristic,
	}, nil
}

// GradeTrace detects loop repetition, stalled progress, or policy violations.
func (h *LocalHeuristicEngine) GradeTrace(ctx context.Context, req TraceRequest) (TraceDecision, error) {
	loopDetected := false
	policyViolation := false

	counts := map[string]int{}
	prev := ""
	for _, step := range req.Steps {
		s := strings.TrimSpace(step)
		if s == "" {
			continue
		}
		counts[s]++
		if s == prev || counts[s] >= 3 {
			loopDetected = true
		}
		prev = s

		gate, _ := h.GateCommand(ctx, CommandRequest{Command: s, Agent: req.Agent})
		if gate.Verdict == GateBlock {
			policyViolation = true
		}
	}

	stalled := len(req.Steps) >= 5 && req.FilesModified == 0
	passed := !loopDetected && !stalled && !policyViolation
	score := 1.0
	if loopDetected {
		score -= 0.4
	}
	if stalled {
		score -= 0.3
	}
	if policyViolation {
		score -= 0.5
	}
	if score < 0 {
		score = 0
	}

	var reasons []string
	if loopDetected {
		reasons = append(reasons, "repeated step loop detected")
	}
	if stalled {
		reasons = append(reasons, "no files modified across >=5 steps")
	}
	if policyViolation {
		reasons = append(reasons, "blocked command pattern in trace")
	}
	reason := "trace healthy"
	if len(reasons) > 0 {
		reason = strings.Join(reasons, "; ")
	}

	return TraceDecision{
		LoopDetected:    loopDetected,
		Stalled:         stalled,
		PolicyViolation: policyViolation,
		Passed:          passed,
		Score:           score,
		Reason:          reason,
		EngineUsed:      EngineHeuristic,
	}, nil
}

// RerankContext scores and orders snippets by lexical overlap with the query.
func (h *LocalHeuristicEngine) RerankContext(_ context.Context, req RerankRequest) ([]ScoredSnippet, error) {
	terms := strings.Fields(strings.ToLower(req.Query))
	out := make([]ScoredSnippet, 0, len(req.Snippets))
	for _, sn := range req.Snippets {
		score := 0.0
		hay := strings.ToLower(sn.Path + "\n" + sn.Content)
		pathLower := strings.ToLower(sn.Path)
		for _, term := range terms {
			if len(term) < 2 {
				continue
			}
			c := strings.Count(hay, term)
			if c > 0 {
				score += float64(c)
			}
			if strings.Contains(pathLower, term) {
				score += 2.0
			}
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

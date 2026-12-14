package retro

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"kora/internal/models"
	"kora/internal/soul"
)

// RetroOptions configures a RunRetro invocation.
type RetroOptions struct {
	AgentID   string
	Problem   string
	Actions   string
	Outcome   string
	Learned   string
	Scar      string
	Delta     int
	NotesFile string
	Auto      bool
	EditedBy  string
	RoleOnly  bool
}

// PromotedScar records one scar promoted during a retrospective.
type PromotedScar struct {
	AgentID string `json:"agent_id"`
	Scar    string `json:"scar"`
}

// RetroResult summarizes what RunRetro analyzed and persisted.
type RetroResult struct {
	NoOp              bool                            `json:"no_op"`
	LessonsWritten    int                             `json:"lessons_written"`
	ScarsPromoted     []PromotedScar                  `json:"scars_promoted,omitempty"`
	ReputationUpdates map[string]soul.AgentReputation `json:"reputation_updates,omitempty"`
	AnalyzedEvents    int                             `json:"analyzed_events"`
	FlaggedEvents     int                             `json:"flagged_events"`
	RepeatedBlockers  []string                        `json:"repeated_blockers,omitempty"`
	LessonsPath       string                          `json:"lessons_path,omitempty"`
	ReputationPath    string                          `json:"reputation_path,omitempty"`
}

// ReputationPath returns <homeDir>/.kora/reputation.json.
func ReputationPath(homeDir string) (string, error) {
	resolved, err := resolveHomeDir(homeDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, ".kora", "reputation.json"), nil
}

// LoadReputation reads <homeDir>/.kora/reputation.json (falling back read-only to ~/.varena/reputation.json),
// returning an initialized empty ledger if the file does not exist yet.
func LoadReputation(homeDir string) (*soul.ReputationLedger, error) {
	p, err := ReputationPath(homeDir)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		if resolved, rerr := resolveHomeDir(homeDir); rerr == nil {
			legacyDir := models.ResolveReadStateDir(resolved)
			if filepath.Base(legacyDir) == models.LegacyStateDirName {
				if lraw, lerr := os.ReadFile(filepath.Join(legacyDir, "reputation.json")); lerr == nil {
					raw = lraw
					err = nil
					p = filepath.Join(legacyDir, "reputation.json")
				}
			}
		}
	}
	if os.IsNotExist(err) {
		return &soul.ReputationLedger{
			SchemaVersion: "1.0",
			UpdatedAt:     time.Now().UTC(),
			Agents:        map[string]soul.AgentReputation{},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var rep soul.ReputationLedger
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if rep.SchemaVersion == "" {
		rep.SchemaVersion = "1.0"
	}
	if rep.Agents == nil {
		rep.Agents = map[string]soul.AgentReputation{}
	}
	return &rep, nil
}

// SaveReputation writes rep atomically to <homeDir>/.kora/reputation.json.
func SaveReputation(homeDir string, rep *soul.ReputationLedger) error {
	if rep == nil {
		return fmt.Errorf("reputation ledger is nil")
	}
	p, err := ReputationPath(homeDir)
	if err != nil {
		return err
	}
	if rep.SchemaVersion == "" {
		rep.SchemaVersion = "1.0"
	}
	rep.UpdatedAt = time.Now().UTC()
	if rep.Agents == nil {
		rep.Agents = map[string]soul.AgentReputation{}
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, append(b, '\n'), 0o644)
}

type eventDelta struct {
	AgentID string
	Kind    string
	Delta   int
	Reason  string
	Scar    string
}

type eventAnalysis struct {
	Events           []models.Event
	FlaggedCount     int
	NegativeCount    int
	SignoffCount     int
	Deltas           []eventDelta
	RepeatedBlockers []string
	SummaryProblems  []string
	SummaryActions   []string
	PrimaryAgentID   string
}

// RunRetro analyzes events & optional findings, appends a structured lesson to .kora/vdocs/LESSONS.md,
// promotes scars to global & local SOUL.md, updates ~/.kora/reputation.json deterministically,
// and injects updated souls & escalation flags into workspace files.
func RunRetro(cwd, homeDir string, opts RetroOptions) (*RetroResult, error) {
	if strings.TrimSpace(cwd) == "" {
		return nil, fmt.Errorf("cwd is required")
	}
	resolvedHome, err := resolveHomeDir(homeDir)
	if err != nil {
		return nil, err
	}

	agents := loadWorkspaceAgents(cwd)
	if opts.NotesFile != "" {
		if err := mergeNotesFile(cwd, &opts); err != nil {
			return nil, err
		}
	}

	events, err := readEvents(filepath.Join(models.ResolveReadStateDir(cwd), "events.jsonl"))
	if err != nil {
		return nil, err
	}
	analysis := analyzeEvents(events, agents)

	hasExplicitFindings := strings.TrimSpace(opts.Problem) != "" ||
		strings.TrimSpace(opts.Actions) != "" ||
		strings.TrimSpace(opts.Outcome) != "" ||
		strings.TrimSpace(opts.Learned) != "" ||
		strings.TrimSpace(opts.Scar) != "" ||
		opts.Delta != 0

	if opts.Auto && !hasExplicitFindings && analysis.FlaggedCount == 0 {
		return &RetroResult{
			NoOp:           true,
			AnalyzedEvents: len(events),
		}, nil
	}

	// Determine target agent for explicit scar/delta.
	targetAgentID := resolveAgentID(agents, opts.AgentID)
	if targetAgentID == "" {
		targetAgentID = analysis.PrimaryAgentID
	}
	if targetAgentID == "" {
		targetAgentID = "rit"
	}

	// 1. Update reputation ledger deterministically.
	rep, err := LoadReputation(resolvedHome)
	if err != nil {
		return nil, err
	}
	projectName := filepath.Base(cwd)
	now := time.Now().UTC()
	runDeltas := map[string]int{}
	touchedAgents := map[string]bool{}

	for _, d := range analysis.Deltas {
		if d.AgentID == "" {
			continue
		}
		ar := ensureAgentRep(rep, d.AgentID)
		ar.Score += d.Delta
		ar.History = append(ar.History, soul.ReputationEntry{
			TS:      now,
			Project: projectName,
			Delta:   d.Delta,
			Reason:  d.Reason,
		})
		rep.Agents[d.AgentID] = ar
		runDeltas[d.AgentID] += d.Delta
		touchedAgents[d.AgentID] = true
	}

	if opts.Delta != 0 {
		ar := ensureAgentRep(rep, targetAgentID)
		reason := strings.TrimSpace(opts.Problem)
		if reason == "" {
			reason = strings.TrimSpace(opts.Learned)
		}
		if reason == "" {
			reason = "Explicit retrospective adjustment"
		}
		ar.Score += opts.Delta
		ar.History = append(ar.History, soul.ReputationEntry{
			TS:      now,
			Project: projectName,
			Delta:   opts.Delta,
			Reason:  reason,
		})
		rep.Agents[targetAgentID] = ar
		runDeltas[targetAgentID] += opts.Delta
		touchedAgents[targetAgentID] = true
	}

	updates := map[string]soul.AgentReputation{}
	for id := range touchedAgents {
		ar := rep.Agents[id]
		applyReputationPolicy(&ar, runDeltas[id])
		rep.Agents[id] = ar
		updates[id] = ar
	}

	if err := SaveReputation(resolvedHome, rep); err != nil {
		return nil, err
	}
	repPath, _ := ReputationPath(resolvedHome)

	// 2. Promote reusable scars into global & local SOUL.md.
	var promoted []PromotedScar
	seenScars := map[string]bool{}
	promote := func(agentID, scar string) error {
		scar = strings.TrimSpace(scar)
		if agentID == "" || scar == "" {
			return nil
		}
		key := agentID + "::" + strings.ToLower(scar)
		if seenScars[key] {
			return nil
		}
		seenScars[key] = true
		if err := soul.AppendScar(cwd, resolvedHome, agentID, scar); err != nil {
			return err
		}
		promoted = append(promoted, PromotedScar{AgentID: agentID, Scar: scar})
		return nil
	}

	if strings.TrimSpace(opts.Scar) != "" {
		if err := promote(targetAgentID, opts.Scar); err != nil {
			return nil, err
		}
	}
	for _, d := range analysis.Deltas {
		if d.Scar != "" {
			if err := promote(d.AgentID, d.Scar); err != nil {
				return nil, err
			}
		}
	}

	// 3. Append structured lesson entry to .kora/vdocs/LESSONS.md.
	lessonsPath := filepath.Join(models.ResolveWriteStateDir(cwd), "vdocs", "LESSONS.md")
	if err := appendLessonEntry(lessonsPath, agents, opts, analysis, promoted, targetAgentID, now); err != nil {
		return nil, err
	}

	// 4. Sync local souls & inject into .agents/personas/, .claude/agents/, and agents.config.json.
	if err := soul.SyncLocalSouls(cwd, resolvedHome, agents); err != nil {
		return nil, err
	}
	if err := soul.InjectSoulsIntoWorkspace(cwd, agents, rep, opts.RoleOnly); err != nil {
		return nil, err
	}

	return &RetroResult{
		NoOp:              false,
		LessonsWritten:    1,
		ScarsPromoted:     promoted,
		ReputationUpdates: updates,
		AnalyzedEvents:    len(events),
		FlaggedEvents:     analysis.FlaggedCount,
		RepeatedBlockers:  analysis.RepeatedBlockers,
		LessonsPath:       lessonsPath,
		ReputationPath:    repPath,
	}, nil
}

func ensureAgentRep(rep *soul.ReputationLedger, id string) soul.AgentReputation {
	if ar, ok := rep.Agents[id]; ok {
		return ar
	}
	return soul.AgentReputation{
		ID:    id,
		Score: 100,
		Tier:  "standard",
	}
}

func applyReputationPolicy(ar *soul.AgentReputation, runDelta int) {
	if ar.Score < 90 || runDelta <= -10 {
		ar.Tier = "escalated"
		ar.HeavyModelRequired = true
		ar.MandatoryVerifyLoop = true
		return
	}
	if ar.Score >= 105 {
		ar.Tier = "high_trust"
		ar.HeavyModelRequired = false
		ar.MandatoryVerifyLoop = false
		return
	}
	if ar.HeavyModelRequired || ar.Tier == "escalated" {
		if ar.Score >= 95 {
			ar.Tier = "standard"
			ar.HeavyModelRequired = false
			ar.MandatoryVerifyLoop = false
		} else {
			ar.Tier = "escalated"
			ar.HeavyModelRequired = true
			ar.MandatoryVerifyLoop = true
		}
		return
	}
	ar.Tier = "standard"
	ar.HeavyModelRequired = false
	ar.MandatoryVerifyLoop = false
}

func readEvents(path string) ([]models.Event, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var events []models.Event
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev models.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue // tolerate partial/non-JSON lines gracefully
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func analyzeEvents(events []models.Event, agents []models.AgentConfig) eventAnalysis {
	var res eventAnalysis
	res.Events = events

	hasNegative := map[string]bool{}
	blockerCounts := map[string]int{}
	negAgentCounts := map[string]int{}

	// First pass: detect all vetoes, escalations, and tool blocks.
	for _, ev := range events {
		kind := strings.ToLower(strings.TrimSpace(ev.Kind))
		status := strings.ToLower(strings.TrimSpace(ev.Status))
		msg := strings.TrimSpace(ev.Msg)

		switch {
		case kind == "veto":
			target := resolveTargetForVeto(agents, ev)
			if target != "" {
				hasNegative[target] = true
				negAgentCounts[target]++
			}
			res.FlaggedCount++
			res.NegativeCount++
			reason := "Veto issued"
			if msg != "" {
				reason = fmt.Sprintf("Veto: %s", truncateText(msg, 120))
				res.SummaryProblems = append(res.SummaryProblems, reason)
			}
			res.Deltas = append(res.Deltas, eventDelta{
				AgentID: target,
				Kind:    "veto",
				Delta:   -20,
				Reason:  reason,
				Scar:    extractScarFromEvent("veto", msg),
			})

		case kind == "escalation":
			target := resolveTargetForEscalation(agents, ev)
			if target != "" {
				hasNegative[target] = true
				negAgentCounts[target]++
			}
			res.FlaggedCount++
			res.NegativeCount++
			reason := "Escalation raised"
			if msg != "" {
				reason = fmt.Sprintf("Escalation: %s", truncateText(msg, 120))
				res.SummaryProblems = append(res.SummaryProblems, reason)
			}
			res.Deltas = append(res.Deltas, eventDelta{
				AgentID: target,
				Kind:    "escalation",
				Delta:   -10,
				Reason:  reason,
				Scar:    extractScarFromEvent("escalation", msg),
			})

		case kind == "tool_blocked" || status == "blocked":
			target := resolveTargetForBlock(agents, ev)
			if target != "" {
				hasNegative[target] = true
				negAgentCounts[target]++
			}
			res.FlaggedCount++
			res.NegativeCount++
			key := target + ":" + strings.ToLower(strings.TrimSpace(ev.Tool)) + ":" + strings.ToLower(truncateText(msg, 48))
			blockerCounts[key]++
			reason := "Tool or workflow blocked"
			if ev.Tool != "" && msg != "" {
				reason = fmt.Sprintf("Blocked on %s: %s", ev.Tool, truncateText(msg, 100))
			} else if msg != "" {
				reason = fmt.Sprintf("Blocked: %s", truncateText(msg, 120))
			}
			res.SummaryProblems = append(res.SummaryProblems, reason)
			res.Deltas = append(res.Deltas, eventDelta{
				AgentID: target,
				Kind:    "tool_blocked",
				Delta:   -10,
				Reason:  reason,
				Scar:    extractScarFromEvent("blocker", msg),
			})
		}
	}

	for key, count := range blockerCounts {
		if count >= 2 {
			res.RepeatedBlockers = append(res.RepeatedBlockers, fmt.Sprintf("%s (x%d)", key, count))
		}
	}
	sort.Strings(res.RepeatedBlockers)

	// Second pass: award clean signoffs only if target had zero vetoes/blocks.
	for _, ev := range events {
		kind := strings.ToLower(strings.TrimSpace(ev.Kind))
		if kind != "signoff" {
			continue
		}
		target := resolveTargetForSignoff(agents, ev)
		res.FlaggedCount++
		res.SignoffCount++
		if ev.Msg != "" {
			res.SummaryActions = append(res.SummaryActions, fmt.Sprintf("Signoff (%s): %s", target, truncateText(ev.Msg, 100)))
		}
		if target == "" || hasNegative[target] {
			continue
		}
		reason := "Clean signoff with zero vetoes or blocks"
		if ev.Msg != "" {
			reason = fmt.Sprintf("Clean signoff: %s", truncateText(ev.Msg, 100))
		}
		res.Deltas = append(res.Deltas, eventDelta{
			AgentID: target,
			Kind:    "signoff",
			Delta:   10,
			Reason:  reason,
		})
	}

	// Pick primary agent from negative events first, then signoffs.
	bestCount := 0
	var ids []string
	for id := range negAgentCounts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if negAgentCounts[id] > bestCount {
			bestCount = negAgentCounts[id]
			res.PrimaryAgentID = id
		}
	}
	if res.PrimaryAgentID == "" {
		for _, d := range res.Deltas {
			if d.AgentID != "" {
				res.PrimaryAgentID = d.AgentID
				break
			}
		}
	}

	return res
}

func resolveTargetForVeto(agents []models.AgentConfig, ev models.Event) string {
	if id := resolveAgentID(agents, ev.To); id != "" {
		return id
	}
	if id := resolveAgentID(agents, ev.Agent); id != "" {
		return id
	}
	return resolveAgentID(agents, ev.From)
}

func resolveTargetForEscalation(agents []models.AgentConfig, ev models.Event) string {
	if id := resolveAgentID(agents, ev.From); id != "" {
		return id
	}
	return resolveAgentID(agents, ev.Agent)
}

func resolveTargetForBlock(agents []models.AgentConfig, ev models.Event) string {
	if id := resolveAgentID(agents, ev.Agent); id != "" {
		return id
	}
	return resolveAgentID(agents, ev.From)
}

func resolveTargetForSignoff(agents []models.AgentConfig, ev models.Event) string {
	if id := resolveAgentID(agents, ev.To); id != "" {
		return id
	}
	return resolveAgentID(agents, ev.Agent)
}

func resolveAgentID(agents []models.AgentConfig, raw string) string {
	q := strings.TrimSpace(raw)
	if q == "" {
		return ""
	}
	for _, list := range [][]models.AgentConfig{agents, models.DefaultAgents()} {
		for _, a := range list {
			if strings.EqualFold(a.ID, q) || strings.EqualFold(a.Name, q) || strings.EqualFold(a.Role, q) {
				return a.ID
			}
		}
	}
	return ""
}

func extractScarFromEvent(kind, msg string) string {
	m := strings.TrimSpace(msg)
	if m == "" {
		return ""
	}
	m = strings.ReplaceAll(m, "\r\n", " ")
	m = strings.ReplaceAll(m, "\n", " ")
	m = strings.Join(strings.Fields(m), " ")
	return truncateText(fmt.Sprintf("Prevent repeat %s: %s", kind, m), 160)
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return strings.TrimSpace(s[:max-3]) + "..."
}

func mergeNotesFile(cwd string, opts *RetroOptions) error {
	path := opts.NotesFile
	if _, err := os.Stat(path); err != nil && !filepath.IsAbs(path) {
		alt := filepath.Join(cwd, path)
		if _, err2 := os.Stat(alt); err2 == nil {
			path = alt
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read notes file %s: %w", opts.NotesFile, err)
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil
	}

	var unmatched []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(strings.TrimLeft(line, "-* "))
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "agent:"):
			if opts.AgentID == "" {
				opts.AgentID = strings.TrimSpace(trimmed[len("agent:"):])
			}
		case strings.HasPrefix(lower, "edited by:"):
			if opts.EditedBy == "" {
				opts.EditedBy = strings.TrimSpace(trimmed[len("edited by:"):])
			}
		case strings.HasPrefix(lower, "problem:"):
			if opts.Problem == "" {
				opts.Problem = strings.TrimSpace(trimmed[len("problem:"):])
			}
		case strings.HasPrefix(lower, "step-by-step actions:"):
			if opts.Actions == "" {
				opts.Actions = strings.TrimSpace(trimmed[len("step-by-step actions:"):])
			}
		case strings.HasPrefix(lower, "actions:"):
			if opts.Actions == "" {
				opts.Actions = strings.TrimSpace(trimmed[len("actions:"):])
			}
		case strings.HasPrefix(lower, "final outcome:"):
			if opts.Outcome == "" {
				opts.Outcome = strings.TrimSpace(trimmed[len("final outcome:"):])
			}
		case strings.HasPrefix(lower, "outcome:"):
			if opts.Outcome == "" {
				opts.Outcome = strings.TrimSpace(trimmed[len("outcome:"):])
			}
		case strings.HasPrefix(lower, "what we learned:"):
			if opts.Learned == "" {
				opts.Learned = strings.TrimSpace(trimmed[len("what we learned:"):])
			}
		case strings.HasPrefix(lower, "learned:"):
			if opts.Learned == "" {
				opts.Learned = strings.TrimSpace(trimmed[len("learned:"):])
			}
		case strings.HasPrefix(lower, "scar:"):
			if opts.Scar == "" {
				opts.Scar = strings.TrimSpace(trimmed[len("scar:"):])
			}
		case strings.HasPrefix(lower, "delta:"):
			if opts.Delta == 0 {
				if v, err := strconv.Atoi(strings.TrimSpace(trimmed[len("delta:"):])); err == nil {
					opts.Delta = v
				}
			}
		default:
			unmatched = append(unmatched, trimmed)
		}
	}
	if opts.Problem == "" && len(unmatched) > 0 {
		opts.Problem = strings.Join(unmatched, " ")
	}
	return nil
}

var lessonHeadingRe = regexp.MustCompile(`(?m)^##\s+Lesson\s+\d+`)

func appendLessonEntry(path string, agents []models.AgentConfig, opts RetroOptions, analysis eventAnalysis, promoted []PromotedScar, targetAgentID string, now time.Time) error {
	existing := ""
	if raw, err := os.ReadFile(path); err == nil {
		existing = string(raw)
	} else if !os.IsNotExist(err) {
		return err
	}

	if strings.TrimSpace(existing) == "" {
		existing = "# Studio Lessons Learned\n\n> Curated by **CEO & Orchestrator** & **QA Lead & Security Auditor**\n"
	}

	lessonNum := len(lessonHeadingRe.FindAllStringIndex(existing, -1)) + 1

	editedBy := strings.TrimSpace(opts.EditedBy)
	if editedBy == "" {
		editedBy = formatAgentLabel(agents, targetAgentID)
		if editedBy == "" {
			editedBy = "Rit (CEO & Orchestrator)"
		}
	}

	problem := strings.TrimSpace(opts.Problem)
	if problem == "" {
		if len(analysis.SummaryProblems) > 0 {
			problem = strings.Join(analysis.SummaryProblems, "; ")
		} else if analysis.SignoffCount > 0 {
			problem = "Routine phase/session retrospective verification with clean signoffs."
		} else {
			problem = "Retrospective review logged."
		}
	}

	actions := strings.TrimSpace(opts.Actions)
	if actions == "" {
		var parts []string
		parts = append(parts, fmt.Sprintf("Analyzed %d event(s) (%d flagged) in .kora/events.jsonl.", len(analysis.Events), analysis.FlaggedCount))
		if len(analysis.SummaryActions) > 0 {
			parts = append(parts, strings.Join(analysis.SummaryActions, "; "))
		}
		if len(promoted) > 0 {
			parts = append(parts, fmt.Sprintf("Promoted %d scar(s) to global and local SOUL.md and refreshed workspace persona injections.", len(promoted)))
		}
		actions = strings.Join(parts, " ")
	}

	outcome := strings.TrimSpace(opts.Outcome)
	if outcome == "" {
		if analysis.NegativeCount > 0 || opts.Delta < 0 {
			outcome = "Negative signals recorded; reputation ledger and escalation tiers updated."
		} else {
			outcome = "Completed cleanly; reputation ledger and soul memory synchronized."
		}
	}

	learned := strings.TrimSpace(opts.Learned)
	if learned == "" {
		if strings.TrimSpace(opts.Scar) != "" {
			learned = strings.TrimSpace(opts.Scar)
		} else if len(promoted) > 0 {
			learned = promoted[0].Scar
		} else {
			learned = "Maintain verified workflow gates and clear handoffs."
		}
	}

	title := truncateText(problem, 72)
	if opts.RoleOnly {
		editedBy = soul.SanitizeRoleOnly(editedBy, agents)
		title = soul.SanitizeRoleOnly(title, agents)
		problem = soul.SanitizeRoleOnly(problem, agents)
		actions = soul.SanitizeRoleOnly(actions, agents)
		outcome = soul.SanitizeRoleOnly(outcome, agents)
		learned = soul.SanitizeRoleOnly(learned, agents)
		existing = soul.SanitizeRoleOnly(existing, agents)
	}

	entry := fmt.Sprintf(
		"\n---\n\n## Lesson %d: %s\n- **Edited By:** %s\n- **Date:** %s\n- **Problem:** %s\n- **Step-by-Step Actions:** %s\n- **Final Outcome:** %s\n- **What We Learned:** %s\n",
		lessonNum,
		title,
		editedBy,
		now.Format("2006-01-02"),
		problem,
		actions,
		outcome,
		learned,
	)

	updated := strings.TrimRight(existing, "\r\n") + "\n" + entry
	return writeFileAtomic(path, []byte(updated), 0o644)
}

func formatAgentLabel(agents []models.AgentConfig, id string) string {
	for _, list := range [][]models.AgentConfig{agents, models.DefaultAgents()} {
		for _, a := range list {
			if strings.EqualFold(a.ID, id) {
				if a.Name != "" && a.Role != "" && a.Name != a.Role {
					return fmt.Sprintf("%s (%s)", a.Name, a.Role)
				}
				if a.Role != "" {
					return a.Role
				}
				return a.ID
			}
		}
	}
	return id
}

func loadWorkspaceAgents(cwd string) []models.AgentConfig {
	raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "agents.config.json"))
	if err == nil {
		var agents []models.AgentConfig
		if json.Unmarshal(raw, &agents) == nil && len(agents) > 0 {
			return agents
		}
	}
	return models.DefaultAgents()
}

func resolveHomeDir(homeDir string) (string, error) {
	if strings.TrimSpace(homeDir) != "" {
		return homeDir, nil
	}
	return os.UserHomeDir()
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kora-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

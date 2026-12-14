package soul

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"kora/internal/models"
)

const (
	soulMemoryHeader = "## Soul & Scar Memory (NEVER AGAIN)"
	scarsHeader      = "## Promoted Scars (NEVER AGAIN)"
	noScarsLine      = "_No promoted scars yet._"
)

// ReputationEntry records a single deterministic score adjustment for an agent.
type ReputationEntry struct {
	TS      time.Time `json:"ts"`
	Project string    `json:"project"`
	Delta   int       `json:"delta"`
	Reason  string    `json:"reason"`
}

// AgentReputation tracks an agent's cross-project trust score and escalation state.
type AgentReputation struct {
	ID                  string            `json:"id"`
	Score               int               `json:"score"` // starts at 100
	Tier                string            `json:"tier"`  // high_trust (>=105) | standard (90..104) | escalated (<90)
	HeavyModelRequired  bool              `json:"heavy_model_required"`
	MandatoryVerifyLoop bool              `json:"mandatory_verify_loop"`
	History             []ReputationEntry `json:"history"`
}

// ReputationLedger is persisted at ~/.kora/reputation.json.
type ReputationLedger struct {
	SchemaVersion string                     `json:"schema_version"`
	UpdatedAt     time.Time                  `json:"updated_at"`
	Agents        map[string]AgentReputation `json:"agents"`
}

// GlobalSoulsDir returns <homeDir>/.kora/souls.
func GlobalSoulsDir(homeDir string) string {
	return filepath.Join(homeDir, ".kora", "souls")
}

// LocalSoulsDir returns <cwd>/.kora/souls.
func LocalSoulsDir(cwd string) string {
	return filepath.Join(cwd, ".kora", "souls")
}

// DefaultNonNegotiables returns seed craft rules for a given agent.
func DefaultNonNegotiables(agent models.AgentConfig) string {
	switch strings.ToLower(strings.TrimSpace(agent.ID)) {
	case "rit":
		return "Never execute specialist code or UI inline; enforce phase gates, subagent delegation, and verifiable exit criteria."
	case "raj":
		return "Enforce PROJECT_MODE budget caps strictly; veto unapproved paid services or unbounded cloud spend."
	case "harsh":
		return "Verify runtime, OS, and competitor facts with primary sources before recommending technical choices."
	case "susu":
		return "Lock clear MoSCoW scope, explicit non-goals, and empty-state user flows with zero fake seed data."
	case "isha":
		return "Lock layout, navigation, conditional hardware controls, and tool API limits before generating screens."
	case "prash":
		return "Keep architecture boring, verify APIs via official docs before coding, and isolate failure modes."
	case "shardy":
		return "Hold strict merge/release veto; keep AUDIT.md out of public docs/ and require live verification evidence."
	case "disha":
		return "Provision missing skills/MCPs cleanly, cache to vault, and trigger roundtable alignment before execution."
	case "hritik":
		return "Ground positioning, pricing, and funnel metrics in verified user value without fabricated claims."
	case "deven":
		return "Ship concise, authentic product storytelling backed by real verified product captures."
	case "sumedh":
		return "Own all app icons, safe-zone masks, backgrounds, vector/raster optimization, decks, and promo media."
	case "tejas":
		return "Define measurable eval baselines before tuning prompts or models; never bypass privacy/budget rules."
	case "vish":
		return "Audit smart contracts, ABIs, and wallet boundaries before deployment; never expose private keys."
	case "chetas":
		return "Validate inputs at boundaries, enforce authz/SSRF guards, and back every endpoint with automated tests."
	case "ayush":
		return "Inspect rendered UI across target viewports before handoff; never ship fake seed data in user onboarding."
	case "mohit":
		return "Test real mobile builds on target devices/emulators and respect platform safe zones and lifecycle states."
	case "gurya":
		return "Verify native/desktop builds on target OS runtimes with clean permissions, packaging, and error states."
	case "vicky":
		return "Verify QA tool readiness upfront and run automated suites against real production-mode builds."
	case "sarth":
		return "Test only live running GUIs as a black-box end-user, capturing real visual and runtime evidence."
	case "prem":
		return "Verify health checks, env config, rollback paths, and zero-downtime release gates before launch."
	default:
		if strings.TrimSpace(agent.SystemPrompt) != "" {
			return strings.TrimSpace(agent.SystemPrompt)
		}
		if strings.TrimSpace(agent.Role) != "" {
			return fmt.Sprintf("Uphold %s craft standards and verify outputs before handoff.", agent.Role)
		}
		return "Verify outputs cleanly and never repeat documented mistakes."
	}
}

type parsedSoul struct {
	NonNegotiables string
	Scars          []string
}

// EnsureGlobalSouls ensures <homeDir>/.kora/souls/<agent_id>.md exists for each agent.
// Existing global soul files and their promoted scars are preserved untouched.
func EnsureGlobalSouls(homeDir string, agents []models.AgentConfig) error {
	resolvedHome, err := resolveHomeDir(homeDir)
	if err != nil {
		return err
	}
	if len(agents) == 0 {
		agents = models.DefaultAgents()
	}
	dir := GlobalSoulsDir(resolvedHome)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, a := range agents {
		if strings.TrimSpace(a.ID) == "" {
			continue
		}
		p := filepath.Join(dir, a.ID+".md")
		if _, err := os.Stat(p); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		content := renderSoulMarkdown(a, DefaultNonNegotiables(a), nil)
		if err := writeFileAtomic(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// SyncLocalSouls ensures global souls exist and merges global + local scars (deduplicated)
// into <cwd>/.kora/souls/<agent_id>.md.
func SyncLocalSouls(cwd, homeDir string, agents []models.AgentConfig) error {
	if strings.TrimSpace(cwd) == "" {
		return fmt.Errorf("cwd is required")
	}
	if len(agents) == 0 {
		agents = loadWorkspaceAgents(cwd)
	}
	resolvedHome, err := resolveHomeDir(homeDir)
	if err != nil {
		return err
	}
	if err := EnsureGlobalSouls(resolvedHome, agents); err != nil {
		return err
	}

	globalDir := GlobalSoulsDir(resolvedHome)
	localDir := LocalSoulsDir(cwd)
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return err
	}

	for _, a := range agents {
		if strings.TrimSpace(a.ID) == "" {
			continue
		}
		globalParsed := readParsedSoul(filepath.Join(globalDir, a.ID+".md"))
		localParsed := readParsedSoul(filepath.Join(localDir, a.ID+".md"))

		nonNeg := localParsed.NonNegotiables
		if nonNeg == "" {
			nonNeg = globalParsed.NonNegotiables
		}
		if nonNeg == "" {
			nonNeg = DefaultNonNegotiables(a)
		}

		mergedScars := mergeScars(globalParsed.Scars, localParsed.Scars)
		content := renderSoulMarkdown(a, nonNeg, mergedScars)
		if err := writeFileAtomic(filepath.Join(localDir, a.ID+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// AppendScar idempotently appends "- NEVER AGAIN: <scar>" to both global and local soul files.
func AppendScar(cwd, homeDir, agentID, scar string) error {
	id := strings.ToLower(strings.TrimSpace(agentID))
	if id == "" {
		return fmt.Errorf("agentID is required")
	}
	cleanedScar := normalizeScarText(scar)
	if cleanedScar == "" {
		return fmt.Errorf("scar text is required")
	}

	agent := findAgentMeta(cwd, id)

	resolvedHome, err := resolveHomeDir(homeDir)
	if err != nil {
		return err
	}
	if resolvedHome != "" {
		globalPath := filepath.Join(GlobalSoulsDir(resolvedHome), id+".md")
		if err := appendScarToFile(globalPath, agent, cleanedScar); err != nil {
			return err
		}
	}

	if strings.TrimSpace(cwd) != "" {
		localPath := filepath.Join(LocalSoulsDir(cwd), id+".md")
		if err := appendScarToFile(localPath, agent, cleanedScar); err != nil {
			return err
		}
	}
	return nil
}

// InjectSoulsIntoWorkspace updates .agents/personas/<id>.md, .claude/agents/<id>.md,
// and .kora/agents.config.json (when present) with Soul/Scar memory and reputation escalation flags.
func InjectSoulsIntoWorkspace(cwd string, agents []models.AgentConfig, rep *ReputationLedger, roleOnly bool) error {
	if strings.TrimSpace(cwd) == "" {
		return fmt.Errorf("cwd is required")
	}
	if len(agents) == 0 {
		agents = loadWorkspaceAgents(cwd)
	}

	localDir := LocalSoulsDir(cwd)
	for _, a := range agents {
		if strings.TrimSpace(a.ID) == "" {
			continue
		}
		parsed := readParsedSoul(filepath.Join(localDir, a.ID+".md"))
		nonNeg := parsed.NonNegotiables
		if nonNeg == "" {
			nonNeg = DefaultNonNegotiables(a)
		}

		var ar *AgentReputation
		if rep != nil && rep.Agents != nil {
			if entry, ok := rep.Agents[a.ID]; ok {
				copyEntry := entry
				ar = &copyEntry
			}
		}

		block := renderInjectedBlock(a, nonNeg, parsed.Scars, ar, agents, roleOnly)

		for _, targetPath := range []string{
			filepath.Join(cwd, ".agents", "personas", a.ID+".md"),
			filepath.Join(cwd, ".claude", "agents", a.ID+".md"),
		} {
			raw, err := os.ReadFile(targetPath)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return err
			}
			updated := upsertMarkdownSection(string(raw), soulMemoryHeader, block)
			if err := writeFileAtomic(targetPath, []byte(updated), 0o644); err != nil {
				return err
			}
		}
	}

	// Update .kora/agents.config.json if present without breaking existing fields.
	cfgPath := filepath.Join(models.ResolveWriteStateDir(cwd), "agents.config.json")
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var cfgAgents []models.AgentConfig
	if err := json.Unmarshal(rawCfg, &cfgAgents); err != nil {
		return fmt.Errorf("parse %s: %w", cfgPath, err)
	}
	for i := range cfgAgents {
		if cfgAgents[i].Profile == nil {
			cfgAgents[i].Profile = map[string]any{}
		}
		escalated := false
		if rep != nil && rep.Agents != nil {
			if ar, ok := rep.Agents[cfgAgents[i].ID]; ok && ar.HeavyModelRequired {
				escalated = true
			}
		}
		if escalated {
			cfgAgents[i].Profile["model_tier"] = "heavy"
			cfgAgents[i].Profile["mandatory_verify_loop"] = "true"
		} else {
			cfgAgents[i].Profile["model_tier"] = "standard"
			cfgAgents[i].Profile["mandatory_verify_loop"] = "false"
		}
	}
	out, err := json.MarshalIndent(cfgAgents, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(cfgPath, append(out, '\n'), 0o644)
}

// SanitizeRoleOnly replaces personal agent names in text with Role Titles using word boundaries.
func SanitizeRoleOnly(input string, agents []models.AgentConfig) string {
	if input == "" {
		return input
	}
	type pair struct {
		from string
		to   string
	}
	var pairs []pair
	seen := map[string]bool{}
	for _, list := range [][]models.AgentConfig{agents, models.DefaultAgents()} {
		for _, a := range list {
			if a.Name == "" || a.Role == "" || a.Name == a.Role || seen[a.Name] {
				continue
			}
			seen[a.Name] = true
			pairs = append(pairs, pair{from: a.Name, to: a.Role})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		return len(pairs[i].from) > len(pairs[j].from)
	})
	out := input
	for _, p := range pairs {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(p.from) + `\b`)
		out = re.ReplaceAllString(out, p.to)
	}
	return out
}

func appendScarToFile(path string, agent models.AgentConfig, scar string) error {
	parsed := readParsedSoul(path)
	nonNeg := parsed.NonNegotiables
	if nonNeg == "" {
		nonNeg = DefaultNonNegotiables(agent)
	}
	merged := mergeScars(parsed.Scars, []string{scar})
	content := renderSoulMarkdown(agent, nonNeg, merged)
	return writeFileAtomic(path, []byte(content), 0o644)
}

func renderSoulMarkdown(agent models.AgentConfig, nonNegotiables string, scars []string) string {
	name := strings.TrimSpace(agent.Name)
	if name == "" {
		name = agent.ID
	}
	role := strings.TrimSpace(agent.Role)
	if role == "" {
		role = "Specialist"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Soul: %s (%s)\n", name, role))
	b.WriteString(fmt.Sprintf("- **ID:** %s\n", agent.ID))
	b.WriteString(fmt.Sprintf("- **Non-Negotiables:** %s\n\n", strings.TrimSpace(nonNegotiables)))
	b.WriteString(scarsHeader + "\n")
	if len(scars) == 0 {
		b.WriteString(noScarsLine + "\n")
	} else {
		for _, s := range scars {
			b.WriteString("- NEVER AGAIN: " + s + "\n")
		}
	}
	return b.String()
}

func renderInjectedBlock(agent models.AgentConfig, nonNeg string, scars []string, rep *AgentReputation, agents []models.AgentConfig, roleOnly bool) string {
	var b strings.Builder
	b.WriteString(soulMemoryHeader + "\n")
	nonNegText := strings.TrimSpace(nonNeg)
	if roleOnly {
		nonNegText = SanitizeRoleOnly(nonNegText, agents)
	}
	b.WriteString("- **Non-Negotiables:** " + nonNegText + "\n")

	if rep != nil && rep.HeavyModelRequired {
		b.WriteString(fmt.Sprintf("- **Reputation:** [ESCALATED: KORA_HEAVY_MODEL + Mandatory Verify Loop] (Score: %d | Tier: %s)\n", rep.Score, rep.Tier))
	} else if rep != nil {
		tier := rep.Tier
		if tier == "" {
			tier = "standard"
		}
		b.WriteString(fmt.Sprintf("- **Reputation:** Score: %d | Tier: %s\n", rep.Score, tier))
	} else {
		b.WriteString("- **Reputation:** Score: 100 | Tier: standard\n")
	}

	if len(scars) == 0 {
		b.WriteString("- " + noScarsLine + "\n")
	} else {
		for _, s := range scars {
			line := s
			if roleOnly {
				line = SanitizeRoleOnly(line, agents)
			}
			b.WriteString("- NEVER AGAIN: " + line + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func upsertMarkdownSection(existing, header, newBlock string) string {
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	start := -1
	end := len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) == header {
			start = i
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "## ") {
					end = j
					break
				}
			}
			break
		}
	}

	if start == -1 {
		trimmed := strings.TrimRight(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
		if trimmed == "" {
			return newBlock + "\n"
		}
		return trimmed + "\n\n" + newBlock + "\n"
	}

	var before []string
	before = append(before, lines[:start]...)
	for len(before) > 0 && strings.TrimSpace(before[len(before)-1]) == "" {
		before = before[:len(before)-1]
	}

	var after []string
	if end < len(lines) {
		after = append(after, lines[end:]...)
		for len(after) > 0 && strings.TrimSpace(after[0]) == "" {
			after = after[1:]
		}
	}

	var parts []string
	if len(before) > 0 {
		parts = append(parts, strings.Join(before, "\n"))
	}
	parts = append(parts, newBlock)
	if len(after) > 0 {
		parts = append(parts, strings.Join(after, "\n"))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func readParsedSoul(path string) parsedSoul {
	raw, err := os.ReadFile(path)
	if err != nil {
		return parsedSoul{}
	}
	var res parsedSoul
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- **Non-Negotiables:**") {
			res.NonNegotiables = strings.TrimSpace(strings.TrimPrefix(trimmed, "- **Non-Negotiables:**"))
			continue
		}
		if scar, ok := parseScarLine(trimmed); ok {
			key := strings.ToLower(scar)
			if !seen[key] {
				seen[key] = true
				res.Scars = append(res.Scars, scar)
			}
		}
	}
	return res
}

func parseScarLine(trimmed string) (string, bool) {
	if !strings.HasPrefix(trimmed, "-") && !strings.HasPrefix(trimmed, "*") {
		return "", false
	}
	body := strings.TrimSpace(strings.TrimLeft(trimmed, "-*"))
	if len(body) < len("NEVER AGAIN:") {
		return "", false
	}
	if !strings.EqualFold(body[:len("NEVER AGAIN:")], "NEVER AGAIN:") {
		return "", false
	}
	scar := normalizeScarText(body[len("NEVER AGAIN:"):])
	if scar == "" {
		return "", false
	}
	return scar, true
}

func normalizeScarText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	for {
		trimmed := strings.TrimSpace(strings.TrimLeft(s, "-*"))
		if len(trimmed) >= len("NEVER AGAIN:") && strings.EqualFold(trimmed[:len("NEVER AGAIN:")], "NEVER AGAIN:") {
			s = strings.TrimSpace(trimmed[len("NEVER AGAIN:"):])
			continue
		}
		s = trimmed
		break
	}
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func mergeScars(groups ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range groups {
		for _, raw := range g {
			s := normalizeScarText(raw)
			if s == "" {
				continue
			}
			key := strings.ToLower(s)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, s)
		}
	}
	return out
}

func findAgentMeta(cwd, id string) models.AgentConfig {
	for _, a := range loadWorkspaceAgents(cwd) {
		if strings.EqualFold(a.ID, id) {
			return a
		}
	}
	for _, a := range models.DefaultAgents() {
		if strings.EqualFold(a.ID, id) {
			return a
		}
	}
	return models.AgentConfig{ID: id, Name: id, Role: "Specialist"}
}

func loadWorkspaceAgents(cwd string) []models.AgentConfig {
	if strings.TrimSpace(cwd) != "" {
		raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "agents.config.json"))
		if err == nil {
			var agents []models.AgentConfig
			if json.Unmarshal(raw, &agents) == nil && len(agents) > 0 {
				return agents
			}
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

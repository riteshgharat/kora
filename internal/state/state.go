package state

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"kora/internal/models"
	"kora/internal/store"
)

var ValidModes = []string{"roundtable", "tinkering", "evaluation", "launch"}

var modePhase = map[string]int{
	"roundtable": 1,
	"tinkering":  2,
	"evaluation": 3,
	"launch":     4,
}

var modeRegion = map[string]string{
	"roundtable": "war_room",
	"tinkering":  "maker_lab",
	"evaluation": "qa_track",
	"launch":     "mission_control",
}

// IsValidActiveMode returns true if m is one of roundtable|tinkering|evaluation|launch.
func IsValidActiveMode(m string) bool {
	_, ok := modePhase[m]
	return ok
}

// TransitionResult summarizes a mode transition.
type TransitionResult struct {
	FromMode string `json:"from_mode"`
	ToMode   string `json:"to_mode"`
	Region   string `json:"region"`
	Forced   bool   `json:"forced"`
}

// TransitionMode validates exit gates (unless force=true) and updates project state via SQLite OCC.
func TransitionMode(cwd, targetMode string, force bool) (*TransitionResult, error) {
	targetMode = strings.ToLower(strings.TrimSpace(targetMode))
	if !IsValidActiveMode(targetMode) {
		return nil, fmt.Errorf("invalid mode %q (expected roundtable|tinkering|evaluation|launch)", targetMode)
	}

	dbStore, err := store.Open(cwd)
	if err != nil {
		return nil, fmt.Errorf("open state store: %w", err)
	}
	defer dbStore.Close()

	st, ver, err := dbStore.GetProjectState()
	if err != nil {
		return nil, fmt.Errorf("read project state: %w", err)
	}
	if ver == 0 {
		return nil, fmt.Errorf("read PROJECT_STATE.json: not initialized")
	}
	from := st.ActiveMode
	if from == "" {
		from = "roundtable"
	}

	// Only enforce exit gates when advancing forward (unless forced).
	if !force && modePhase[targetMode] > modePhase[from] {
		for r := modePhase[from]; r < modePhase[targetMode]; r++ {
			if err := CheckExitGate(cwd, ValidModes[r-1]); err != nil {
				return nil, err
			}
		}
	}

	st.ActiveMode = targetMode
	st.CurrentPhase = modePhase[targetMode]
	st.UpdatedAt = time.Now().UTC()
	if _, err := dbStore.UpdateProjectStateOCC(ver, st); err != nil {
		return nil, err
	}
	_ = exportProjectStateSnapshot(cwd, st)

	ceoName := "Rit"
	if cfgRaw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "agents.config.json")); err == nil {
		var agents []models.AgentConfig
		if json.Unmarshal(cfgRaw, &agents) == nil {
			ceoName = models.CEOAgentName(agents)
		}
	}

	ev := models.Event{
		TS:       time.Now().UTC(),
		Agent:    ceoName,
		Role:     "CEO & Orchestrator",
		Region:   modeRegion[targetMode],
		Status:   "active",
		Kind:     "mode_changed",
		From:     from,
		To:       targetMode,
		Tool:     "kora-mode",
		ToolType: "cli",
		Msg:      fmt.Sprintf("Mode transitioned: %s -> %s", from, targetMode),
	}
	_ = appendEventWithStore(dbStore, cwd, ev)

	return &TransitionResult{
		FromMode: from,
		ToMode:   targetMode,
		Region:   modeRegion[targetMode],
		Forced:   force,
	}, nil
}

// PhaseSpec describes one of the 7 SDLC delivery phases.
type PhaseSpec struct {
	Phase  int    `json:"phase"`
	Name   string `json:"name"`
	Mode   string `json:"mode"`
	Lead   string `json:"lead"`
	Region string `json:"region"`
}

// PhaseSpecs defines the canonical 1..7 SDLC phases.
var PhaseSpecs = []PhaseSpec{
	{Phase: 1, Name: "Discovery & Roundtable", Mode: "roundtable", Lead: "Susu", Region: "war_room"},
	{Phase: 2, Name: "UI/UX Research & Design", Mode: "tinkering", Lead: "Isha", Region: "maker_lab"},
	{Phase: 3, Name: "Architecture & Contracts", Mode: "tinkering", Lead: "Prash", Region: "war_room"},
	{Phase: 4, Name: "Implementation", Mode: "tinkering", Lead: "Prash", Region: "maker_lab"},
	{Phase: 5, Name: "QA & Security Audit", Mode: "evaluation", Lead: "Shardy", Region: "qa_track"},
	{Phase: 6, Name: "Build, Deploy & SRE", Mode: "launch", Lead: "Prem", Region: "mission_control"},
	{Phase: 7, Name: "Growth, GTM & Retro", Mode: "launch", Lead: "Hritik", Region: "mission_control"},
}

// PhaseSpecFor returns the PhaseSpec for a phase in 1..7.
func PhaseSpecFor(phase int) (PhaseSpec, bool) {
	if phase < 1 || phase > len(PhaseSpecs) {
		return PhaseSpec{}, false
	}
	return PhaseSpecs[phase-1], true
}

// PhaseResult summarizes a phase transition performed by SetPhase.
type PhaseResult struct {
	FromPhase int    `json:"from_phase"`
	ToPhase   int    `json:"to_phase"`
	PhaseName string `json:"phase_name"`
	FromMode  string `json:"from_mode"`
	ToMode    string `json:"to_mode"`
	Lead      string `json:"lead"`
	Region    string `json:"region"`
	Forced    bool   `json:"forced"`
}

// SetPhase validates 1..7, enforces forward mode exit gates when !force,
// atomically syncs PROJECT_STATE.json, vdocs/PHASES.md, and vdocs/Active_Context.md,
// and appends a mode_changed or handoff event to .kora/events.jsonl.
func SetPhase(cwd string, phase int, force bool) (*PhaseResult, error) {
	spec, ok := PhaseSpecFor(phase)
	if !ok {
		return nil, fmt.Errorf("invalid phase %d (expected 1..7)", phase)
	}

	dbStore, err := store.Open(cwd)
	if err != nil {
		return nil, fmt.Errorf("open state store: %w", err)
	}
	defer dbStore.Close()

	st, ver, err := dbStore.GetProjectState()
	if err != nil {
		return nil, fmt.Errorf("read project state: %w", err)
	}
	if ver == 0 {
		return nil, fmt.Errorf("read PROJECT_STATE.json: not initialized")
	}

	fromMode := st.ActiveMode
	if fromMode == "" || !IsValidActiveMode(fromMode) {
		fromMode = "roundtable"
	}
	fromPhase := st.CurrentPhase
	if fromPhase < 1 || fromPhase > len(PhaseSpecs) {
		fromPhase = modePhase[fromMode]
	}

	targetMode := spec.Mode
	if !force && modePhase[targetMode] > modePhase[fromMode] {
		for r := modePhase[fromMode]; r < modePhase[targetMode]; r++ {
			if err := CheckExitGate(cwd, ValidModes[r-1]); err != nil {
				return nil, err
			}
		}
	}

	now := time.Now().UTC()
	st.CurrentPhase = phase
	st.ActiveMode = targetMode
	st.UpdatedAt = now
	if _, err := dbStore.UpdateProjectStateOCC(ver, st); err != nil {
		return nil, err
	}
	_ = exportProjectStateSnapshot(cwd, st)

	vdocsDir := filepath.Join(models.ResolveWriteStateDir(cwd), "vdocs")
	phasesPath := filepath.Join(vdocsDir, "PHASES.md")
	if err := atomicWriteFile(phasesPath, []byte(renderPhasesMarkdown(spec, now))); err != nil {
		return nil, err
	}

	activeCtxPath := filepath.Join(vdocsDir, "Active_Context.md")
	existingCtx, _ := os.ReadFile(activeCtxPath)
	if err := atomicWriteFile(activeCtxPath, []byte(renderActiveContextMarkdown(spec, now, string(existingCtx)))); err != nil {
		return nil, err
	}

	actorName := spec.Lead
	if cfgRaw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "agents.config.json")); err == nil {
		var agents []models.AgentConfig
		if json.Unmarshal(cfgRaw, &agents) == nil {
			if fromMode != targetMode {
				actorName = models.CEOAgentName(agents)
			}
		}
	}

	kind := "handoff"
	fromRef := fmt.Sprintf("phase-%d", fromPhase)
	toRef := fmt.Sprintf("phase-%d", phase)
	msg := fmt.Sprintf("Phase set: Phase %d (%s, lead: %s)", phase, spec.Name, spec.Lead)
	if prevSpec, ok := PhaseSpecFor(fromPhase); ok && fromMode == targetMode {
		fromRef = prevSpec.Lead
		toRef = spec.Lead
	}
	if fromMode != targetMode {
		kind = "mode_changed"
		fromRef = fromMode
		toRef = targetMode
		msg = fmt.Sprintf("Phase set: Phase %d (%s) — mode %s -> %s", phase, spec.Name, fromMode, targetMode)
	}

	ev := models.Event{
		TS:       now,
		Agent:    actorName,
		Role:     "CEO & Orchestrator",
		Region:   spec.Region,
		Status:   "active",
		Kind:     kind,
		From:     fromRef,
		To:       toRef,
		Tool:     "kora-phase",
		ToolType: "cli",
		Msg:      msg,
	}
	if kind == "handoff" {
		ev.Role = "Phase Lead"
	}
	_ = appendEventWithStore(dbStore, cwd, ev)

	return &PhaseResult{
		FromPhase: fromPhase,
		ToPhase:   phase,
		PhaseName: spec.Name,
		FromMode:  fromMode,
		ToMode:    targetMode,
		Lead:      spec.Lead,
		Region:    spec.Region,
		Forced:    force,
	}, nil
}

func renderPhasesMarkdown(active PhaseSpec, now time.Time) string {
	var b strings.Builder
	b.WriteString("# Delivery Phases & Quality Gates\n\n")
	b.WriteString(fmt.Sprintf("- **Active Mode**: `%s`\n", active.Mode))
	b.WriteString(fmt.Sprintf("- **Current Phase**: Phase %d — %s\n", active.Phase, active.Name))
	b.WriteString(fmt.Sprintf("- **Active Lead**: %s\n", active.Lead))
	b.WriteString(fmt.Sprintf("- **UpdatedAt**: %s\n\n", now.Format(time.RFC3339)))
	b.WriteString("| Phase | Name | Mode | Lead | Region | Status |\n")
	b.WriteString("| :--- | :--- | :--- | :--- | :--- | :--- |\n")
	for _, p := range PhaseSpecs {
		status := "[PENDING]"
		switch {
		case p.Phase < active.Phase:
			status = "[DONE]"
		case p.Phase == active.Phase:
			status = "[ACTIVE]"
		}
		b.WriteString(fmt.Sprintf("| %d | %s | `%s` | %s | `%s` | %s |\n", p.Phase, p.Name, p.Mode, p.Lead, p.Region, status))
	}
	return b.String()
}

func renderActiveContextMarkdown(active PhaseSpec, now time.Time, existing string) string {
	customNotes := extractActiveContextNotes(existing)
	var b strings.Builder
	b.WriteString("# Active Context\n\n")
	b.WriteString("- **Studio**: `kora`\n")
	b.WriteString(fmt.Sprintf("- **Current Phase**: Phase %d — %s\n", active.Phase, active.Name))
	b.WriteString(fmt.Sprintf("- **Active Mode**: `%s`\n", active.Mode))
	b.WriteString(fmt.Sprintf("- **Active Lead**: %s\n", active.Lead))
	b.WriteString(fmt.Sprintf("- **Region**: `%s`\n", active.Region))
	b.WriteString(fmt.Sprintf("- **UpdatedAt**: %s\n", now.Format(time.RFC3339)))
	if customNotes != "" {
		b.WriteString("\n")
		b.WriteString(customNotes)
		if !strings.HasSuffix(customNotes, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func extractActiveContextNotes(existing string) string {
	if strings.TrimSpace(existing) == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	var kept []string
	inHeader := true
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inHeader {
			if trimmed == "" || trimmed == "# Active Context" || isManagedContextBullet(trimmed) {
				continue
			}
			inHeader = false
		}
		kept = append(kept, line)
	}
	return strings.TrimRight(strings.Join(kept, "\n"), "\n")
}

func isManagedContextBullet(trimmed string) bool {
	for _, prefix := range []string{
		"- **Studio**:",
		"- **Current Phase**:",
		"- **Active Mode**:",
		"- **Active Lead**:",
		"- **Region**:",
		"- **UpdatedAt**:",
		"- **Updated**:",
	} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func atomicWriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// CheckExitGate verifies the required artifacts for leaving a mode.
func CheckExitGate(cwd, currentMode string) error {
	switch currentMode {
	case "roundtable":
		for _, rel := range []string{
			filepath.Join("docs", "PRD.md"),
			filepath.Join("docs", "SECURITY.md"),
			filepath.Join(".kora", "vdocs", "BUDGET.md"),
		} {
			if !hasSubstantiveContent(filepath.Join(cwd, rel)) {
				return fmt.Errorf("roundtable exit gate blocked: %s is missing or empty", filepath.ToSlash(rel))
			}
		}
	case "tinkering":
		for _, rel := range []string{
			filepath.Join("docs", "DESIGN.md"),
			filepath.Join("docs", "ARCHITECTURE.md"),
		} {
			if !hasSubstantiveContent(filepath.Join(cwd, rel)) {
				return fmt.Errorf("tinkering exit gate blocked: %s is missing or empty", filepath.ToSlash(rel))
			}
		}
	case "evaluation":
		if !hasSubstantiveContent(filepath.Join(models.ResolveReadStateDir(cwd), "vdocs", "EVAL_REPORT.md")) {
			return fmt.Errorf("evaluation exit gate blocked: .kora/vdocs/EVAL_REPORT.md is missing or empty")
		}
		audit := SummarizeAudit(cwd)
		if audit.Exists && audit.Critical > 0 {
			return fmt.Errorf("evaluation exit gate blocked: .kora/vdocs/AUDIT.md has %d open Critical finding(s)", audit.Critical)
		}
	}
	return nil
}

// SummarizeAudit parses .kora/vdocs/AUDIT.md and counts Critical/High/Medium/Low findings.
func SummarizeAudit(cwd string) models.AuditSummary {
	p := filepath.Join(models.ResolveReadStateDir(cwd), "vdocs", "AUDIT.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		return models.AuditSummary{Exists: false, Verdict: "NOT_PRESENT"}
	}
	sum := models.AuditSummary{Exists: true, Verdict: "PASS"}
	for _, line := range strings.Split(string(raw), "\n") {
		u := strings.ToUpper(line)
		switch {
		case strings.Contains(u, "[CRITICAL]") || strings.Contains(u, "SEVERITY: CRITICAL"):
			sum.Critical++
		case strings.Contains(u, "[HIGH]") || strings.Contains(u, "SEVERITY: HIGH"):
			sum.High++
		case strings.Contains(u, "[MEDIUM]") || strings.Contains(u, "SEVERITY: MEDIUM"):
			sum.Medium++
		case strings.Contains(u, "[LOW]") || strings.Contains(u, "SEVERITY: LOW"):
			sum.Low++
		}
	}
	if sum.Critical > 0 {
		sum.Verdict = "FAIL"
	}
	return sum
}

// SecretFinding records a masked secret match (first 4 chars + file:line).
type SecretFinding struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Masked string `json:"masked"`
}

// ScrubResult summarizes `kora scrub`.
type ScrubResult struct {
	NamesReplaced    int             `json:"names_replaced"`
	FilesModified    int             `json:"files_modified"`
	AuditBlocked     bool            `json:"audit_blocked"`
	AuditReason      string          `json:"audit_reason,omitempty"`
	SecretsFound     []SecretFinding `json:"secrets_found,omitempty"`
	MediaFiles       []string        `json:"media_files,omitempty"`
	InstructionLeaks []string        `json:"instruction_leaks,omitempty"`
}

var secretRegexes = []*regexp.Regexp{
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}`),
	regexp.MustCompile(`fc-[A-Za-z0-9_-]{16,}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`AIza[0-9A-Za-z_-]{20,}`),
	regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
}

var namedSecretRegex = regexp.MustCompile(`(?i)\b(STITCH_API_KEY|FIRECRAWL_API_KEY)\s*[:=]\s*["']?([A-Za-z0-9._-]{8,})["']?`)

var binaryMediaExts = map[string]bool{
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true, ".m4v": true,
	".mp3": true, ".wav": true, ".flac": true, ".ogg": true, ".aac": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".ico": true, ".tiff": true,
	".psd": true, ".fig": true, ".sketch": true,
}

// Scrub replaces personal agent names in docs/*.md with Role Titles, blocks AUDIT.md in docs/ or Git,
// flags binary media files in docs/, and flags unmasked secret patterns (masked to first 4 chars + file:line).
func Scrub(cwd string, agents []models.AgentConfig) (*ScrubResult, error) {
	res := &ScrubResult{}

	// 1. Block AUDIT.md in docs/ or tracked in Git
	if _, err := os.Stat(filepath.Join(cwd, "docs", "AUDIT.md")); err == nil {
		res.AuditBlocked = true
		res.AuditReason = "docs/AUDIT.md must never be placed in public docs/ (keep in git-ignored .kora/vdocs/AUDIT.md)"
	}
	if isTrackedInGit(cwd, ".kora/vdocs/AUDIT.md") || isTrackedInGit(cwd, ".varena/vdocs/AUDIT.md") || isTrackedInGit(cwd, "vdocs/AUDIT.md") || isTrackedInGit(cwd, "docs/AUDIT.md") {
		res.AuditBlocked = true
		res.AuditReason = "AUDIT.md is tracked/staged in Git; remove it from Git index immediately"
	}

	// 2. Scrub personal agent names in docs/*.md, flag binary media files, and scan for unmasked secrets
	docsDir := filepath.Join(cwd, "docs")
	if info, statErr := os.Stat(docsDir); statErr == nil && info.IsDir() {
		err := filepath.WalkDir(docsDir, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(cwd, p)
			if err != nil {
				rel = p
			}
			rel = filepath.ToSlash(rel)
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if binaryMediaExts[ext] {
				res.MediaFiles = append(res.MediaFiles, rel)
				return nil
			}
			if ext != ".md" && ext != ".txt" && ext != ".json" && ext != ".yaml" && ext != ".yml" {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			content := string(raw)

			// Scan for unmasked secrets
			res.SecretsFound = append(res.SecretsFound, scanSecrets(rel, content)...)

			if ext != ".md" {
				return nil
			}

			// Replace personal agent names with Role Titles in docs/*.md
			updated := content
			fileReps := 0
			for _, a := range agents {
				if a.Name == "" || a.Role == "" {
					continue
				}
				re := regexp.MustCompile(`\b` + regexp.QuoteMeta(a.Name) + `\b`)
				matches := re.FindAllStringIndex(updated, -1)
				if len(matches) > 0 {
					updated = re.ReplaceAllString(updated, a.Role)
					fileReps += len(matches)
				}
			}
			if fileReps > 0 {
				if err := os.WriteFile(p, []byte(updated), 0o644); err != nil {
					return err
				}
				res.NamesReplaced += fileReps
				res.FilesModified++
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("cannot scan docs/: %w", err)
		}
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("cannot read docs/: %w", statErr)
	}

	// 3. Also scan .kora/events.jsonl for unmasked secrets
	if raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "events.jsonl")); err == nil {
		res.SecretsFound = append(res.SecretsFound, scanSecrets(".kora/events.jsonl", string(raw))...)
	}

	// 4. Block tracked/staged AGENTS.md, CLAUDE.md, Rules.md if they contain personal agent names
	var personalNames []string
	seenNames := map[string]bool{}
	for _, list := range [][]models.AgentConfig{agents, models.DefaultAgents()} {
		for _, a := range list {
			if a.Name == "" || a.Name == a.Role || seenNames[a.Name] {
				continue
			}
			seenNames[a.Name] = true
			personalNames = append(personalNames, a.Name)
		}
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "Rules.md"} {
		if !isTrackedOrStagedInGit(cwd, rel) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(cwd, rel))
		if err != nil {
			continue
		}
		body := string(raw)
		for _, name := range personalNames {
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
			if re.MatchString(body) {
				res.InstructionLeaks = append(res.InstructionLeaks, rel)
				break
			}
		}
	}

	return res, nil
}

func scanSecrets(relFile, content string) []SecretFinding {
	var out []SecretFinding
	lines := strings.Split(content, "\n")
	for idx, line := range lines {
		matchedLine := false
		for _, re := range secretRegexes {
			if m := re.FindString(line); m != "" {
				prefix := m
				if len(prefix) > 4 {
					prefix = prefix[:4]
				}
				out = append(out, SecretFinding{
					File:   relFile,
					Line:   idx + 1,
					Masked: prefix + "****",
				})
				matchedLine = true
			}
		}
		if !matchedLine {
			if groups := namedSecretRegex.FindStringSubmatch(line); len(groups) == 3 {
				val := groups[2]
				if !isPlaceholderSecret(val) {
					prefix := val
					if len(prefix) > 4 {
						prefix = prefix[:4]
					}
					out = append(out, SecretFinding{
						File:   relFile,
						Line:   idx + 1,
						Masked: groups[1] + "=" + prefix + "****",
					})
				}
			}
		}
	}
	return out
}

func isPlaceholderSecret(val string) bool {
	lower := strings.ToLower(val)
	for _, p := range []string{"placeholder", "example", "changeme", "redacted", "xxxx", "your_"} {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return strings.Trim(lower, "*") == ""
}

func isTrackedInGit(cwd, relPath string) bool {
	if _, err := os.Stat(filepath.Join(cwd, ".git")); err != nil {
		return false
	}
	cmd := exec.Command("git", "-C", cwd, "ls-files", "--error-unmatch", relPath)
	return cmd.Run() == nil
}

func isTrackedOrStagedInGit(cwd, relPath string) bool {
	if isTrackedInGit(cwd, relPath) {
		return true
	}
	if _, err := os.Stat(filepath.Join(cwd, ".git")); err != nil {
		return false
	}
	cmd := exec.Command("git", "-C", cwd, "diff", "--cached", "--name-only", "--", relPath)
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func hasSubstantiveContent(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "|") {
			continue
		}
		return true
	}
	return false
}

// GetProjectState reads the current ProjectState and OCC version from the SQLite store.
func GetProjectState(cwd string) (models.ProjectState, int64, error) {
	dbStore, err := store.Open(cwd)
	if err != nil {
		return models.ProjectState{}, 0, err
	}
	defer dbStore.Close()
	return dbStore.GetProjectState()
}

// AppendEvent appends an event to the SQLite store and mirrors it to .kora/events.jsonl.
func AppendEvent(cwd string, ev models.Event) (int64, error) {
	dbStore, err := store.Open(cwd)
	if err != nil {
		return 0, err
	}
	defer dbStore.Close()
	seq, err := dbStore.AppendEvent(ev)
	if err != nil {
		return 0, err
	}
	_ = appendEventJSONL(cwd, ev)
	return seq, nil
}

// ListEventsSince returns ordered events with seq > sinceSeq from the SQLite store.
func ListEventsSince(cwd string, seq int64, limit int) ([]models.Event, error) {
	dbStore, err := store.Open(cwd)
	if err != nil {
		return nil, err
	}
	defer dbStore.Close()
	return dbStore.ListEventsSince(seq, limit)
}

func exportProjectStateSnapshot(cwd string, st models.ProjectState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	stPath := filepath.Join(models.ResolveWriteStateDir(cwd), "PROJECT_STATE.json")
	return atomicWriteFile(stPath, append(b, '\n'))
}

func appendEvent(cwd string, ev models.Event) error {
	_, err := AppendEvent(cwd, ev)
	return err
}

func appendEventWithStore(dbStore *store.Store, cwd string, ev models.Event) error {
	if dbStore != nil {
		if _, err := dbStore.AppendEvent(ev); err != nil {
			return err
		}
	}
	return appendEventJSONL(cwd, ev)
}

func appendEventJSONL(cwd string, ev models.Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(models.ResolveWriteStateDir(cwd), "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

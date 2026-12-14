package hr

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"kora/internal/models"
	"kora/internal/profile"
)

// CoreProtocolSkills are the 18 core protocol skills linked on `kora init`.
var CoreProtocolSkills = []string{
	"kora",
	"ponytail-audit",
	"ponytail-review",
	"caveman",
	"caveman-commit",
	"caveman-review",
	"context-save",
	"context-restore",
	"loop-me",
	"goal-loop-me",
	"explain-before-acting",
	"find-skills",
	"mcp-builder",
	"sub-skill-builder",
	"roundtable-conference",
	"vibe-architect",
	"karpathy-guidelines",
	"cavecrew",
}

// DuplicateSkillAliases maps overlapping skill folder names to canonical ones during vault extraction.
var DuplicateSkillAliases = map[string]string{
	"findskills":              "find-skills",
	"andrej-karpathy-skills":  "karpathy-guidelines",
	"test-driven-development": "tdd",
	"make-pdf":                "pdf",
}

var claudeCommandNames = []string{
	"kora",
	"ponytail-audit",
	"ponytail-review",
	"caveman",
	"roundtable-conference",
	"context-save",
	"context-restore",
	"retro",
}

// DefaultVaultDir returns ~/.kora/vault.
func DefaultVaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kora", "vault"), nil
}

// ExtractVault extracts embedded skills & personas into vaultDir/skills and vaultDir/personas,
// deduplicating overlapping skill aliases while preserving canonical skills.
func ExtractVault(srcFS fs.FS, vaultDir string) (skills int, personas int, err error) {
	skillsDst := filepath.Join(vaultDir, "skills")
	personasDst := filepath.Join(vaultDir, "personas")
	if err := os.MkdirAll(skillsDst, 0o755); err != nil {
		return 0, 0, err
	}
	if err := os.MkdirAll(personasDst, 0o755); err != nil {
		return 0, 0, err
	}

	seenSkills := map[string]bool{}
	if entries, err := fs.ReadDir(srcFS, "skills"); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if canonical, isDup := DuplicateSkillAliases[name]; isDup {
				// Skip alias if canonical exists in source.
				if _, err := fs.Stat(srcFS, "skills/"+canonical); err == nil {
					continue
				}
			}
			if seenSkills[name] {
				continue
			}
			seenSkills[name] = true
			if err := copyFSTree(srcFS, "skills/"+name, filepath.Join(skillsDst, name)); err != nil {
				return skills, personas, err
			}
			skills++
		}
	}

	if entries, err := fs.ReadDir(srcFS, "personas"); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			data, err := fs.ReadFile(srcFS, "personas/"+e.Name())
			if err != nil {
				return skills, personas, err
			}
			if err := os.WriteFile(filepath.Join(personasDst, e.Name()), data, 0o644); err != nil {
				return skills, personas, err
			}
			personas++
		}
	}
	return skills, personas, nil
}

// LinkCoreInit links only the 7 Core + Disha agents and CoreProtocolSkills (plus transitive Deep Referenced Skills)
// into projectDir/.agents/ and syncs projectDir/.claude/.
func LinkCoreInit(vaultDir, projectDir string, agents []models.AgentConfig) (linked int, err error) {
	return LinkCoreInitWithOptions(vaultDir, projectDir, agents, false)
}

// LinkCoreInitWithOptions links CoreProtocolSkills, core hired agents, and their transitive
// Deep Referenced Skills into projectDir/.agents/ and syncs projectDir/.claude/, honoring roleOnly.
func LinkCoreInitWithOptions(vaultDir, projectDir string, agents []models.AgentConfig, roleOnly bool) (linked int, err error) {
	skillsDir := filepath.Join(projectDir, ".agents", "skills")
	personasDir := filepath.Join(projectDir, ".agents", "personas")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(personasDir, 0o755); err != nil {
		return 0, err
	}

	defaults := models.DefaultAgents()
	var rootSkills []string
	rootSkills = append(rootSkills, CoreProtocolSkills...)

	for _, a := range agents {
		if a.Core && a.Hired {
			if a.SkillFolder != "" {
				rootSkills = append(rootSkills, a.SkillFolder)
			}
			rootSkills = append(rootSkills, a.Skills...)
			// Link persona file if present in vault.
			pSrc := filepath.Join(vaultDir, "personas", a.ID+".md")
			if data, err := os.ReadFile(pSrc); err == nil {
				content := string(data)
				rootSkills = append(rootSkills, ParseDeepReferencedSkills(content)...)
				if roleOnly {
					content = profile.RenderText(content, defaults, agents, true)
				}
				_ = os.WriteFile(filepath.Join(personasDir, a.ID+".md"), []byte(content), 0o644)
			}
		}
	}

	resolved := ResolveSkillDependencies(vaultDir, projectDir, rootSkills)
	personaSkillSet := map[string]bool{"kora": true}
	for _, a := range defaults {
		if a.SkillFolder != "" {
			personaSkillSet[a.SkillFolder] = true
		}
	}
	homeDir, _ := os.UserHomeDir()
	for _, skill := range resolved {
		if !personaSkillSet[skill] && hasGlobalSkill(homeDir, skill) {
			continue
		}
		ok, err := LinkSkill(vaultDir, projectDir, skill)
		if err != nil {
			return linked, err
		}
		if ok {
			linked++
		}
	}

	if err := SyncClaudeHarness(projectDir, vaultDir, agents, roleOnly); err != nil {
		return linked, err
	}
	return linked, nil
}

func hasGlobalSkill(homeDir, skillName string) bool {
	if strings.TrimSpace(homeDir) == "" || strings.TrimSpace(skillName) == "" {
		return false
	}
	p := filepath.Join(homeDir, ".agents", "skills", skillName, "SKILL.md")
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// ParseDeepReferencedSkills extracts skill slugs from lines matching `Deep Referenced Skills:`
// (ignoring Markdown bold `**`, backticks `` ` ``, and trailing punctuation).
func ParseDeepReferencedSkills(md string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(md, "\n") {
		cleanLine := strings.ReplaceAll(line, "**", "")
		cleanLine = strings.ReplaceAll(cleanLine, "*", "")
		lower := strings.ToLower(cleanLine)
		idx := strings.Index(lower, "deep referenced skills")
		if idx < 0 {
			continue
		}
		rest := cleanLine[idx+len("deep referenced skills"):]
		colon := strings.Index(rest, ":")
		if colon < 0 {
			continue
		}
		rawList := rest[colon+1:]
		rawList = strings.ReplaceAll(rawList, "`", "")
		for _, tok := range strings.Split(rawList, ",") {
			slug := cleanSkillSlug(tok)
			if slug == "" || seen[slug] {
				continue
			}
			seen[slug] = true
			out = append(out, slug)
		}
	}
	return out
}

func cleanSkillSlug(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "("); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.Trim(s, " \t\r\n`*_\"'.,;:!?()[]{}")
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if lower == "none" || lower == "n/a" || lower == "nil" {
		return ""
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return ""
		}
	}
	return s
}

// ResolveSkillDependencies performs a BFS over `Deep Referenced Skills:` declarations in
// `vaultDir/skills/<name>/SKILL.md` and `projectDir/.agents/skills/<name>/SKILL.md`,
// returning all transitively resolved skill slugs in deterministic discovery order.
func ResolveSkillDependencies(vaultDir, projectDir string, rootSkills []string) []string {
	visited := map[string]bool{}
	queue := make([]string, 0, len(rootSkills))
	for _, s := range rootSkills {
		s = cleanSkillSlug(s)
		if s != "" {
			queue = append(queue, s)
		}
	}

	var resolved []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		resolved = append(resolved, cur)

		var candidates []string
		if vaultDir != "" {
			candidates = append(candidates, filepath.Join(vaultDir, "skills", cur, "SKILL.md"))
		}
		if projectDir != "" {
			candidates = append(candidates, filepath.Join(projectDir, ".agents", "skills", cur, "SKILL.md"))
		}
		for _, path := range candidates {
			if data, err := os.ReadFile(path); err == nil {
				for _, dep := range ParseDeepReferencedSkills(string(data)) {
					if !visited[dep] {
						queue = append(queue, dep)
					}
				}
				break
			}
		}
	}
	return resolved
}

// SyncClaudeHarness generates `.claude/agents/<id>.md` for every hired agent,
// `.claude/commands/<cmd>.md` slash-command wrappers, and mirrors `.agents/skills/*` into `.claude/skills/*`.
func SyncClaudeHarness(projectDir, vaultDir string, agents []models.AgentConfig, roleOnly bool) error {
	agentsDir := filepath.Join(projectDir, ".claude", "agents")
	cmdsDir := filepath.Join(projectDir, ".claude", "commands")
	skillsDir := filepath.Join(projectDir, ".claude", "skills")
	for _, d := range []string{agentsDir, cmdsDir, skillsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	defaults := models.DefaultAgents()
	hrDisplay := models.HRAgentName(agents)
	if roleOnly {
		hrDisplay = "HR & Talent Provisioner"
	}

	for _, a := range agents {
		if !a.Hired {
			continue
		}
		agentPath := filepath.Join(agentsDir, a.ID+".md")
		existingSoul := extractClaudeSoulBlock(agentPath)
		localScars := readLocalSoulScars(filepath.Join(models.ResolveReadStateDir(projectDir), "souls", a.ID+".md"))

		// Gather deep skills from persona, SKILL.md, and AgentConfig.Skills
		var deepSkills []string
		seenSkill := map[string]bool{}
		addDeep := func(list []string) {
			for _, s := range list {
				if s != "" && !seenSkill[s] {
					seenSkill[s] = true
					deepSkills = append(deepSkills, s)
				}
			}
		}
		for _, pPath := range []string{
			filepath.Join(projectDir, ".agents", "personas", a.ID+".md"),
			filepath.Join(vaultDir, "personas", a.ID+".md"),
		} {
			if data, err := os.ReadFile(pPath); err == nil {
				addDeep(ParseDeepReferencedSkills(string(data)))
				break
			}
		}
		if a.SkillFolder != "" {
			for _, sPath := range []string{
				filepath.Join(projectDir, ".agents", "skills", a.SkillFolder, "SKILL.md"),
				filepath.Join(vaultDir, "skills", a.SkillFolder, "SKILL.md"),
			} {
				if data, err := os.ReadFile(sPath); err == nil {
					addDeep(ParseDeepReferencedSkills(string(data)))
					break
				}
			}
		}
		addDeep(a.Skills)

		sysPrompt := strings.TrimSpace(a.SystemPrompt)
		if roleOnly {
			sysPrompt = profile.RenderText(sysPrompt, defaults, agents, true)
		}

		var desc string
		var identity string
		if roleOnly {
			desc = fmt.Sprintf("%s (%s). %s", a.Role, a.Avatar, sysPrompt)
			identity = fmt.Sprintf("You are **%s** (`%s`) inside the `kora` studio.", a.Role, a.Avatar)
		} else {
			desc = fmt.Sprintf("%s (%s | %s). %s", a.Role, a.Name, a.Avatar, sysPrompt)
			identity = fmt.Sprintf("You are **%s** (**%s**, `%s`) inside the `kora` studio.", a.Name, a.Role, a.Avatar)
		}
		desc = strings.ReplaceAll(desc, "\"", "'")

		skillRef := "your assigned skill"
		if a.SkillFolder != "" {
			skillRef = fmt.Sprintf("`.agents/skills/%s/SKILL.md`", a.SkillFolder)
		}
		deepNote := "core studio skills"
		if len(deepSkills) > 0 {
			deepNote = fmt.Sprintf("`%s`", strings.Join(deepSkills, ", "))
		}

		var body strings.Builder
		fmt.Fprintf(&body, "---\nname: %s\ndescription: %q\n---\n\n", a.ID, desc)
		fmt.Fprintf(&body, "%s\n", identity)
		fmt.Fprintf(&body, "- **Region:** `%s` | **Phase:** `%s`\n", a.Region, a.Phase)
		if sysPrompt != "" {
			fmt.Fprintf(&body, "- **Mandate:** %s\n", sysPrompt)
		}
		fmt.Fprintf(&body, "1. Read `AGENTS.md`, `Rules.md`, `.kora/.env`, `.kora/PROJECT_STATE.json`, and `.kora/vdocs/Active_Context.md`.\n")
		fmt.Fprintf(&body, "2. Load `.agents/personas/%s.md` and %s.\n", a.ID, skillRef)
		fmt.Fprintf(&body, "3. Follow all inlined principles and executable commands in your `SKILL.md`; invoke deep skills (%s) when needed.\n", deepNote)
		fmt.Fprintf(&body, "4. If any required tool, MCP, or skill is missing, delegate provisioning to **%s** (`hr-disha`).\n", hrDisplay)
		fmt.Fprintf(&body, "5. Enforce strict `docs/` (Role Titles only) vs `.kora/vdocs/` privacy split and emit `kora emit` telemetry on start, block, and completion.\n")

		soulBlock := mergeSoulBlock(existingSoul, localScars)
		if soulBlock != "" {
			if roleOnly {
				soulBlock = profile.RenderText(soulBlock, defaults, agents, true)
			}
			body.WriteString("\n")
			body.WriteString(strings.TrimSpace(soulBlock))
			body.WriteString("\n")
		}

		if err := os.WriteFile(agentPath, []byte(body.String()), 0o644); err != nil {
			return err
		}
	}

	// Generate .claude/commands/<cmd>.md wrappers.
	for _, cmd := range claudeCommandNames {
		var content string
		if cmd == "retro" {
			content = "---\ndescription: \"Run kora retrospective, update .kora/vdocs/LESSONS.md, promote SOUL scars, and update reputation\"\n---\n\nRun `kora retro $ARGUMENTS` in the workspace root and review `.kora/vdocs/LESSONS.md` and `.kora/souls/`.\n"
		} else {
			content = fmt.Sprintf("---\ndescription: \"Run the /%s kora studio workflow\"\n---\n\nLoad and follow `.claude/skills/%s/SKILL.md` (or `.agents/skills/%s/SKILL.md`) for this workspace.\n\nArguments: $ARGUMENTS\n", cmd, cmd, cmd)
		}
		if err := os.WriteFile(filepath.Join(cmdsDir, cmd+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}

	// Mirror every linked skill in .agents/skills/<name> into .claude/skills/<name>.
	agentSkillsDir := filepath.Join(projectDir, ".agents", "skills")
	if entries, err := os.ReadDir(agentSkillsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if _, err := mirrorSkillToClaude(projectDir, e.Name()); err != nil {
				return err
			}
		}
	}

	return nil
}

func extractClaudeSoulBlock(agentPath string) string {
	data, err := os.ReadFile(agentPath)
	if err != nil {
		return ""
	}
	const header = "## Soul & Scar Memory (NEVER AGAIN)"
	idx := strings.Index(string(data), header)
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(string(data)[idx:])
}

func readLocalSoulScars(soulPath string) []string {
	data, err := os.ReadFile(soulPath)
	if err != nil {
		return nil
	}
	var scars []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "- NEVER AGAIN:") {
			if !seen[trim] {
				seen[trim] = true
				scars = append(scars, trim)
			}
		}
	}
	return scars
}

func mergeSoulBlock(existingBlock string, localScars []string) string {
	if existingBlock == "" && len(localScars) == 0 {
		return ""
	}
	if existingBlock != "" && len(localScars) == 0 {
		return existingBlock
	}
	if existingBlock == "" {
		return "## Soul & Scar Memory (NEVER AGAIN)\n" + strings.Join(localScars, "\n")
	}
	var missing []string
	for _, scar := range localScars {
		if !strings.Contains(existingBlock, scar) {
			missing = append(missing, scar)
		}
	}
	if len(missing) == 0 {
		return existingBlock
	}
	return strings.TrimSpace(existingBlock) + "\n" + strings.Join(missing, "\n")
}

func mirrorSkillToClaude(projectDir, skillName string) (bool, error) {
	src := filepath.Join(projectDir, ".agents", "skills", skillName)
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return false, nil
	}
	dst := filepath.Join(projectDir, ".claude", "skills", skillName)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	if _, err := os.Lstat(dst); err == nil {
		return true, nil
	}
	if runtime.GOOS == "windows" {
		if err := copyDirOS(src, dst); err != nil {
			return false, fmt.Errorf("mirror skill %s -> %s failed: %w", src, dst, err)
		}
		return true, nil
	}
	if err := os.Symlink(src, dst); err != nil {
		return false, err
	}
	return true, nil
}

func unlinkClaudeSkill(projectDir, skillName string) (bool, error) {
	dst := filepath.Join(projectDir, ".claude", "skills", skillName)
	if _, err := os.Lstat(dst); os.IsNotExist(err) {
		return false, nil
	}
	if err := os.Remove(dst); err != nil {
		if err2 := os.RemoveAll(dst); err2 != nil {
			return false, err2
		}
	}
	return true, nil
}

func isRoleOnlyRoster(agents []models.AgentConfig) bool {
	if len(agents) == 0 {
		return false
	}
	for _, a := range agents {
		if a.Core && a.Name != "" && a.Role != "" && a.Name == a.Role {
			return true
		}
	}
	return false
}

// LinkSkill links a single skill directory from vaultDir/skills/<name> into projectDir/.agents/skills/<name>
// using a real directory copy on Windows (so IDE/harness scanners that skip junctions see all skills)
// or a symlink on POSIX. Returns true if linked.
func LinkSkill(vaultDir, projectDir, skillName string) (bool, error) {
	src := filepath.Join(vaultDir, "skills", skillName)
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return false, nil
	}
	dst := filepath.Join(projectDir, ".agents", "skills", skillName)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	if _, err := os.Lstat(dst); err == nil {
		return true, nil // already linked
	}
	if runtime.GOOS == "windows" {
		// Real directory copy ensures IDE/harness workspace skill scanners discover linked skills reliably.
		if copyErr := copyDirOS(src, dst); copyErr != nil {
			return false, fmt.Errorf("copy skill %s -> %s failed: %w", src, dst, copyErr)
		}
		return true, nil
	}
	if err := os.Symlink(src, dst); err != nil {
		return false, err
	}
	return true, nil
}

// UnlinkSkill removes a linked skill directory (junction, symlink, or copied dir) from projectDir/.agents/skills/<name>.
func UnlinkSkill(projectDir, skillName string) (bool, error) {
	dst := filepath.Join(projectDir, ".agents", "skills", skillName)
	if _, err := os.Lstat(dst); os.IsNotExist(err) {
		return false, nil
	}
	if err := os.Remove(dst); err != nil {
		if err2 := os.RemoveAll(dst); err2 != nil {
			return false, err2
		}
	}
	return true, nil
}

// StaffProposal describes Disha's recommended hires based on docs/PRD.md & docs/ARCHITECTURE.md.
type StaffProposal struct {
	MatchedTags []string `json:"matched_tags"`
	Agents      []string `json:"agents"`
	Skills      []string `json:"skills"`
}

var tagAgentMap = map[string][]string{
	"business":    {"hritik"},
	"revenue":     {"hritik"},
	"saas":        {"hritik"},
	"web":         {"ayush", "chetas"},
	"mobile":      {"mohit", "chetas"},
	"flutter":     {"mohit"},
	"ios":         {"mohit", "gurya"},
	"android":     {"mohit", "gurya"},
	"desktop":     {"gurya"},
	"tauri":       {"gurya"},
	"ai":          {"tejas", "chetas"},
	"rag":         {"tejas", "chetas"},
	"ml":          {"tejas"},
	"web3":        {"vish", "chetas"},
	"icon":        {"sumedh"},
	"icons":       {"sumedh"},
	"logo":        {"sumedh"},
	"logos":       {"sumedh"},
	"assets":      {"sumedh"},
	"branding":    {"sumedh"},
	"background":  {"sumedh"},
	"backgrounds": {"sumedh"},
	"webp":        {"sumedh"},
	"svg":         {"sumedh"},
	"media":       {"deven", "sumedh"},
	"video":       {"deven", "sumedh"},
	"slides":      {"sumedh"},
	"qa":          {"vicky", "sarth"},
	"launch":      {"prem", "hritik", "deven", "sumedh"},
}

// StaffPlan inspects docs/PRD.md and docs/ARCHITECTURE.md for stack/business tags.
func StaffPlan(cwd string) (*StaffProposal, error) {
	var corpus strings.Builder
	for _, f := range []string{"PRD.md", "ARCHITECTURE.md"} {
		if data, err := os.ReadFile(filepath.Join(cwd, "docs", f)); err == nil {
			corpus.WriteString(strings.ToLower(string(data)))
			corpus.WriteByte('\n')
		}
	}
	text := corpus.String()

	agents, err := loadAgents(cwd)
	if err != nil {
		return nil, err
	}
	agentByID := map[string]models.AgentConfig{}
	for _, a := range agents {
		agentByID[a.ID] = a
	}

	seenTags := map[string]bool{}
	seenAgents := map[string]bool{}
	seenSkills := map[string]bool{}
	prop := &StaffProposal{}

	for tag, ids := range tagAgentMap {
		if containsWord(text, tag) {
			seenTags[tag] = true
			for _, id := range ids {
				if a, ok := agentByID[id]; ok && !a.Hired {
					seenAgents[id] = true
					if a.SkillFolder != "" {
						seenSkills[a.SkillFolder] = true
					}
					for _, s := range a.Skills {
						seenSkills[s] = true
					}
				}
			}
		}
	}
	// QA pod (Vicky & Sarth) is always proposed for evaluation readiness if not yet hired.
	for _, id := range []string{"vicky", "sarth"} {
		if a, ok := agentByID[id]; ok && !a.Hired {
			seenAgents[id] = true
			if a.SkillFolder != "" {
				seenSkills[a.SkillFolder] = true
			}
		}
	}

	for t := range seenTags {
		prop.MatchedTags = append(prop.MatchedTags, t)
	}
	for id := range seenAgents {
		prop.Agents = append(prop.Agents, id)
	}
	for s := range seenSkills {
		prop.Skills = append(prop.Skills, s)
	}
	sort.Strings(prop.MatchedTags)
	sort.Strings(prop.Agents)
	sort.Strings(prop.Skills)
	return prop, nil
}

// HireResult summarizes a `kora hire` operation.
type HireResult struct {
	HiredAgents  []string `json:"hired_agents"`
	LinkedSkills []string `json:"linked_skills"`
}

// Hire links one agent (by id/name/skill_folder) or stack tag from vaultDir into cwd/.agents/skills/
// (including transitive Deep Referenced Skills), syncs .claude/, marks hired: true in
// .kora/agents.config.json, and emits kind: "hired" from lounge.
func Hire(cwd, vaultDir, target string) (*HireResult, error) {
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		return nil, fmt.Errorf("hire target is required")
	}
	agents, err := loadAgents(cwd)
	if err != nil {
		return nil, err
	}

	var matchIDs []string
	if ids, ok := tagAgentMap[target]; ok {
		matchIDs = ids
	} else {
		for _, a := range agents {
			if strings.EqualFold(a.ID, target) || strings.EqualFold(a.Name, target) || strings.EqualFold(a.SkillFolder, target) {
				matchIDs = append(matchIDs, a.ID)
			}
		}
	}
	if len(matchIDs) == 0 {
		return nil, fmt.Errorf("unknown agent or stack tag %q", target)
	}

	matchSet := map[string]bool{}
	for _, id := range matchIDs {
		matchSet[id] = true
	}

	roleOnly := isRoleOnlyRoster(agents)
	defaults := models.DefaultAgents()
	res := &HireResult{}
	personasDir := filepath.Join(cwd, ".agents", "personas")
	_ = os.MkdirAll(personasDir, 0o755)

	linkedSeen := map[string]bool{}
	for i := range agents {
		if !matchSet[agents[i].ID] {
			continue
		}
		agents[i].Hired = true
		res.HiredAgents = append(res.HiredAgents, agents[i].Name)

		var rootSkills []string
		if agents[i].SkillFolder != "" {
			rootSkills = append(rootSkills, agents[i].SkillFolder)
		}
		rootSkills = append(rootSkills, agents[i].Skills...)

		if data, err := os.ReadFile(filepath.Join(vaultDir, "personas", agents[i].ID+".md")); err == nil {
			content := string(data)
			rootSkills = append(rootSkills, ParseDeepReferencedSkills(content)...)
			if roleOnly {
				content = profile.RenderText(content, defaults, agents, true)
			}
			_ = os.WriteFile(filepath.Join(personasDir, agents[i].ID+".md"), []byte(content), 0o644)
		}

		resolved := ResolveSkillDependencies(vaultDir, cwd, rootSkills)
		for _, s := range resolved {
			ok, err := LinkSkill(vaultDir, cwd, s)
			if err != nil {
				return nil, err
			}
			if ok && !linkedSeen[s] {
				linkedSeen[s] = true
				res.LinkedSkills = append(res.LinkedSkills, s)
			}
		}
		hrName := models.HRAgentName(agents)
		_ = appendEvent(cwd, models.Event{
			TS:       time.Now().UTC(),
			Agent:    hrName,
			Role:     "HR & Talent Provisioner",
			Region:   "lounge",
			Status:   "active",
			Kind:     "hired",
			From:     hrName,
			To:       agents[i].Name,
			Tool:     "kora-hr",
			ToolType: "cli",
			Msg:      fmt.Sprintf("Hired %s (%s) into %s", agents[i].Name, agents[i].Role, agents[i].Region),
		})
	}

	if err := saveAgents(cwd, agents); err != nil {
		return nil, err
	}
	if err := SyncClaudeHarness(cwd, vaultDir, agents, roleOnly); err != nil {
		return nil, err
	}
	return res, nil
}

// CustomHireSpec defines a new custom specialist registered by Disha (`kora hr hire`).
type CustomHireSpec struct {
	ID     string
	Name   string
	Role   string
	Region string
	Skills []string
}

// HireCustom registers a new custom specialist (or activates an existing matching agent)
// in .kora/agents.config.json, transitively links vault skills, syncs .claude/, and emits status: "active".
func HireCustom(cwd, vaultDir string, spec CustomHireSpec) (*HireResult, error) {
	name := strings.TrimSpace(spec.Name)
	role := strings.TrimSpace(spec.Role)
	if name == "" || role == "" {
		return nil, fmt.Errorf("--name and --role are required for custom hire")
	}
	id := strings.ToLower(strings.TrimSpace(spec.ID))
	if id == "" {
		id = slugifyID(name)
	}
	region := strings.ToLower(strings.TrimSpace(spec.Region))
	if region == "" {
		region = "maker_lab"
	}

	agents, err := loadAgents(cwd)
	if err != nil {
		return nil, err
	}

	res := &HireResult{}
	idx := -1
	for i := range agents {
		if strings.EqualFold(agents[i].ID, id) || strings.EqualFold(agents[i].Name, name) {
			idx = i
			break
		}
	}

	if idx >= 0 {
		agents[idx].Role = role
		agents[idx].Region = region
		agents[idx].Hired = true
		agents[idx].Status = "active"
		for _, s := range spec.Skills {
			s = strings.TrimSpace(s)
			if s != "" && !containsString(agents[idx].Skills, s) {
				agents[idx].Skills = append(agents[idx].Skills, s)
			}
		}
	} else {
		var cleanSkills []string
		for _, s := range spec.Skills {
			if s = strings.TrimSpace(s); s != "" {
				cleanSkills = append(cleanSkills, s)
			}
		}
		agents = append(agents, models.AgentConfig{
			ID:           id,
			Name:         name,
			Role:         role,
			SkillFolder:  slugifyID(role) + "-" + id,
			Avatar:       "preset:key-deer",
			Region:       region,
			Phase:        "Tinkering",
			Core:         false,
			Hired:        true,
			Status:       "active",
			LastTool:     "kora-hr",
			LastToolType: "cli",
			LastMsg:      fmt.Sprintf("Provisioned by Disha as %s", role),
			SystemPrompt: fmt.Sprintf("%s. Provisioned on demand by Disha.", role),
			Skills:       cleanSkills,
			AllowedModes: []string{"hackathon", "mvp", "bootstrap", "prod"},
			X:            560,
			Y:            490,
		})
		idx = len(agents) - 1
	}

	res.HiredAgents = append(res.HiredAgents, agents[idx].Name)
	if vaultDir != "" {
		rootSkills := append([]string{agents[idx].SkillFolder}, agents[idx].Skills...)
		resolved := ResolveSkillDependencies(vaultDir, cwd, rootSkills)
		for _, s := range resolved {
			if ok, err := LinkSkill(vaultDir, cwd, s); err == nil && ok {
				res.LinkedSkills = append(res.LinkedSkills, s)
			}
		}
	}

	if err := saveAgents(cwd, agents); err != nil {
		return nil, err
	}
	if err := SyncClaudeHarness(cwd, vaultDir, agents, isRoleOnlyRoster(agents)); err != nil {
		return nil, err
	}

	hrName := models.HRAgentName(agents)
	_ = appendEvent(cwd, models.Event{
		TS:       time.Now().UTC(),
		Agent:    hrName,
		Role:     "HR & Talent Provisioner",
		Region:   "lounge",
		Status:   "active",
		Kind:     "hired",
		From:     hrName,
		To:       agents[idx].Name,
		Tool:     "kora-hr",
		ToolType: "cli",
		Msg:      fmt.Sprintf("Hired custom specialist %s (%s) into %s", agents[idx].Name, agents[idx].Role, agents[idx].Region),
	})
	_ = appendEvent(cwd, models.Event{
		TS:       time.Now().UTC(),
		Agent:    agents[idx].Name,
		Role:     agents[idx].Role,
		Region:   agents[idx].Region,
		Status:   "active",
		Kind:     "dispatch",
		From:     hrName,
		To:       agents[idx].Name,
		Tool:     "kora-hr",
		ToolType: "cli",
		Msg:      fmt.Sprintf("%s brought into loop by %s", agents[idx].Name, hrName),
	})

	return res, nil
}

func slugifyID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// FireResult summarizes a `kora fire` operation.
type FireResult struct {
	FiredAgents    []string `json:"fired_agents"`
	UnlinkedSkills []string `json:"unlinked_skills"`
}

// Fire unlinks an agent (and its exclusive skills) or a specific skill from cwd/.agents/ and cwd/.claude/.
func Fire(cwd, target string) (*FireResult, error) {
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		return nil, fmt.Errorf("fire target is required")
	}
	agents, err := loadAgents(cwd)
	if err != nil {
		return nil, err
	}

	res := &FireResult{}
	matchedAgent := false
	var firedIndices []int
	for i := range agents {
		if strings.EqualFold(agents[i].ID, target) || strings.EqualFold(agents[i].Name, target) || strings.EqualFold(agents[i].SkillFolder, target) {
			matchedAgent = true
			if agents[i].Core {
				return nil, fmt.Errorf("cannot fire core agent %s", agents[i].Name)
			}
			agents[i].Hired = false
			firedIndices = append(firedIndices, i)
		}
	}

	if matchedAgent {
		// Protect core protocol skills and skills still referenced by remaining hired agents.
		protected := map[string]bool{}
		for _, s := range CoreProtocolSkills {
			protected[s] = true
		}
		for _, a := range agents {
			if !a.Hired {
				continue
			}
			if a.SkillFolder != "" {
				protected[a.SkillFolder] = true
			}
			for _, s := range a.Skills {
				protected[s] = true
			}
		}

		unlinkedSeen := map[string]bool{}
		hrName := models.HRAgentName(agents)
		for _, i := range firedIndices {
			res.FiredAgents = append(res.FiredAgents, agents[i].Name)
			candidates := append([]string{agents[i].SkillFolder}, agents[i].Skills...)
			for _, s := range candidates {
				if s == "" || protected[s] || unlinkedSeen[s] {
					continue
				}
				okAgent, err := UnlinkSkill(cwd, s)
				if err != nil {
					return nil, err
				}
				okClaude, err := unlinkClaudeSkill(cwd, s)
				if err != nil {
					return nil, err
				}
				if okAgent || okClaude {
					unlinkedSeen[s] = true
					res.UnlinkedSkills = append(res.UnlinkedSkills, s)
				}
			}
			_ = os.Remove(filepath.Join(cwd, ".agents", "personas", agents[i].ID+".md"))
			_ = os.Remove(filepath.Join(cwd, ".claude", "agents", agents[i].ID+".md"))
			_ = appendEvent(cwd, models.Event{
				TS:       time.Now().UTC(),
				Agent:    hrName,
				Role:     "HR & Talent Provisioner",
				Region:   "lounge",
				Status:   "active",
				Kind:     "fired",
				From:     hrName,
				To:       agents[i].Name,
				Tool:     "kora-hr",
				ToolType: "cli",
				Msg:      fmt.Sprintf("Offboarded %s (%s) to vault", agents[i].Name, agents[i].Role),
			})
		}
		if err := saveAgents(cwd, agents); err != nil {
			return nil, err
		}
		return res, nil
	}

	// Treat target as a skill folder name.
	okAgent, err := UnlinkSkill(cwd, target)
	if err != nil {
		return nil, err
	}
	okClaude, err := unlinkClaudeSkill(cwd, target)
	if err != nil {
		return nil, err
	}
	if !okAgent && !okClaude {
		return nil, fmt.Errorf("no hired agent or linked skill matched %q", target)
	}
	res.UnlinkedSkills = append(res.UnlinkedSkills, target)
	_ = appendEvent(cwd, models.Event{
		TS:       time.Now().UTC(),
		Agent:    "Disha",
		Role:     "HR & Talent Provisioner",
		Region:   "lounge",
		Status:   "active",
		Kind:     "fired",
		Tool:     "kora-hr",
		ToolType: "cli",
		Msg:      fmt.Sprintf("Unlinked skill %s", target),
	})
	return res, nil
}

// SkillRunner executes external skill CLI commands (e.g. `npx skills find`, `npx skills add`).
type SkillRunner interface {
	Run(cwd string, name string, args ...string) (string, error)
}

type execSkillRunner struct{}

func (execSkillRunner) Run(cwd string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// SkillSearchResult summarizes local, vault, and remote skill matches from `FindSkill`.
type SkillSearchResult struct {
	Query        string   `json:"query"`
	LocalMatches []string `json:"local_matches,omitempty"`
	VaultMatches []string `json:"vault_matches,omitempty"`
	RemoteOutput string   `json:"remote_output,omitempty"`
	Source       string   `json:"source"` // local | vault | remote
}

// FindSkill searches projectDir/.agents/skills/, vaultDir/skills/, and then `npx skills find <query>`.
func FindSkill(runner SkillRunner, cwd, vaultDir, query string) (*SkillSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}
	if runner == nil {
		runner = execSkillRunner{}
	}
	needle := strings.ToLower(query)
	res := &SkillSearchResult{Query: query}

	if cwd != "" {
		res.LocalMatches = matchSkillDirs(filepath.Join(cwd, ".agents", "skills"), needle)
	}
	if vaultDir != "" {
		res.VaultMatches = matchSkillDirs(filepath.Join(vaultDir, "skills"), needle)
	}
	if len(res.LocalMatches) > 0 {
		res.Source = "local"
		return res, nil
	}
	if len(res.VaultMatches) > 0 {
		res.Source = "vault"
		return res, nil
	}

	out, err := runner.Run(cwd, "npx", "skills", "find", query)
	if err != nil {
		return nil, fmt.Errorf("npx skills find %q failed: %w (%s)", query, err, strings.TrimSpace(out))
	}
	res.RemoteOutput = strings.TrimSpace(out)
	res.Source = "remote"
	return res, nil
}

func matchSkillDirs(dir, needle string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.Contains(strings.ToLower(e.Name()), needle) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// SkillInstallResult summarizes an `InstallExternalSkill` operation.
type SkillInstallResult struct {
	Package           string   `json:"package"`
	SkillNames        []string `json:"skill_names,omitempty"`
	Installed         bool     `json:"installed"`
	NeedsConfirmation bool     `json:"needs_confirmation,omitempty"`
	ConfirmCommand    string   `json:"confirm_command,omitempty"`
	ConfirmPrompt     string   `json:"confirm_prompt,omitempty"`
	VaultPaths        []string `json:"vault_paths,omitempty"`
	ProjectPaths      []string `json:"project_paths,omitempty"`
	ClaudePaths       []string `json:"claude_paths,omitempty"`
	Output            string   `json:"output,omitempty"`
}

// InstallExternalSkill executes `npx skills add <pkg> [--skill <name>] -y` when autoConfirm or
// KORA_AUTO_MODE is active, caches into vaultDir/skills/<name>, mirrors to .claude/skills/<name>,
// appends a Micro-Roundtable sync entry to .kora/vdocs/ROUNDTABLE_LOG.md, and emits a handoff event.
func InstallExternalSkill(runner SkillRunner, cwd, vaultDir, pkg, skillName string, autoConfirm bool) (*SkillInstallResult, error) {
	pkg = strings.TrimSpace(pkg)
	skillName = strings.TrimSpace(skillName)
	if pkg == "" {
		return nil, fmt.Errorf("skill package is required")
	}

	args := []string{"skills", "add", pkg}
	if skillName != "" {
		args = append(args, "--skill", skillName)
	}
	args = append(args, "-y")
	confirmCmd := "npx " + strings.Join(args, " ")

	if !autoConfirm && !isAutoModeEnabled(cwd) {
		return &SkillInstallResult{
			Package:           pkg,
			Installed:         false,
			NeedsConfirmation: true,
			ConfirmCommand:    confirmCmd,
			ConfirmPrompt:     fmt.Sprintf("Install external skill via `%s`?\nA) Approve & install now (Recommended)\nB) Cancel", confirmCmd),
		}, nil
	}

	if runner == nil {
		runner = execSkillRunner{}
	}

	agentSkillsDir := filepath.Join(cwd, ".agents", "skills")
	before := snapshotDirSet(agentSkillsDir)

	out, err := runner.Run(cwd, "npx", args...)
	if err != nil {
		return nil, fmt.Errorf("npx skills add failed: %w (%s)", err, strings.TrimSpace(out))
	}

	var discovered []string
	if skillName != "" {
		discovered = append(discovered, skillName)
	} else {
		after := snapshotDirSet(agentSkillsDir)
		for name := range after {
			if !before[name] {
				discovered = append(discovered, name)
			}
		}
		sort.Strings(discovered)
		if len(discovered) == 0 {
			derived := deriveSkillNameFromPkg(pkg)
			if derived != "" {
				discovered = append(discovered, derived)
			}
		}
	}

	res := &SkillInstallResult{
		Package:   pkg,
		Installed: true,
		Output:    strings.TrimSpace(out),
	}

	homeDir, _ := os.UserHomeDir()
	for _, name := range discovered {
		projSkillDir := filepath.Join(agentSkillsDir, name)
		homeSkillDir := ""
		if homeDir != "" {
			homeSkillDir = filepath.Join(homeDir, ".agents", "skills", name)
		}
		vaultSkillDir := ""
		if vaultDir != "" {
			vaultSkillDir = filepath.Join(vaultDir, "skills", name)
		}

		// Locate downloaded skill from project .agents/skills or ~/.agents/skills.
		srcDir := ""
		if info, err := os.Stat(projSkillDir); err == nil && info.IsDir() {
			srcDir = projSkillDir
		} else if homeSkillDir != "" {
			if info, err := os.Stat(homeSkillDir); err == nil && info.IsDir() {
				srcDir = homeSkillDir
				if err := copyDirOS(srcDir, projSkillDir); err != nil {
					return nil, err
				}
			}
		}
		if srcDir == "" {
			return nil, fmt.Errorf("skill %q not found in .agents/skills or ~/.agents/skills after running %q", name, confirmCmd)
		}

		if vaultSkillDir != "" {
			if err := copyDirOS(srcDir, vaultSkillDir); err != nil {
				return nil, fmt.Errorf("cache skill %q to vault failed: %w", name, err)
			}
			res.VaultPaths = append(res.VaultPaths, vaultSkillDir)
		}

		if _, err := mirrorSkillToClaude(cwd, name); err != nil {
			return nil, err
		}

		res.SkillNames = append(res.SkillNames, name)
		res.ProjectPaths = append(res.ProjectPaths, projSkillDir)
		res.ClaudePaths = append(res.ClaudePaths, filepath.Join(cwd, ".claude", "skills", name))
	}

	agents, _ := loadAgents(cwd)
	hrName := models.HRAgentName(agents)
	ceoName := models.CEOAgentName(agents)
	joined := strings.Join(res.SkillNames, ", ")

	if err := appendMicroRoundtableSync(cwd, hrName, ceoName, pkg, joined); err != nil {
		return nil, err
	}

	_ = os.MkdirAll(models.ResolveWriteStateDir(cwd), 0o755)
	_ = appendEvent(cwd, models.Event{
		TS:       time.Now().UTC(),
		Agent:    hrName,
		Role:     "HR & Talent Provisioner",
		Region:   "lounge",
		Status:   "active",
		Kind:     "handoff",
		From:     hrName,
		To:       ceoName,
		Tool:     "find-skills",
		ToolType: "skill",
		Msg:      fmt.Sprintf("Installed external skill(s) [%s] from %s; Micro-Roundtable sync logged", joined, pkg),
	})

	return res, nil
}

func snapshotDirSet(dir string) map[string]bool {
	set := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return set
	}
	for _, e := range entries {
		if e.IsDir() {
			set[e.Name()] = true
		}
	}
	return set
}

func deriveSkillNameFromPkg(pkg string) string {
	s := strings.TrimSuffix(strings.TrimSpace(pkg), ".git")
	if idx := strings.LastIndex(s, "@"); idx > 0 {
		s = s[:idx]
	}
	s = strings.TrimRight(s, "/")
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		s = s[idx+1:]
	}
	return cleanSkillSlug(s)
}

func isAutoModeEnabled(cwd string) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("KORA_AUTO_MODE")), "true") {
		return true
	}
	data, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), ".env"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		k, v, ok := strings.Cut(trim, "=")
		if ok && strings.TrimSpace(k) == "KORA_AUTO_MODE" && strings.EqualFold(strings.TrimSpace(v), "true") {
			return true
		}
	}
	return false
}

func appendMicroRoundtableSync(cwd, hrName, ceoName, pkg, skillNames string) error {
	logPath := filepath.Join(models.ResolveWriteStateDir(cwd), "vdocs", "ROUNDTABLE_LOG.md")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	existing, _ := os.ReadFile(logPath)
	prefix := ""
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		prefix = "\n"
	}
	entry := fmt.Sprintf("%s\n### Micro-Roundtable Sync — Skill Installed (%s)\n- **HR & Talent Provisioner (%s)> :** Installed `%s` from `%s`, cached in `~/.kora/vault/skills/`, and mirrored to `.agents/skills/` + `.claude/skills/`.\n- **CEO & Orchestrator (%s)> :** Alignment logged; verify scope & security constraints before applying `%s` to active tasks.\n",
		prefix, skillNames, hrName, skillNames, pkg, ceoName, skillNames)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(entry)
	return err
}

func containsWord(text, word string) bool {
	return strings.Contains(text, word)
}

func loadAgents(cwd string) ([]models.AgentConfig, error) {
	raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "agents.config.json"))
	if err != nil {
		return nil, err
	}
	var agents []models.AgentConfig
	if err := json.Unmarshal(raw, &agents); err != nil {
		return nil, err
	}
	return agents, nil
}

func saveAgents(cwd string, agents []models.AgentConfig) error {
	b, err := json.MarshalIndent(agents, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(models.ResolveWriteStateDir(cwd), "agents.config.json"), b, 0o644)
}

func appendEvent(cwd string, ev models.Event) error {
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

func copyFSTree(srcFS fs.FS, root, dstDir string) error {
	return fs.WalkDir(srcFS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, root)
		rel = strings.TrimPrefix(rel, "/")
		target := dstDir
		if rel != "" {
			target = filepath.Join(dstDir, filepath.FromSlash(rel))
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(srcFS, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func copyDirOS(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

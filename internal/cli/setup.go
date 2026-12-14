package cli

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"kora/internal/env"
	"kora/internal/hr"
	"kora/internal/models"
	"kora/internal/profile"
)

// Setup performs global (~/.kora/profile.json) or local (current workspace) kora setup
// and ensures ~/.kora/vault/ is populated.
func Setup(args []string, embeddedAgents fs.FS) error {
	return setupWithIO(args, embeddedAgents, os.Stdout)
}

func setupWithIO(args []string, embeddedAgents fs.FS, out io.Writer) error {
	fsFlags := flag.NewFlagSet("setup", flag.ContinueOnError)
	fsFlags.SetOutput(out)
	globalFlag := fsFlags.Bool("global", false, "Save roster & preferences globally to ~/.kora/profile.json")
	localFlag := fsFlags.Bool("local", false, "Apply roster & privacy setup to current workspace only")
	importGlobal := fsFlags.Bool("import-global", false, "Import roster from ~/.kora/profile.json into local workspace")
	roleOnly := fsFlags.Bool("role-only", false, "Use Role-Titles Only (strip personal agent names)")
	vaultOnly := fsFlags.Bool("vault-only", false, "Extract .agents/ skills & personas into ~/.kora/vault/ without modifying current workspace")
	modeFlag := fsFlags.String("mode", "", "Default PROJECT_MODE (hackathon|mvp|bootstrap|prod)")
	setNames := fsFlags.String("set", "", "Comma-separated id=Name overrides (e.g. rit=Atlas,susu=Nova)")
	gitignoreRules := fsFlags.Bool("gitignore-rules", true, "Add AGENTS.md, CLAUDE.md, Rules.md, .agents/, .claude/ to .gitignore")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	if *modeFlag != "" && !isValidMode(*modeFlag) {
		return fmt.Errorf("invalid --mode %q (expected hackathon|mvp|bootstrap|prod)", *modeFlag)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	var srcFS fs.FS
	localAgents := filepath.Join(cwd, ".agents")
	if info, err := os.Stat(filepath.Join(localAgents, "skills")); err == nil && info.IsDir() {
		srcFS = os.DirFS(localAgents)
	} else if embeddedAgents != nil {
		sub, err := fs.Sub(embeddedAgents, ".agents")
		if err == nil {
			srcFS = sub
		}
	}
	if srcFS == nil {
		return fmt.Errorf("no embedded or local .agents/skills source found")
	}

	if vaultDir, err := hr.DefaultVaultDir(); err != nil {
		if *vaultOnly {
			return err
		}
	} else {
		if vSkills, vPersonas, err := hr.ExtractVault(srcFS, vaultDir); err != nil {
			if *vaultOnly {
				return err
			}
		} else {
			fmt.Fprintf(out, "[kora] Vault ready: %d deduplicated skill(s), %d persona(s) -> %s\n", vSkills, vPersonas, vaultDir)
		}
	}
	if *vaultOnly {
		return nil
	}

	homeDir, _ := os.UserHomeDir()
	if homeDir != "" {
		if envPath, _, createdEnv, envErr := env.Init(homeDir); envErr == nil && createdEnv {
			fmt.Fprintf(out, "[kora] Global env template ready -> %s\n", envPath)
		}
	}

	defaults := models.DefaultAgents()
	overrides, err := parseRosterOverrides(*setNames)
	if err != nil {
		return err
	}

	runningInHome := homeDir != "" && strings.EqualFold(filepath.Clean(cwd), filepath.Clean(homeDir))
	if *globalFlag || (!*localFlag && runningInHome) {
		prof := profile.DefaultProfile()
		if existing, err := profile.LoadGlobalProfile(); err == nil && existing != nil {
			prof = *existing
		}
		if *modeFlag != "" {
			prof.DefaultMode = *modeFlag
		}
		if *roleOnly {
			prof.RoleOnlyMode = true
		} else if len(overrides) > 0 {
			prof.RoleOnlyMode = false
		}
		prof.GitIgnoreInstructions = *gitignoreRules
		for id, ov := range overrides {
			prof.Roster[id] = ov
		}
		savedPath, err := profile.SaveGlobalProfile(prof)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "[kora] Global profile saved -> %s (mode=%s, role_only=%v, custom_agents=%d)\n",
			savedPath, prof.DefaultMode, prof.RoleOnlyMode, len(prof.Roster))
		if !*localFlag {
			return nil
		}
	}

	// Resolve active roster for local setup
	var prof *profile.UserProfile
	if *importGlobal || (!*localFlag && len(overrides) == 0 && !*roleOnly) {
		if loaded, err := profile.LoadGlobalProfile(); err == nil {
			prof = loaded
		}
	}
	if *localFlag && (len(overrides) > 0 || *roleOnly) {
		p := profile.DefaultProfile()
		p.RoleOnlyMode = *roleOnly
		p.GitIgnoreInstructions = *gitignoreRules
		for id, ov := range overrides {
			p.Roster[id] = ov
		}
		prof = &p
	} else if prof != nil {
		for id, ov := range overrides {
			prof.Roster[id] = ov
		}
		if *roleOnly {
			prof.RoleOnlyMode = true
		}
	} else if len(overrides) > 0 || *roleOnly {
		p := profile.DefaultProfile()
		p.RoleOnlyMode = *roleOnly
		for id, ov := range overrides {
			p.Roster[id] = ov
		}
		prof = &p
	}

	activeAgents := profile.ApplyProfile(defaults, prof)
	useRoleOnly := *roleOnly || (prof != nil && prof.RoleOnlyMode)

	target := filepath.Join(cwd, ".agents")
	skills, personas, err := installSkillsAndPersonas(srcFS, target, true, defaults, activeAgents, useRoleOnly)
	if err != nil {
		return err
	}
	docsCopied, err := InstallRenderedInstructions(embeddedAgents, cwd, defaults, activeAgents, useRoleOnly)
	if err != nil {
		return err
	}

	// Update .kora/agents.config.json if .kora exists or --local was explicitly passed
	stateDir := models.ResolveWriteStateDir(cwd)
	agentsCfgPath := filepath.Join(stateDir, "agents.config.json")
	if _, err := os.Stat(stateDir); err == nil || *localFlag {
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			return err
		}
		if err := writeJSONFile(agentsCfgPath, activeAgents); err != nil {
			return err
		}
		if *gitignoreRules && !useRoleOnly {
			_ = ensureGitignore(filepath.Join(cwd, ".gitignore"), append(InstructionGitignoreEntries(), MediaGitignoreEntries()...))
		}
	}

	fmt.Fprintf(out, "[kora] Local setup complete: %d skill(s), %d persona(s) -> %s (+ %d instruction file(s) in %s)\n", skills, personas, target, docsCopied, cwd)
	return nil
}

func parseRosterOverrides(raw string) (map[string]profile.RosterOverride, error) {
	out := map[string]profile.RosterOverride{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, nil
	}
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		id, name, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("invalid --set entry %q (expected id=Name)", pair)
		}
		id = strings.ToLower(strings.TrimSpace(id))
		name = strings.TrimSpace(name)
		if id == "" || name == "" {
			return nil, fmt.Errorf("invalid --set entry %q (empty id or name)", pair)
		}
		out[id] = profile.RosterOverride{Name: name}
	}
	return out, nil
}

// InstructionGitignoreEntries returns the standard gitignore entries that keep personal agent names out of Git.
func InstructionGitignoreEntries() []string {
	return []string{".kora/", "AGENTS.md", "CLAUDE.md", "Rules.md", ".agents/", ".claude/"}
}

// MediaGitignoreEntries returns the standard gitignore entries that keep heavy design inspirations,
// reference captures, and video recordings out of remote Git repositories.
func MediaGitignoreEntries() []string {
	return []string{".kora/", "ref/", "inspirations/", "*.mp4", "*.mov"}
}

// InstallLocalInstructions writes AGENTS.md, CLAUDE.md, and Rules.md into cwd if embeddedAgents is provided.
func InstallLocalInstructions(embeddedAgents fs.FS, cwd string) (int, error) {
	defaults := models.DefaultAgents()
	return InstallRenderedInstructions(embeddedAgents, cwd, defaults, defaults, false)
}

// InstallRenderedInstructions writes AGENTS.md, CLAUDE.md, and Rules.md into cwd rendered for activeAgents (or Role-Titles Only).
func InstallRenderedInstructions(embeddedAgents fs.FS, cwd string, defaults, active []models.AgentConfig, roleOnly bool) (int, error) {
	if embeddedAgents == nil {
		return 0, nil
	}
	files := []string{"AGENTS.md", "CLAUDE.md", "Rules.md"}
	copied := 0
	for _, name := range files {
		data, err := fs.ReadFile(embeddedAgents, name)
		if err != nil {
			continue
		}
		rendered := profile.RenderText(string(data), defaults, active, roleOnly)
		if err := os.WriteFile(filepath.Join(cwd, name), []byte(rendered), 0o644); err != nil {
			return copied, fmt.Errorf("write %s: %w", name, err)
		}
		copied++
	}
	return copied, nil
}

func installSkillsAndPersonas(srcFS fs.FS, targetBase string, includePersonas bool, defaults, active []models.AgentConfig, roleOnly bool) (int, int, error) {
	skillsDest := filepath.Join(targetBase, "skills")
	if err := copySubtree(srcFS, "skills", skillsDest, defaults, active, roleOnly); err != nil {
		return 0, 0, fmt.Errorf("copy skills to %s: %w", skillsDest, err)
	}
	skillCount := countMatchingFiles(skillsDest, "SKILL.md")

	personaCount := 0
	if includePersonas {
		if _, err := fs.Stat(srcFS, "personas"); err == nil {
			personasDest := filepath.Join(targetBase, "personas")
			if err := copySubtree(srcFS, "personas", personasDest, defaults, active, roleOnly); err != nil {
				return 0, 0, fmt.Errorf("copy personas to %s: %w", personasDest, err)
			}
			personaCount = countExtFiles(personasDest, ".md")
		}
	}

	return skillCount, personaCount, nil
}

func copySubtree(srcFS fs.FS, srcRoot, destRoot string, defaults, active []models.AgentConfig, roleOnly bool) error {
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(srcFS, srcRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcRoot, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		target := filepath.Join(destRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(srcFS, path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			data = []byte(profile.RenderText(string(data), defaults, active, roleOnly))
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func countMatchingFiles(root, filename string) int {
	count := 0
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == filename {
			count++
		}
		return nil
	})
	return count
}

func countExtFiles(root, ext string) int {
	count := 0
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			count++
		}
	}
	return count
}

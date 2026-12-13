package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"varena/internal/models"
)

var modeRank = map[string]int{
	"hackathon": 1,
	"mvp":       2,
	"bootstrap": 3,
	"prod":      4,
}

// DefaultRegistry returns the initial .varena/tools.registry.json.
func DefaultRegistry() models.ToolsRegistry {
	return models.ToolsRegistry{
		SchemaVersion: "2.0",
		Tools: []models.ToolRegistryEntry{
			{Name: "Git/GitHub MCP", Type: "mcp", MinMode: "hackathon", Command: "gh", Fallback: "git CLI", Agents: []string{"rit", "shardy"}, Enabled: true},
			{Name: "Context7 MCP", Type: "mcp", MinMode: "hackathon", Fallback: "Local framework docs", Agents: []string{"prash", "tejas", "ayush", "mohit"}, Enabled: true},
			{Name: "Playwright MCP", Type: "mcp", MinMode: "hackathon", Command: "npx", Fallback: "Local headless browser", Agents: []string{"isha", "shardy", "ayush", "sarth", "harsh"}, Enabled: true},
			{Name: "Stitch MCP", Type: "mcp", MinMode: "hackathon", Fallback: "docs/DESIGN.md + HTML wireframe", Agents: []string{"isha", "ayush", "mohit", "gurya"}, Enabled: true},
			{Name: "Varena Question MCP", Type: "mcp", MinMode: "hackathon", Command: "varena", Fallback: "Structured chat MCQ", Agents: []string{"rit", "susu", "isha", "prash", "disha", "shardy", "raj"}, Enabled: true},
			{Name: "Firecrawl MCP", Type: "mcp", MinMode: "mvp", Fallback: "Playwright MCP", Agents: []string{"harsh", "isha", "prash", "ayush", "tejas", "hritik", "deven"}, Enabled: true},
			{Name: "Postgres / Supabase MCP", Type: "mcp", MinMode: "mvp", Fallback: "SQLite local", Agents: []string{"prash", "chetas"}, Enabled: true},
			{Name: "PostHog / Mixpanel MCP", Type: "mcp", MinMode: "bootstrap", Fallback: "Local JSONL funnel log", Agents: []string{"hritik"}, Enabled: false},
			{Name: "Vector DB MCP", Type: "mcp", MinMode: "mvp", Fallback: "Local embeddings / SQLite", Agents: []string{"tejas"}, Enabled: false},
			{Name: "Semgrep / Trivy CLI", Type: "cli", MinMode: "hackathon", Command: "semgrep", Fallback: "Manual 85-check audit", Agents: []string{"shardy"}, Enabled: true},
			{Name: "Optics CLI", Type: "cli", MinMode: "hackathon", Command: "optics", Fallback: "Playwright / Gradle test", Agents: []string{"vicky", "sarth"}, Enabled: false},
			{Name: "FFmpeg CLI", Type: "cli", MinMode: "hackathon", Command: "ffmpeg", Fallback: "Static PNG/SVG assets", Agents: []string{"deven", "sumedh"}, Enabled: false},
			{Name: "Hugging Face CLI", Type: "cli", MinMode: "hackathon", Command: "huggingface-cli", Fallback: "Local ONNX / scikit-learn", Agents: []string{"tejas"}, Enabled: false},
			{Name: "Kaggle CLI", Type: "cli", MinMode: "hackathon", Command: "kaggle", Fallback: "Local notebook", Agents: []string{"tejas"}, Enabled: false},
			{Name: "Foundry CLI", Type: "cli", MinMode: "hackathon", Command: "forge", Fallback: "Hardhat local", Agents: []string{"vish"}, Enabled: false},
			{Name: "Flutter CLI", Type: "cli", MinMode: "hackathon", Command: "flutter", Fallback: "React Native / Expo", Agents: []string{"mohit"}, Enabled: false},
		},
	}
}

// DoctorEntry represents one CLI/tool health check result.
type DoctorEntry struct {
	Name        string `json:"name"`
	Command     string `json:"command,omitempty"`
	Status      string `json:"status"` // OK (Native) | UNCONFIGURED | FALLBACK | LOCKED_BY_MODE | ON_DEMAND
	Detail      string `json:"detail,omitempty"`
	OnDemand    bool   `json:"on_demand,omitempty"`
	InstallHint string `json:"install_hint,omitempty"`
	Fallback    string `json:"fallback,omitempty"`
}

// Probe abstracts binary lookup and sub-diagnostic execution for deterministic testing.
type Probe interface {
	LookPath(cmd string) (string, error)
	Run(cmd string, args ...string) (string, error)
}

type osProbe struct{}

func (osProbe) LookPath(cmd string) (string, error) {
	return exec.LookPath(cmd)
}

func (osProbe) Run(cmd string, args ...string) (string, error) {
	out, err := exec.Command(cmd, args...).CombinedOutput()
	return string(out), err
}

type doctorCLISpec struct {
	Name     string
	Cmd      string
	MinMode  string
	Hint     string
	Fallback string
	Agents   []string
	OnDemand bool
}

var doctorCLIs = []doctorCLISpec{
	{Name: "git", Cmd: "git", MinMode: "hackathon", Hint: "Install Git: https://git-scm.com/downloads", Fallback: "Required for VCS"},
	{Name: "gh", Cmd: "gh", MinMode: "hackathon", Hint: "Install GitHub CLI: winget install GitHub.cli", Fallback: "git CLI"},
	{Name: "node", Cmd: "node", MinMode: "hackathon", Hint: "Install Node.js LTS: https://nodejs.org/", Fallback: "Required for JS/TS & Playwright"},
	{Name: "python", Cmd: "python", MinMode: "hackathon", Hint: "Install Python / uv: https://docs.astral.sh/uv/", Fallback: "Required for Python/ML"},
	{Name: "flutter", Cmd: "flutter", MinMode: "hackathon", Hint: "Install Flutter SDK: https://flutter.dev/", Fallback: "React Native / Web"},
	{Name: "optics", Cmd: "optics", MinMode: "hackathon", Hint: "Install Optics CLI for Alpha/Beta QA", Fallback: "Playwright / Gradle"},
	{Name: "semgrep", Cmd: "semgrep", MinMode: "hackathon", Hint: "uv tool install semgrep", Fallback: "Manual 85-check audit"},
	{Name: "trivy", Cmd: "trivy", MinMode: "hackathon", Hint: "winget install AquaSecurity.Trivy", Fallback: "Manual dependency review"},
	{Name: "ffmpeg", Cmd: "ffmpeg", MinMode: "hackathon", Hint: "winget install Gyan.FFmpeg", Fallback: "Static PNG/SVG assets"},
	{Name: "kaggle", Cmd: "kaggle", MinMode: "hackathon", Hint: "uv tool install kaggle", Fallback: "Local training script", Agents: []string{"tejas"}, OnDemand: true},
	{Name: "huggingface-cli", Cmd: "huggingface-cli", MinMode: "hackathon", Hint: "uv tool install huggingface_hub", Fallback: "Local ONNX / scikit-learn", Agents: []string{"tejas"}, OnDemand: true},
	{Name: "forge", Cmd: "forge", MinMode: "hackathon", Hint: "Install Foundry: https://getfoundry.sh/", Fallback: "Hardhat local", Agents: []string{"vish"}, OnDemand: true},
}

// Doctor checks installed CLIs and sub-diagnostics using the default OS probe.
func Doctor(cwd string) ([]DoctorEntry, error) {
	return DoctorWithProbe(cwd, 0, nil)
}

// DoctorWithProbe checks required CLIs and phase-aware runtime sub-diagnostics,
// returning OK (Native) | UNCONFIGURED | FALLBACK | LOCKED_BY_MODE | ON_DEMAND.
func DoctorWithProbe(cwd string, phase int, p Probe) ([]DoctorEntry, error) {
	if p == nil {
		p = osProbe{}
	}
	projMode := readProjectMode(cwd)
	curRank := modeRank[projMode]
	if curRank == 0 {
		curRank = modeRank["mvp"]
	}
	hiredIDs := readHiredIDs(cwd)
	reg := loadOrDefaultRegistry(cwd)

	specs := append([]doctorCLISpec(nil), doctorCLIs...)
	if phase == 5 || isAndroidProject(cwd) || registryHasCommand(reg, "adb") {
		specs = append(specs, doctorCLISpec{
			Name:     "adb",
			Cmd:      "adb",
			MinMode:  "hackathon",
			Hint:     "Install Android Platform Tools (adb)",
			Fallback: "Android emulator / manual device install",
			Agents:   []string{"gurya", "mohit", "vicky", "sarth"},
		})
	}
	if phase == 5 || isWebProject(cwd) {
		specs = append(specs, doctorCLISpec{
			Name:     "playwright",
			Cmd:      "npx",
			MinMode:  "hackathon",
			Hint:     "npm i -D playwright && npx playwright install",
			Fallback: "Local headless browser",
			Agents:   []string{"isha", "shardy", "ayush", "sarth", "harsh"},
		})
	}

	results := make([]DoctorEntry, 0, len(specs))
	for _, c := range specs {
		reqRank := modeRank[c.MinMode]
		if curRank < reqRank {
			results = append(results, DoctorEntry{
				Name: c.Name, Command: c.Cmd, Status: "LOCKED_BY_MODE", OnDemand: c.OnDemand,
				Detail:      fmt.Sprintf("Locked below %s mode", c.MinMode),
				InstallHint: fmt.Sprintf("Requires %s mode+", c.MinMode), Fallback: c.Fallback,
			})
			continue
		}
		resolvedPath, err := p.LookPath(c.Cmd)
		if err == nil {
			results = append(results, evaluateNativeCLI(cwd, c, resolvedPath, p))
			continue
		}
		if c.OnDemand && !anyHired(hiredIDs, c.Agents) {
			results = append(results, DoctorEntry{
				Name: c.Name, Command: c.Cmd, Status: "ON_DEMAND", OnDemand: true,
				Detail:      fmt.Sprintf("On-demand for %s", strings.Join(c.Agents, "/")),
				InstallHint: fmt.Sprintf("On-demand (required only when %s is spawned); %s", strings.Join(c.Agents, "/"), c.Hint),
				Fallback:    c.Fallback,
			})
			continue
		}
		results = append(results, DoctorEntry{
			Name: c.Name, Command: c.Cmd, Status: "FALLBACK", OnDemand: c.OnDemand,
			Detail:      fmt.Sprintf("%s not on PATH; fallback: %s", c.Cmd, c.Fallback),
			InstallHint: c.Hint, Fallback: c.Fallback,
		})
	}
	return results, nil
}

func evaluateNativeCLI(cwd string, c doctorCLISpec, resolvedPath string, p Probe) DoctorEntry {
	entry := DoctorEntry{
		Name:     c.Name,
		Command:  c.Cmd,
		Status:   "OK (Native)",
		Detail:   resolvedPath,
		OnDemand: c.OnDemand,
		Fallback: c.Fallback,
	}

	switch c.Name {
	case "optics":
		out, err := p.Run("optics", "doctor")
		if hasOpticsWarnings(out, err) {
			entry.Status = "UNCONFIGURED"
			entry.Detail = summarizeDiagnostic(out, err, "optics doctor reported missing engines or warnings")
			entry.InstallHint = "optics setup --install playwright"
		} else if strings.TrimSpace(out) != "" {
			entry.Detail = "optics doctor passed"
		}
	case "adb":
		out, err := p.Run("adb", "devices")
		lower := strings.ToLower(out)
		if err != nil || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "offline") {
			entry.Status = "UNCONFIGURED"
			entry.Detail = summarizeDiagnostic(out, err, "adb devices reported unauthorized or offline device")
			entry.InstallHint = "Reconnect device and authorize USB debugging, then run `adb devices`"
		} else {
			entry.Detail = "adb devices ready"
		}
	case "node":
		out, err := p.Run("node", "-v")
		if err != nil {
			entry.Status = "UNCONFIGURED"
			entry.Detail = summarizeDiagnostic(out, err, "node -v failed")
			entry.InstallHint = c.Hint
		} else if v := strings.TrimSpace(out); v != "" {
			entry.Detail = "node " + v
		}
	case "playwright":
		if hasLocalPlaywright(cwd) {
			entry.Detail = "local node_modules playwright resolved"
			return entry
		}
		out, err := p.Run("npx", "--no-install", "playwright", "--version")
		if err != nil {
			entry.Status = "UNCONFIGURED"
			entry.Detail = summarizeDiagnostic(out, err, "local playwright binary not installed")
			entry.InstallHint = c.Hint
		} else if v := strings.TrimSpace(out); v != "" {
			entry.Detail = v
		}
	}
	return entry
}

func hasOpticsWarnings(out string, err error) bool {
	lower := strings.ToLower(out)
	if strings.Contains(out, "⚠️") ||
		strings.Contains(lower, "not installed") ||
		strings.Contains(lower, "warning") ||
		strings.Contains(lower, "failure") {
		return true
	}
	return err != nil && strings.TrimSpace(out) == ""
}

func summarizeDiagnostic(out string, err error, fallback string) string {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if strings.Contains(t, "⚠️") ||
			strings.Contains(lower, "not installed") ||
			strings.Contains(lower, "warning") ||
			strings.Contains(lower, "failure") ||
			strings.Contains(lower, "unauthorized") ||
			strings.Contains(lower, "offline") {
			return t
		}
	}
	if s := strings.TrimSpace(out); s != "" {
		firstLine := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")[0]
		return strings.TrimSpace(firstLine)
	}
	if err != nil {
		return fmt.Sprintf("%s (%v)", fallback, err)
	}
	return fallback
}

func isAndroidProject(cwd string) bool {
	for _, marker := range []string{"pubspec.yaml", "build.gradle", "build.gradle.kts", "android"} {
		if _, err := os.Stat(filepath.Join(cwd, marker)); err == nil {
			return true
		}
	}
	return false
}

func isWebProject(cwd string) bool {
	_, err := os.Stat(filepath.Join(cwd, "package.json"))
	return err == nil
}

func hasLocalPlaywright(cwd string) bool {
	for _, rel := range []string{
		filepath.Join("node_modules", ".bin", "playwright"),
		filepath.Join("node_modules", ".bin", "playwright.cmd"),
	} {
		if _, err := os.Stat(filepath.Join(cwd, rel)); err == nil {
			return true
		}
	}
	return false
}

func registryHasCommand(reg models.ToolsRegistry, cmd string) bool {
	for _, t := range reg.Tools {
		if strings.EqualFold(t.Command, cmd) {
			return true
		}
	}
	return false
}

// SyncInstalledTools probes binaries with Command != "" and auto-enables those
// found on PATH and allowed by the workspace PROJECT_MODE.
func SyncInstalledTools(cwd string, p Probe) (models.ToolsRegistry, error) {
	if p == nil {
		p = osProbe{}
	}
	projMode := readProjectMode(cwd)
	curRank := modeRank[projMode]
	if curRank == 0 {
		curRank = modeRank["mvp"]
	}
	reg := loadOrDefaultRegistry(cwd)
	for i := range reg.Tools {
		entry := &reg.Tools[i]
		if entry.Command == "" {
			continue
		}
		if curRank < modeRank[entry.MinMode] {
			continue
		}
		if _, err := p.LookPath(entry.Command); err == nil {
			entry.Enabled = true
		}
	}
	if err := saveRegistry(cwd, reg); err != nil {
		return models.ToolsRegistry{}, err
	}
	return reg, nil
}

// SyncResult summarizes `varena tools sync`.
type SyncResult struct {
	Harness      string   `json:"harness"`
	EnabledMCPs  []string `json:"enabled_mcps"`
	DisabledMCPs []string `json:"disabled_mcps"`
	ManifestPath string   `json:"manifest_path"`
	ConfigFiles  []string `json:"config_files,omitempty"`
}

const stitchMCPURL = "https://stitch.googleapis.com/mcp"

// Sync enables MCPs required by currently hired agents and allowed by PROJECT_MODE,
// preserves installed CLI binaries as enabled, and writes harness MCP configs
// for Antigravity, Claude Code, Cursor, and Codex.
func Sync(cwd, harness string) (*SyncResult, error) {
	return SyncWithProbe(cwd, harness, nil)
}

// SyncWithProbe is the probe-injectable implementation of Sync.
func SyncWithProbe(cwd, harness string, p Probe) (*SyncResult, error) {
	if p == nil {
		p = osProbe{}
	}
	if harness == "" {
		harness = "all"
	}
	projMode := readProjectMode(cwd)
	curRank := modeRank[projMode]
	if curRank == 0 {
		curRank = modeRank["mvp"]
	}

	hiredIDs := readHiredIDs(cwd)

	reg := loadOrDefaultRegistry(cwd)
	res := &SyncResult{Harness: harness}
	stitchEnabled := false
	questionMCPEnabled := false

	for i := range reg.Tools {
		entry := &reg.Tools[i]
		needed := false
		for _, id := range entry.Agents {
			if hiredIDs[id] {
				needed = true
				break
			}
		}
		allowed := curRank >= modeRank[entry.MinMode]
		installedCLI := false
		if entry.Type == "cli" && entry.Command != "" && allowed {
			if _, err := p.LookPath(entry.Command); err == nil {
				installedCLI = true
			}
		}

		if (needed && allowed) || installedCLI {
			entry.Enabled = true
			if entry.Type == "mcp" {
				res.EnabledMCPs = append(res.EnabledMCPs, entry.Name)
				if strings.EqualFold(entry.Name, "Stitch MCP") {
					stitchEnabled = true
				}
				if strings.EqualFold(entry.Name, "Varena Question MCP") {
					questionMCPEnabled = true
				}
			}
		} else {
			entry.Enabled = false
			if entry.Type == "mcp" {
				res.DisabledMCPs = append(res.DisabledMCPs, entry.Name)
			}
		}
	}

	if err := saveRegistry(cwd, reg); err != nil {
		return nil, err
	}

	stitchKey := readEnvKey(cwd, "STITCH_API_KEY")
	stitchHeaderVal := stitchKey
	if stitchHeaderVal == "" {
		stitchHeaderVal = "${STITCH_API_KEY}"
	}

	var configFiles []string
	var harnessConfigs map[string]any
	if stitchEnabled || questionMCPEnabled {
		var err error
		harnessConfigs, configFiles, err = writeHarnessMCPConfigs(cwd, harness, stitchEnabled, stitchHeaderVal, questionMCPEnabled)
		if err != nil {
			return nil, err
		}
		res.ConfigFiles = configFiles
	}

	// Write a lean harness MCP profile under .varena/mcp.synced.<harness>.json
	outPath := filepath.Join(cwd, ".varena", fmt.Sprintf("mcp.synced.%s.json", strings.ToLower(harness)))
	payload := map[string]any{
		"harness":       harness,
		"project_mode":  projMode,
		"enabled_mcps":  res.EnabledMCPs,
		"disabled_mcps": res.DisabledMCPs,
	}
	if stitchEnabled {
		payload["stitch_mcp"] = map[string]any{
			"url":             stitchMCPURL,
			"api_key_source":  ".varena/.env:STITCH_API_KEY",
			"api_key_present": stitchKey != "",
			"harness_configs": harnessConfigs,
			"config_files":    configFiles,
		}
	}
	if questionMCPEnabled {
		payload["varena_question_mcp"] = map[string]any{
			"command":      "varena",
			"args":         []string{"mcp", "--workspace", cwd},
			"config_files": configFiles,
		}
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	if err := os.WriteFile(outPath, b, 0o644); err != nil {
		return nil, err
	}
	res.ManifestPath = outPath
	return res, nil
}

// Disable marks an MCP or tool disabled in .varena/tools.registry.json.
func Disable(cwd, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("tool/MCP name is required")
	}
	reg := loadOrDefaultRegistry(cwd)
	found := false
	for i := range reg.Tools {
		if strings.EqualFold(reg.Tools[i].Name, name) {
			reg.Tools[i].Enabled = false
			found = true
		}
	}
	if !found {
		return fmt.Errorf("tool %q not found in .varena/tools.registry.json", name)
	}
	return saveRegistry(cwd, reg)
}

// Allocate upserts a tool in .varena/tools.registry.json with its assigned agents, min_mode, and fallback.
func Allocate(cwd string, entry models.ToolRegistryEntry) (models.ToolsRegistry, error) {
	entry.Name = strings.TrimSpace(entry.Name)
	if entry.Name == "" {
		return models.ToolsRegistry{}, fmt.Errorf("tool name is required")
	}
	if entry.Type == "" {
		entry.Type = "mcp"
	}
	if entry.MinMode == "" {
		entry.MinMode = "hackathon"
	}
	reg := loadOrDefaultRegistry(cwd)
	updated := false
	for i := range reg.Tools {
		if strings.EqualFold(reg.Tools[i].Name, entry.Name) {
			reg.Tools[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		reg.Tools = append(reg.Tools, entry)
	}
	if err := saveRegistry(cwd, reg); err != nil {
		return models.ToolsRegistry{}, err
	}
	return reg, nil
}

// LoadRegistry returns the current .varena/tools.registry.json (or default).
func LoadRegistry(cwd string) models.ToolsRegistry {
	return loadOrDefaultRegistry(cwd)
}

func readProjectMode(cwd string) string {
	raw, err := os.ReadFile(filepath.Join(cwd, ".varena", "PROJECT_STATE.json"))
	if err != nil {
		return "mvp"
	}
	var st models.ProjectState
	if json.Unmarshal(raw, &st) != nil || st.ProjectMode == "" {
		return "mvp"
	}
	return st.ProjectMode
}

func loadOrDefaultRegistry(cwd string) models.ToolsRegistry {
	p := filepath.Join(cwd, ".varena", "tools.registry.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return DefaultRegistry()
	}
	var reg models.ToolsRegistry
	if json.Unmarshal(raw, &reg) != nil || len(reg.Tools) == 0 {
		return DefaultRegistry()
	}
	return reg
}

func saveRegistry(cwd string, reg models.ToolsRegistry) error {
	p := filepath.Join(cwd, ".varena", "tools.registry.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func readHiredIDs(cwd string) map[string]bool {
	hiredIDs := map[string]bool{}
	raw, err := os.ReadFile(filepath.Join(cwd, ".varena", "agents.config.json"))
	if err != nil {
		return hiredIDs
	}
	var agents []models.AgentConfig
	if json.Unmarshal(raw, &agents) == nil {
		for _, a := range agents {
			if a.Hired {
				hiredIDs[a.ID] = true
			}
		}
	}
	return hiredIDs
}

func anyHired(hiredIDs map[string]bool, agents []string) bool {
	for _, id := range agents {
		if hiredIDs[id] {
			return true
		}
	}
	return false
}

func readEnvKey(cwd, key string) string {
	raw, err := os.ReadFile(filepath.Join(cwd, ".varena", ".env"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return ""
}

func writeHarnessMCPConfigs(cwd, harness string, stitchEnabled bool, apiKey string, questionMCPEnabled bool) (map[string]any, []string, error) {
	target := strings.ToLower(strings.TrimSpace(harness))
	targets := []string{"antigravity", "claude", "cursor", "codex"}
	if target != "" && target != "all" {
		switch target {
		case "antigravity", "claude", "cursor", "codex":
			targets = []string{target}
		default:
			targets = nil
		}
	}

	mcpDir := filepath.Join(cwd, ".varena", "mcp")
	if len(targets) > 0 {
		if err := os.MkdirAll(mcpDir, 0o755); err != nil {
			return nil, nil, err
		}
	}

	configs := map[string]any{}
	var files []string

	varenaEntry := map[string]any{
		"command": "varena",
		"args":    []string{"mcp", "--workspace", cwd},
	}

	for _, h := range targets {
		switch h {
		case "antigravity":
			servers := map[string]any{}
			if stitchEnabled {
				servers["stitch"] = map[string]any{
					"serverUrl": stitchMCPURL,
					"headers":   map[string]string{"X-Goog-Api-Key": apiKey},
				}
			}
			if questionMCPEnabled {
				servers["varena"] = varenaEntry
			}
			cfg := map[string]any{"mcpServers": servers}
			configs["antigravity"] = cfg
			p := filepath.Join(mcpDir, "antigravity.mcp.json")
			if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
				if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
					return nil, nil, err
				}
				files = append(files, filepath.ToSlash(filepath.Join(".varena", "mcp", "antigravity.mcp.json")))
			}
		case "claude":
			servers := map[string]any{}
			if stitchEnabled {
				servers["stitch"] = map[string]any{
					"type":    "http",
					"url":     stitchMCPURL,
					"headers": map[string]string{"X-Goog-Api-Key": apiKey},
				}
			}
			if questionMCPEnabled {
				servers["varena"] = varenaEntry
			}
			cfg := map[string]any{"mcpServers": servers}
			configs["claude"] = cfg
			p := filepath.Join(mcpDir, "claude.mcp.json")
			if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
				if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
					return nil, nil, err
				}
				files = append(files, filepath.ToSlash(filepath.Join(".varena", "mcp", "claude.mcp.json")))
			}
		case "cursor":
			servers := map[string]any{}
			if stitchEnabled {
				servers["stitch"] = map[string]any{
					"url":     stitchMCPURL,
					"headers": map[string]string{"X-Goog-Api-Key": apiKey},
				}
			}
			if questionMCPEnabled {
				servers["varena"] = varenaEntry
			}
			cfg := map[string]any{"mcpServers": servers}
			configs["cursor"] = cfg
			p := filepath.Join(mcpDir, "cursor.mcp.json")
			if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
				if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
					return nil, nil, err
				}
				files = append(files, filepath.ToSlash(filepath.Join(".varena", "mcp", "cursor.mcp.json")))
			}
		case "codex":
			var tomlB strings.Builder
			codexMap := map[string]any{}
			if stitchEnabled {
				tomlB.WriteString(fmt.Sprintf("[mcp_servers.stitch]\nurl = %q\nhttp_headers = { \"X-Goog-Api-Key\" = %q }\n", stitchMCPURL, apiKey))
				codexMap["stitch"] = map[string]any{
					"url":          stitchMCPURL,
					"http_headers": map[string]string{"X-Goog-Api-Key": apiKey},
				}
			}
			if questionMCPEnabled {
				if tomlB.Len() > 0 {
					tomlB.WriteString("\n")
				}
				tomlB.WriteString(fmt.Sprintf("[mcp_servers.varena]\ncommand = %q\nargs = [%q, %q, %q]\n", "varena", "mcp", "--workspace", cwd))
				codexMap["varena"] = varenaEntry
			}
			configs["codex"] = codexMap
			p := filepath.Join(mcpDir, "codex.config.toml")
			if err := os.WriteFile(p, []byte(tomlB.String()), 0o644); err != nil {
				return nil, nil, err
			}
			files = append(files, filepath.ToSlash(filepath.Join(".varena", "mcp", "codex.config.toml")))
		}
	}
	return configs, files, nil
}

package env

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	TierMandatory = "MANDATORY"
	TierOptional  = "OPTIONAL"
)

// KeySpec describes one Kora root or project environment variable.
type KeySpec struct {
	Name   string
	Tier   string
	UsedBy string
}

// CheckEntry represents the presence status of a KeySpec without exposing its value.
type CheckEntry struct {
	Key    string `json:"key"`
	Tier   string `json:"tier"`
	Status string `json:"status"` // SET | MISSING
	UsedBy string `json:"used_by"`
}

var specs = []KeySpec{
	// MANDATORY
	{Name: "GEMINI_API_KEY", Tier: TierMandatory, UsedBy: "Gemini Decision 1 System 1 engine & Optics Gemini"},
	{Name: "STITCH_API_KEY", Tier: TierMandatory, UsedBy: "Google Stitch MCP for Isha UI/UX"},
	// OPTIONAL (MCPs, Gateway & Tools)
	{Name: "FIRECRAWL_API_KEY", Tier: TierOptional, UsedBy: "Harsh/Isha/Hritik Firecrawl MCP"},
	{Name: "CONTEXT7_API_KEY", Tier: TierOptional, UsedBy: "Prash/Ayush/Tejas Context7 MCP"},
	{Name: "GITHUB_TOKEN", Tier: TierOptional, UsedBy: "Rit/Shardy/Prem GitHub MCP & gh"},
	{Name: "DATABASE_URL", Tier: TierOptional, UsedBy: "Prash/Chetas Postgres/Supabase MCP"},
	{Name: "SUPABASE_ACCESS_TOKEN", Tier: TierOptional, UsedBy: "Prash/Chetas Postgres/Supabase MCP"},
	{Name: "POSTHOG_API_KEY", Tier: TierOptional, UsedBy: "Hritik Growth/Analytics MCP"},
	{Name: "HF_TOKEN", Tier: TierOptional, UsedBy: "Tejas Hugging Face hf CLI"},
	{Name: "KORA_GATEWAY_URL", Tier: TierOptional, UsedBy: "Raj BYOK AI Gateway (LiteLLM/Bifrost/Agentgateway)"},
	{Name: "KORA_GATEWAY_API_KEY", Tier: TierOptional, UsedBy: "Raj BYOK AI Gateway (LiteLLM/Bifrost/Agentgateway)"},
}

// KeySpecs returns a copy of all mandatory and optional Kora key specifications.
func KeySpecs() []KeySpec {
	out := make([]KeySpec, len(specs))
	copy(out, specs)
	return out
}

// DefaultHomeDir resolves the user's home directory.
func DefaultHomeDir() (string, error) {
	return os.UserHomeDir()
}

// RootEnvPath returns <homeDir>/.kora/.env.
func RootEnvPath(homeDir string) string {
	return filepath.Join(homeDir, ".kora", ".env")
}

// RootEnvExamplePath returns <homeDir>/.kora/.env.example.
func RootEnvExamplePath(homeDir string) string {
	return filepath.Join(homeDir, ".kora", ".env.example")
}

// ParseFile parses KEY=VALUE pairs from a .env file.
func ParseFile(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseContent(string(raw)), nil
}

// ParseContent parses KEY=VALUE pairs from .env text.
func ParseContent(content string) map[string]string {
	out := map[string]string{}
	for _, rawLine := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if (strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`)) ||
				(strings.HasPrefix(v, `'`) && strings.HasSuffix(v, `'`)) {
				v = v[1 : len(v)-1]
			}
		}
		if k != "" {
			out[k] = v
		}
	}
	return out
}

// LoadStartupEnv auto-loads ~/.kora/.env and <cwd>/.kora/.env into the process
// environment without overwriting already-set OS environment variables.
func LoadStartupEnv(cwd string) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = ""
	}
	LoadStartupEnvFrom(homeDir, cwd)
}

// LoadStartupEnvFrom loads <homeDir>/.kora/.env and <cwd>/.kora/.env into process env
// without overwriting non-empty OS environment variables.
func LoadStartupEnvFrom(homeDir, cwd string) {
	merged := map[string]string{}
	if strings.TrimSpace(homeDir) != "" {
		if m, err := ParseFile(RootEnvPath(homeDir)); err == nil {
			for k, v := range m {
				if v != "" {
					merged[k] = v
				}
			}
		}
	}
	if strings.TrimSpace(cwd) != "" {
		if m, err := ParseFile(filepath.Join(cwd, ".kora", ".env")); err == nil {
			for k, v := range m {
				if v != "" {
					merged[k] = v
				}
			}
		}
	}
	for k, v := range merged {
		if existing, exists := os.LookupEnv(k); exists && strings.TrimSpace(existing) != "" {
			continue
		}
		_ = os.Setenv(k, v)
	}
}

// LoadMerged returns merged key/value pairs from ~/.kora/.env, <cwd>/.kora/.env,
// and non-empty OS environment variables (OS > project > root).
func LoadMerged(homeDir, cwd string) map[string]string {
	merged := map[string]string{}
	if strings.TrimSpace(homeDir) != "" {
		if m, err := ParseFile(RootEnvPath(homeDir)); err == nil {
			for k, v := range m {
				merged[k] = v
			}
		}
	}
	if strings.TrimSpace(cwd) != "" {
		if m, err := ParseFile(filepath.Join(cwd, ".kora", ".env")); err == nil {
			for k, v := range m {
				if v != "" || merged[k] == "" {
					merged[k] = v
				}
			}
		}
	}
	for _, spec := range specs {
		if v, ok := os.LookupEnv(spec.Name); ok && strings.TrimSpace(v) != "" {
			merged[spec.Name] = v
		}
	}
	return merged
}

// TemplateContent returns the commented [MANDATORY] and [OPTIONAL] ~/.kora/.env template.
func TemplateContent() string {
	var b strings.Builder
	b.WriteString("# ==============================================================================\n")
	b.WriteString("# Kora Global Environment (~/.kora/.env)\n")
	b.WriteString("# Auto-loaded on `kora` startup without overwriting existing OS env vars.\n")
	b.WriteString("# Never commit raw keys to Git.\n")
	b.WriteString("# ==============================================================================\n\n")
	b.WriteString("# [MANDATORY]\n")
	for _, s := range specs {
		if s.Tier != TierMandatory {
			continue
		}
		b.WriteString(fmt.Sprintf("# %s\n%s=\n", s.UsedBy, s.Name))
	}
	b.WriteString("\n# [OPTIONAL]\n")
	for _, s := range specs {
		if s.Tier != TierOptional {
			continue
		}
		b.WriteString(fmt.Sprintf("# %s\n%s=\n", s.UsedBy, s.Name))
	}
	return b.String()
}

// Init creates <homeDir>/.kora/.env (if missing, preserving existing keys) and
// writes <homeDir>/.kora/.env.example with [MANDATORY] and [OPTIONAL] sections.
func Init(homeDir string) (envPath string, examplePath string, createdEnv bool, err error) {
	if strings.TrimSpace(homeDir) == "" {
		return "", "", false, fmt.Errorf("home directory is required")
	}
	dir := filepath.Join(homeDir, ".kora")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", false, err
	}
	envPath = RootEnvPath(homeDir)
	examplePath = RootEnvExamplePath(homeDir)
	tpl := TemplateContent()

	if err := os.WriteFile(examplePath, []byte(tpl), 0o600); err != nil {
		return envPath, examplePath, false, err
	}
	if _, statErr := os.Stat(envPath); os.IsNotExist(statErr) {
		if err := os.WriteFile(envPath, []byte(tpl), 0o600); err != nil {
			return envPath, examplePath, false, err
		}
		createdEnv = true
	}
	return envPath, examplePath, createdEnv, nil
}

// Check inspects mandatory and optional keys without exposing secret values.
func Check(homeDir, cwd string) []CheckEntry {
	merged := LoadMerged(homeDir, cwd)
	entries := make([]CheckEntry, 0, len(specs))
	for _, s := range specs {
		status := "MISSING"
		if strings.TrimSpace(merged[s.Name]) != "" {
			status = "SET"
		}
		entries = append(entries, CheckEntry{
			Key:    s.Name,
			Tier:   s.Tier,
			Status: status,
			UsedBy: s.UsedBy,
		})
	}
	return entries
}

// FormatCheckTable formats CheckEntry items into a clean table with zero secret leakage.
func FormatCheckTable(entries []CheckEntry) string {
	var b strings.Builder
	b.WriteString("KEY                    TIER       STATUS   USED BY\n")
	for _, e := range entries {
		b.WriteString(fmt.Sprintf("%-22s %-10s %-8s %s\n", e.Key, e.Tier, e.Status, e.UsedBy))
	}
	return b.String()
}

// MaskSecret masks a secret string so logs and non-raw exports never reveal raw credentials.
func MaskSecret(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	if len(val) <= 4 {
		return "****"
	}
	return val[:4] + "****"
}

// Export formats set keys for PowerShell (`ps`) or Bash (`bash`).
// Values are masked unless raw == true.
func Export(homeDir, cwd, shell string, raw bool) (string, error) {
	sh := strings.ToLower(strings.TrimSpace(shell))
	if sh == "" {
		if runtime.GOOS == "windows" {
			sh = "ps"
		} else {
			sh = "bash"
		}
	}
	switch sh {
	case "ps", "powershell", "pwsh":
		sh = "ps"
	case "bash", "sh", "zsh":
		sh = "bash"
	default:
		return "", fmt.Errorf("unsupported --shell %q (expected ps|bash)", shell)
	}

	merged := LoadMerged(homeDir, cwd)
	known := map[string]bool{}
	var orderedKeys []string
	for _, s := range specs {
		known[s.Name] = true
		if strings.TrimSpace(merged[s.Name]) != "" {
			orderedKeys = append(orderedKeys, s.Name)
		}
	}
	var extraKeys []string
	for k, v := range merged {
		if !known[k] && strings.TrimSpace(v) != "" {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	orderedKeys = append(orderedKeys, extraKeys...)

	var lines []string
	for _, k := range orderedKeys {
		v := merged[k]
		if !raw {
			v = MaskSecret(v)
		}
		if sh == "ps" {
			escaped := strings.ReplaceAll(v, "`", "``")
			escaped = strings.ReplaceAll(escaped, `"`, "`\"")
			escaped = strings.ReplaceAll(escaped, "$", "`$")
			lines = append(lines, fmt.Sprintf(`$env:%s="%s"`, k, escaped))
		} else {
			escaped := strings.ReplaceAll(v, `'`, `'\''`)
			lines = append(lines, fmt.Sprintf(`export %s='%s'`, k, escaped))
		}
	}
	if len(lines) == 0 {
		return "", nil
	}
	return strings.Join(lines, "\n") + "\n", nil
}

package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type configField struct {
	Key         string
	Default     string
	Kind        string // "bool", "enum", "int"
	Options     []string
	Description string
}

var studioConfigSchema = []configField{
	{Key: "VARENA_AUTO_DASHBOARD", Default: "true", Kind: "bool", Description: "Boot Virtual Agent Office at session start"},
	{Key: "VARENA_DASHBOARD_PORT", Default: "4173", Kind: "int", Description: "Local HTTP/WebSocket dashboard port"},
	{Key: "VARENA_OPEN_BROWSER", Default: "true", Kind: "bool", Description: "Auto-open dashboard in browser on `varena up`"},
	{Key: "VARENA_DEFAULT_MODE", Default: "mvp", Kind: "enum", Options: []string{"hackathon", "mvp", "bootstrap", "prod"}, Description: "Project budget & specialist gating mode"},
	{Key: "VARENA_REQUIRE_PHASE_GATES", Default: "true", Kind: "bool", Description: "Pause & ask Next-Step MCQ at every phase gate"},
	{Key: "VARENA_TOOL_PREFLIGHT", Default: "true", Kind: "bool", Description: "Check required CLIs/MCPs before each phase"},
	{Key: "VARENA_DELEGATE_SUBAGENTS", Default: "true", Kind: "bool", Description: "Allocate tasks & delegate to specialist subagents"},
	{Key: "VARENA_SHOW_AGENT_NAMES_IN_CHAT", Default: "true", Kind: "bool", Description: "Show personal agent names in chat, vdocs/, .varena/"},
	{Key: "VARENA_CAVEMAN_MODE", Default: "full", Kind: "enum", Options: []string{"off", "lite", "full", "ultra"}, Description: "Caveman level for chat, harness calls & handoffs"},
	{Key: "VARENA_CAVEMAN_REVIEW_MODE", Default: "lite", Kind: "enum", Options: []string{"off", "lite", "full", "ultra"}, Description: "Caveman level for commits, code-review & PRs"},
	{Key: "VARENA_CAVECREW_SUBAGENTS", Default: "true", Kind: "bool", Description: "Compress subagent summaries to save context"},
	{Key: "VARENA_PONTAIL_QUALITY", Default: "true", Kind: "bool", Description: "Smallest complete diff + /ponytail-review"},
	{Key: "VARENA_GOAL_LOOP", Default: "true", Kind: "bool", Description: "Anchor tasks to verifiable goal-loop-me criteria"},
	{Key: "VARENA_MODEL_ROUTING", Default: "true", Kind: "bool", Description: "Route heavy/standard/light models by task complexity"},
	{Key: "VARENA_HEAVY_MODEL", Default: "pro", Kind: "model", Options: []string{"pro", "opus", "inherit"}, Description: "Heavy model (complex planning, major bugs, audits)"},
	{Key: "VARENA_HEAVY_EFFORT", Default: "high", Kind: "enum", Options: []string{"medium", "high", "max"}, Description: "Reasoning effort for heavy tasks"},
	{Key: "VARENA_STANDARD_MODEL", Default: "inherit", Kind: "model", Options: []string{"inherit", "sonnet", "pro", "flash"}, Description: "Standard model (feature dev, UI/UX, full QA)"},
	{Key: "VARENA_STANDARD_EFFORT", Default: "medium", Kind: "enum", Options: []string{"low", "medium", "high"}, Description: "Reasoning effort for standard tasks"},
	{Key: "VARENA_LIGHT_MODEL", Default: "flash", Kind: "model", Options: []string{"flash", "flash_lite", "haiku", "mini"}, Description: "Light model (docs, quick review, small tests)"},
	{Key: "VARENA_LIGHT_EFFORT", Default: "low", Kind: "enum", Options: []string{"low", "medium"}, Description: "Reasoning effort for light tasks"},
	{Key: "VARENA_AUTO_MODE", Default: "false", Kind: "bool", Description: "Autonomous post-roundtable execution per PROJECT_MODE"},
	{Key: "VARENA_REF_DIR", Default: "./ref", Kind: "string", Description: "Local git-ignored reference assets directory"},
	{Key: "VARENA_INSPIRATIONS_DIR", Default: "./.varena/inspirations", Kind: "string", Description: "Local git-ignored moodboards, flows & screenshots"},
	{Key: "VARENA_COMPETITOR_SHOTS_DIR", Default: "./.varena/inspirations/competitors", Kind: "string", Description: "Live competitor UI capture directory"},
	{Key: "VARENA_DESIGN_STAGING", Default: "stitch", Kind: "enum", Options: []string{"stitch", "html", "none"}, Description: "Design staging tool (Google Stitch MCP or fallback)"},
	{Key: "VARENA_UI_LIBRARY", Default: "auto", Kind: "enum", Options: []string{"auto", "base-ui", "heroui", "custom", "swiftui", "compose", "flutter", "shadcn"}, Description: "Non-slop UI foundation router override"},
	{Key: "STITCH_API_KEY", Default: "", Kind: "secret", Description: "Google Stitch MCP API key (git-ignored)"},
}

// Config opens an interactive TUI menu for .varena/.env or applies --list / --set updates.
func Config(args []string) error {
	return configWithIO(args, os.Stdin, os.Stdout)
}

func configWithIO(args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.SetOutput(out)
	listOnly := fs.Bool("list", false, "Print current .varena/.env settings and exit")
	setPair := fs.String("set", "", "Set a config key (KEY=VALUE) and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	envPath := filepath.Join(cwd, ".varena", ".env")
	if _, err := os.Stat(envPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(envPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(envPath, []byte(DefaultEnvContent("mvp")), 0o644); err != nil {
			return err
		}
	}

	cfg := LoadEnvConfig(cwd)

	if *listOnly {
		printConfigTable(out, cfg)
		return nil
	}

	if strings.TrimSpace(*setPair) != "" {
		k, v, ok := strings.Cut(*setPair, "=")
		if !ok {
			return fmt.Errorf("expected --set KEY=VALUE, got %q", *setPair)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if err := validateConfigValue(k, v); err != nil {
			return err
		}
		if err := saveEnvKey(envPath, k, v); err != nil {
			return err
		}
		fmt.Fprintf(out, "[varena] Updated %s=%s in .varena/.env\n", k, v)
		return nil
	}

	reader := bufio.NewReader(in)
	for {
		cfg = LoadEnvConfig(cwd)
		fmt.Fprintln(out, "\n=== varena Studio Config (.varena/.env) ===")
		printConfigTable(out, cfg)
		fmt.Fprintf(out, "  [1-%d] Edit/Toggle setting   [r] Reset defaults   [q] Save & Exit\n", len(studioConfigSchema))
		fmt.Fprint(out, "Select option: ")

		choice, err := readLine(reader)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		lower := strings.ToLower(strings.TrimSpace(choice))
		if lower == "" || lower == "q" || lower == "0" || lower == "exit" {
			fmt.Fprintln(out, "[varena] Config saved.")
			return nil
		}
		if lower == "r" || lower == "reset" {
			mode := cfg["VARENA_DEFAULT_MODE"]
			if !isValidMode(mode) {
				mode = "mvp"
			}
			if err := os.WriteFile(envPath, []byte(DefaultEnvContent(mode)), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(out, "[varena] Reset .varena/.env to defaults.")
			continue
		}

		idx, err := strconv.Atoi(lower)
		if err != nil || idx < 1 || idx > len(studioConfigSchema) {
			fmt.Fprintf(out, "[varena] Invalid selection %q.\n", choice)
			continue
		}

		field := studioConfigSchema[idx-1]
		cur := cfg[field.Key]
		if cur == "" {
			cur = field.Default
		}

		var nextVal string
		switch field.Kind {
		case "bool":
			if strings.EqualFold(cur, "true") {
				nextVal = "false"
			} else {
				nextVal = "true"
			}
		case "enum", "model":
			fmt.Fprintf(out, "\n%s (current: %s)\n", field.Key, cur)
			for i, opt := range field.Options {
				fmt.Fprintf(out, "  %d) %s\n", i+1, opt)
			}
			if field.Kind == "model" {
				fmt.Fprintf(out, "Choose [1-%d] or type custom model ID: ", len(field.Options))
			} else {
				fmt.Fprintf(out, "Choose [1-%d] or type value: ", len(field.Options))
			}
			pick, err := readLine(reader)
			if err != nil {
				return err
			}
			if optIdx, err := strconv.Atoi(strings.TrimSpace(pick)); err == nil && optIdx >= 1 && optIdx <= len(field.Options) {
				nextVal = field.Options[optIdx-1]
			} else {
				nextVal = strings.TrimSpace(pick)
			}
		case "int":
			fmt.Fprintf(out, "\n%s (current: %s)\nEnter port number: ", field.Key, cur)
			val, err := readLine(reader)
			if err != nil {
				return err
			}
			nextVal = strings.TrimSpace(val)
		case "string", "secret":
			display := cur
			if field.Kind == "secret" {
				display = maskSecretValue(cur)
			}
			fmt.Fprintf(out, "\n%s (current: %s)\nEnter value: ", field.Key, display)
			val, err := readLine(reader)
			if err != nil {
				return err
			}
			nextVal = strings.TrimSpace(val)
		}

		if err := validateConfigValue(field.Key, nextVal); err != nil {
			fmt.Fprintf(out, "[varena] %v\n", err)
			continue
		}
		if err := saveEnvKey(envPath, field.Key, nextVal); err != nil {
			return err
		}
		fmt.Fprintf(out, "[varena] %s -> %s\n", field.Key, nextVal)
	}
}

func printConfigTable(out io.Writer, cfg map[string]string) {
	for i, f := range studioConfigSchema {
		val := cfg[f.Key]
		if val == "" {
			val = f.Default
		}
		if f.Kind == "secret" {
			val = maskSecretValue(val)
		}
		fmt.Fprintf(out, "  %2d) %-30s = %-10s (%s)\n", i+1, f.Key, val, f.Description)
	}
}

func maskSecretValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "(unset)"
	}
	if len(v) <= 4 {
		return "****"
	}
	return v[:4] + "****"
}

func validateConfigValue(key, val string) error {
	for _, f := range studioConfigSchema {
		if f.Key != key {
			continue
		}
		switch f.Kind {
		case "bool":
			if val != "true" && val != "false" {
				return fmt.Errorf("%s must be true or false (got %q)", key, val)
			}
		case "model":
			if strings.TrimSpace(val) == "" {
				return fmt.Errorf("%s cannot be empty", key)
			}
		case "enum":
			for _, opt := range f.Options {
				if val == opt {
					return nil
				}
			}
			return fmt.Errorf("%s must be one of %v (got %q)", key, f.Options, val)
		case "int":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("%s must be a valid port 1-65535 (got %q)", key, val)
			}
		case "string":
			if strings.TrimSpace(val) == "" {
				return fmt.Errorf("%s cannot be empty", key)
			}
		case "secret":
			// Secrets may be cleared or set to any value.
		}
		return nil
	}
	return nil
}

func saveEnvKey(envPath, key, val string) error {
	raw, err := os.ReadFile(envPath)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	replaced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(trimmed, "=")
		if ok && strings.TrimSpace(k) == key {
			lines[i] = fmt.Sprintf("%s=%s", key, val)
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, fmt.Sprintf("%s=%s", key, val))
	}
	return os.WriteFile(envPath, []byte(strings.Join(lines, "\n")), 0o644)
}

func readLine(r *bufio.Reader) (string, error) {
	s, err := r.ReadString('\n')
	return strings.TrimSpace(s), err
}

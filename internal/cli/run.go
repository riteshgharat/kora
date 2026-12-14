package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"kora/internal/decision"
	"kora/internal/orchestrator"
)

// RunCmd executes the active 4-stage Kora v2.0 SDLC orchestrator (`kora run "<prompt>" ...`).
func RunCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	harnessFlag := fs.String("harness", "pi", "Coding harness adapter (pi|antigravity|claude-code|codex|opencode|hermes|mock)")
	modeFlag := fs.String("mode", "mvp", "PROJECT_MODE (hackathon|mvp|bootstrap|prod)")
	fs.Usage = func() {
		fmt.Println(`Usage: kora run "<prompt>" [--harness pi|antigravity|claude-code|opencode|mock] [--mode hackathon|mvp|bootstrap|prod]`)
		fs.PrintDefaults()
	}
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			fs.Usage()
			return nil
		}
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if prompt == "" {
		fs.Usage()
		return fmt.Errorf("prompt is required")
	}
	if !isValidMode(*modeFlag) {
		return fmt.Errorf("invalid --mode %q (expected hackathon|mvp|bootstrap|prod)", *modeFlag)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	envCfg := LoadEnvConfig(cwd)
	decEng, err := decision.NewEngine(decision.FactoryConfig{
		Engine: envCfg["KORA_DECISION_ENGINE"],
		APIKey: envCfg["GEMINI_API_KEY"],
	})
	if err != nil {
		return err
	}

	res, err := orchestrator.Run(context.Background(), orchestrator.RunConfig{
		Prompt:         prompt,
		HarnessName:    *harnessFlag,
		Mode:           *modeFlag,
		RepoRoot:       cwd,
		DecisionEngine: decEng,
	})
	if err != nil {
		return err
	}
	fmt.Printf("[kora run] run_id=%s mode=%s harness=%s stage=%s traces=%d trace_file=%s\n",
		res.RunID, res.Mode, res.Harness, res.FinalStage, res.TracesCount, res.TracePath)
	return nil
}

package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"kora/internal/cli"
	"kora/internal/env"
	"kora/internal/server"
)

//go:embed web/*
var webAssets embed.FS

//go:embed all:.agents AGENTS.md CLAUDE.md Rules.md
var agentsAssets embed.FS

const version = "2.0.0-dev"

func main() {
	if cwd, err := os.Getwd(); err == nil {
		env.LoadStartupEnv(cwd)
	}

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "setup":
		err = cli.Setup(args, agentsAssets)
	case "init":
		err = cli.Init(args, agentsAssets)
	case "hydrate":
		err = cli.Hydrate()
	case "config":
		err = cli.Config(args)
	case "staff":
		err = cli.Staff()
	case "hr":
		err = cli.HRCmd(args)
	case "hire":
		err = cli.Hire(args)
	case "fire":
		err = cli.Fire(args)
	case "mode":
		err = cli.Mode(args)
	case "phase":
		err = cli.Phase(args)
	case "gate":
		err = cli.Gate(args)
	case "harness":
		err = cli.HarnessCmd(args)
	case "env":
		err = cli.EnvCmd(args)
	case "run":
		err = cli.RunCmd(args)
	case "logs":
		err = cli.LogsCmd(args)
	case "retro":
		err = cli.Retro(args)
	case "mcp":
		err = cli.MCP(args)
	case "tools":
		err = cli.ToolsCmd(args)
	case "scrub":
		err = cli.Scrub(args...)
	case "auto":
		err = cli.Auto(args)
	case "add":
		err = cli.Add(args)
	case "projects":
		err = cli.Projects()
	case "emit":
		err = cli.Emit(args)
	case "up":
		err = runUp(args)
	case "version", "-v", "--version":
		fmt.Printf("kora v%s (20-agent ultra-lightweight virtual agent office)\n", version)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "[kora error] %v\n", err)
		os.Exit(1)
	}
}

func runUp(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	envCfg := cli.LoadEnvConfig(cwd)
	defaultPort := 4173
	if p, err := strconv.Atoi(envCfg["KORA_DASHBOARD_PORT"]); err == nil && p > 0 {
		defaultPort = p
	}
	defaultNoOpen := strings.EqualFold(envCfg["KORA_OPEN_BROWSER"], "false")

	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	port := fs.Int("port", defaultPort, "Local HTTP/WebSocket port")
	noOpen := fs.Bool("no-open", defaultNoOpen, "Do not auto-open browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srv, err := server.New(cwd, webAssets)
	if err != nil {
		return err
	}
	return srv.Start(*port, !*noOpen)
}

func printUsage() {
	fmt.Println(`kora v2.0.0-dev — Ultra-Lightweight 20-Agent Virtual Office (< 15 MB RAM)

Usage:
  kora setup [--global|--local|--vault-only] [--role-only]       Customize global (~/.kora/profile.json), local workspace, or sync vault
  kora init [--mode hackathon|mvp|bootstrap|prod] [--shared]      Scaffold .kora/, docs/, local rules, .claude/, & link Core 7 + HR
  kora hydrate                                                    Recreate git-ignored .kora/ (incl. vdocs/, routing, tools, souls) from manifest
  kora config [--list] [--set KEY=VALUE]                          Interactive TUI editor for .kora/.env settings
  kora auto <on|off|status>                                       Toggle autonomous post-roundtable execution per PROJECT_MODE
  kora staff                                                      Inspect PRD/ARCH & propose specialist hires (HR)
  kora hr <staff|hire|fire|find|add> ...                          HR provisioning, skill search/install & custom onboarding (Disha)
  kora hire <agent|stack>                                         Link specialist & skills from ~/.kora/vault/
  kora fire <agent|skill>                                         Offboard specialist & unlink skills
  kora mode [roundtable|tinkering|evaluation|launch] [--force] [--no-retro]  Show or transition 4-Mode State Machine
  kora phase [1..7] [--force] [--no-retro]                        Show or atomically sync SDLC Phase 1..7 across state & vdocs
  kora gate [--engine gemini-decision-1|heuristic] "<command>"      Evaluate command safety via System 1 decision gate
  kora harness list                                               List detected local coding harnesses and protocol/auth status
  kora env <init|check|export [--shell ps|bash] [--raw]>          Manage root ~/.kora/.env API keys and shell exports
  kora run "<prompt>" [--harness pi|...] [--mode mvp]               Run active 4-stage Kora v2.0 orchestrator with live telemetry
  kora logs [--run <id|latest>] [--stage <name>] [--json]           Inspect step-by-step AG-UI/OTel run timeline
  kora retro [--auto] [--agent <id>] [--scar <rule>] [--delta N]  Run retrospective, log LESSONS.md, promote SOUL scars & update reputation
  kora mcp [--workspace <path>] [--port 4173]                     Start stdio JSON-RPC 2.0 MCP server (ask_user_question)
  kora tools <sync|doctor [--phase N]|disable> ...                Manage cross-harness MCPs & honest CLI health checks
  kora scrub [--fix-instructions] [--install-hook]                Scrub names in docs/*.md, block leaked rules/AUDIT.md & secrets
  kora add <path>                                                 Register a project workspace in ~/.kora/projects.json
  kora projects                                                   List registered workspaces
  kora emit --agent <name> [--from <a>] [--to <b>] [--kind <brief|handoff|escalation|veto|signoff|...>] --status <active|idle|blocked> --msg <text>
  kora up [--port 4173] [--no-open]                               Start Virtual Agent Office UI & WebSocket server`)
}

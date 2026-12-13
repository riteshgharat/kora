package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"varena/internal/cli"
	"varena/internal/server"
)

//go:embed web/*
var webAssets embed.FS

//go:embed all:.agents AGENTS.md CLAUDE.md Rules.md
var agentsAssets embed.FS

const version = "3.1.0"

func main() {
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
		fmt.Printf("varena v%s (20-agent ultra-lightweight virtual agent office)\n", version)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "[varena error] %v\n", err)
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
	if p, err := strconv.Atoi(envCfg["VARENA_DASHBOARD_PORT"]); err == nil && p > 0 {
		defaultPort = p
	}
	defaultNoOpen := strings.EqualFold(envCfg["VARENA_OPEN_BROWSER"], "false")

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
	fmt.Println(`varena v3.1 — Ultra-Lightweight 20-Agent Virtual Office (< 15 MB RAM)

Usage:
  varena setup [--global|--local|--vault-only] [--role-only]       Customize global (~/.varena/profile.json), local workspace, or sync vault
  varena init [--mode hackathon|mvp|bootstrap|prod] [--shared]      Scaffold .varena/, docs/, local rules, .claude/, & link Core 7 + HR
  varena hydrate                                                    Recreate git-ignored .varena/ (incl. vdocs/, routing, tools, souls) from manifest
  varena config [--list] [--set KEY=VALUE]                          Interactive TUI editor for .varena/.env settings
  varena auto <on|off|status>                                       Toggle autonomous post-roundtable execution per PROJECT_MODE
  varena staff                                                      Inspect PRD/ARCH & propose specialist hires (HR)
  varena hr <staff|hire|fire|find|add> ...                          HR provisioning, skill search/install & custom onboarding (Disha)
  varena hire <agent|stack>                                         Link specialist & skills from ~/.varena/vault/
  varena fire <agent|skill>                                         Offboard specialist & unlink skills
  varena mode [roundtable|tinkering|evaluation|launch] [--force] [--no-retro]  Show or transition 4-Mode State Machine
  varena phase [1..7] [--force] [--no-retro]                        Show or atomically sync SDLC Phase 1..7 across state & vdocs
  varena retro [--auto] [--agent <id>] [--scar <rule>] [--delta N]  Run retrospective, log LESSONS.md, promote SOUL scars & update reputation
  varena mcp [--workspace <path>] [--port 4173]                     Start stdio JSON-RPC 2.0 MCP server (ask_user_question)
  varena tools <sync|doctor [--phase N]|disable> ...                Manage cross-harness MCPs & honest CLI health checks
  varena scrub [--fix-instructions] [--install-hook]                Scrub names in docs/*.md, block leaked rules/AUDIT.md & secrets
  varena add <path>                                                 Register a project workspace in ~/.varena/projects.json
  varena projects                                                   List registered workspaces
  varena emit --agent <name> [--from <a>] [--to <b>] [--kind <brief|handoff|escalation|veto|signoff|...>] --status <active|idle|blocked> --msg <text>
  varena up [--port 4173] [--no-open]                               Start Virtual Agent Office UI & WebSocket server`)
}

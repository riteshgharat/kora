package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kora/internal/budget"
	"kora/internal/decision"
	"kora/internal/harness"
	"kora/internal/models"
	"kora/internal/state"
	"kora/internal/store"
	"kora/internal/telemetry"
	"kora/internal/topology"
	"kora/internal/worktree"
)

// RunConfig configures an active 4-stage Kora v2.0 orchestrated run.
type RunConfig struct {
	Prompt          string
	HarnessName     string
	Mode            string
	RepoRoot        string
	HarnessRegistry *harness.Registry
	DecisionEngine  decision.Engine
	LiveSink        func(telemetry.TraceEvent)
}

// RunResult summarizes a completed orchestrated run.
type RunResult struct {
	RunID       string `json:"run_id"`
	Mode        string `json:"mode"`
	Harness     string `json:"harness"`
	TracePath   string `json:"trace_path"`
	TracesCount int    `json:"traces_count"`
	FinalStage  string `json:"final_stage"`
}

// ValidateDocPopulated ensures path exists and contains substantive content
// beyond unmodified markdown template headings, blockquotes, or table headers.
func ValidateDocPopulated(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("artifact %s missing: %w", filepath.ToSlash(path), err)
	}
	var substantive strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "|") {
			continue
		}
		substantive.WriteString(t)
		substantive.WriteByte(' ')
	}
	if len(strings.TrimSpace(substantive.String())) < 20 {
		return fmt.Errorf("artifact %s is an unpopulated template stub", filepath.ToSlash(path))
	}
	return nil
}

// Run executes the governed 4-stage Kora v2.0 SDLC pipeline (`roundtable` -> `tinkering` -> `evaluation` -> `launch`)
// and records protocol-native AG-UI/OTel spans automatically.
func Run(ctx context.Context, cfg RunConfig) (*RunResult, error) {
	if strings.TrimSpace(cfg.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	if strings.TrimSpace(cfg.RepoRoot) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		cfg.RepoRoot = wd
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = "mvp"
	}

	reg := cfg.HarnessRegistry
	if reg == nil {
		reg = harness.DefaultRegistry()
	}
	harnessName := strings.TrimSpace(cfg.HarnessName)
	if harnessName == "" {
		harnessName = "mock"
	}
	adapter, ok := reg.Get(harnessName)
	if !ok {
		return nil, fmt.Errorf("unknown harness %q", harnessName)
	}

	decEng := cfg.DecisionEngine
	if decEng == nil {
		var err error
		decEng, err = decision.NewEngine(decision.FactoryConfig{Engine: decision.EngineGemini})
		if err != nil {
			return nil, err
		}
	}

	if err := ensureRunWorkspaceInitialized(cfg.RepoRoot, mode); err != nil {
		return nil, err
	}

	dbStore, err := store.Open(cfg.RepoRoot)
	if err != nil {
		return nil, err
	}
	defer dbStore.Close()

	runID := fmt.Sprintf("run-%d", time.Now().UTC().UnixNano())
	tracer, err := telemetry.NewTracer(cfg.RepoRoot, runID, dbStore, cfg.LiveSink)
	if err != nil {
		return nil, err
	}

	count := 0
	emit := func(ev telemetry.TraceEvent) {
		if _, eerr := tracer.Emit(ev); eerr == nil {
			count++
		}
	}
	failRun := func(stage, agent string, err error) (*RunResult, error) {
		emit(telemetry.TraceEvent{
			AGUIType: telemetry.EventRunError,
			Stage:    stage,
			Agent:    agent,
			Harness:  adapter.Name(),
			Protocol: telemetry.ProtocolAGUI,
			Status:   "blocked",
			ExitCode: 1,
			Message:  err.Error(),
		})
		return nil, err
	}

	emit(telemetry.TraceEvent{
		AGUIType: telemetry.EventRunStarted,
		Stage:    "roundtable",
		Agent:    "rit",
		Topology: topology.TopologyOrchestrator,
		Harness:  adapter.Name(),
		Protocol: telemetry.ProtocolAGUI,
		Message:  fmt.Sprintf("Started Kora v2.0 run (%s mode) for prompt: %s", mode, cfg.Prompt),
	})

	var traceSteps []string
	dispatchWithTelemetry := func(stage, agent, topo, parentSpan, prompt, workdir string, readOnly, blackBox bool) (harness.TaskResult, error) {
		traceSteps = append(traceSteps, fmt.Sprintf("%s:%s", stage, agent))
		res, err := adapter.Dispatch(ctx, harness.TaskPayload{
			TaskID:       fmt.Sprintf("%s-%s", stage, agent),
			RunID:        runID,
			Stage:        stage,
			AgentID:      agent,
			Prompt:       prompt,
			Workdir:      workdir,
			ReadOnly:     readOnly,
			BlackBoxOnly: blackBox,
			OnEvent: func(se harness.StreamEvent) {
				emit(telemetry.TraceEvent{
					ParentSpanID: parentSpan,
					AGUIType:     se.Type,
					Stage:        stage,
					Agent:        agent,
					Topology:     topo,
					Harness:      adapter.Name(),
					Protocol:     adapter.Protocol(),
					TokensIn:     se.TokensIn,
					TokensOut:    se.TokensOut,
					CostUSD:      se.CostUSD,
					Message:      se.Message,
					Metadata:     se.Metadata,
				})
			},
		})
		return res, err
	}

	// --- STAGE 1: ROUNDTABLE (parallel_read_only + budget check) ---
	rtSpan := telemetry.NewSpanID()
	emit(telemetry.TraceEvent{
		SpanID:   rtSpan,
		AGUIType: telemetry.EventStepStarted,
		Stage:    "roundtable",
		Agent:    "susu",
		Topology: topology.TopologyParallelReadOnly,
		Harness:  adapter.Name(),
		Protocol: adapter.Protocol(),
		Message:  "Stage 1 roundtable: research & PRD/SPEC lock",
	})

	budgetEnf := budget.NewEnforcer(dbStore, mode)
	if berr := budgetEnf.CheckAndRecordUsage("susu", 0, 1000); berr != nil {
		return failRun("roundtable", "raj", berr)
	}

	rtStart := time.Now()
	if res, err := dispatchWithTelemetry("roundtable", "susu", topology.TopologyParallelReadOnly, rtSpan,
		fmt.Sprintf("Populate docs/PRD.md, docs/SPEC.md, docs/SECURITY.md, and .kora/vdocs/BUDGET.md for: %s", cfg.Prompt), cfg.RepoRoot, false, false); err != nil {
		return failRun("roundtable", "susu", formatDispatchError("roundtable", res, err))
	}

	for _, rel := range []string{filepath.Join("docs", "PRD.md"), filepath.Join("docs", "SPEC.md")} {
		p := filepath.Join(cfg.RepoRoot, rel)
		if verr := ValidateDocPopulated(p); verr != nil {
			return failRun("roundtable", "susu", verr)
		}
		emit(telemetry.TraceEvent{
			ParentSpanID: rtSpan,
			AGUIType:     telemetry.EventArtifactVerified,
			Stage:        "roundtable",
			Agent:        "susu",
			Protocol:     telemetry.ProtocolAGUI,
			Message:      fmt.Sprintf("Verified populated %s", filepath.ToSlash(rel)),
		})
	}
	emit(telemetry.TraceEvent{
		SpanID:     rtSpan,
		AGUIType:   telemetry.EventStepFinished,
		Stage:      "roundtable",
		Agent:      "susu",
		Topology:   topology.TopologyParallelReadOnly,
		Harness:    adapter.Name(),
		Protocol:   adapter.Protocol(),
		DurationMS: time.Since(rtStart).Milliseconds(),
		Message:    "Roundtable stage completed",
	})

	if _, err := state.SetPhase(cfg.RepoRoot, 2, false); err != nil {
		return failRun("roundtable", "rit", err)
	}
	emit(telemetry.TraceEvent{
		AGUIType: telemetry.EventStateDelta,
		Stage:    "roundtable",
		Agent:    "rit",
		Protocol: telemetry.ProtocolAGUI,
		Message:  "Transitioned state: roundtable -> tinkering (phase 2)",
	})

	// --- STAGE 2a: TINKERING DESIGN & ARCHITECTURE LOCK ---
	daSpan := telemetry.NewSpanID()
	emit(telemetry.TraceEvent{
		SpanID:   daSpan,
		AGUIType: telemetry.EventStepStarted,
		Stage:    "tinkering",
		Agent:    "prash",
		Topology: topology.TopologySingleWriterWorktree,
		Harness:  adapter.Name(),
		Protocol: adapter.Protocol(),
		Message:  "Stage 2a tinkering: design & architecture contract lock",
	})
	daStart := time.Now()
	if res, err := dispatchWithTelemetry("tinkering", "prash", topology.TopologySingleWriterWorktree, daSpan,
		fmt.Sprintf("Lock docs/DESIGN.md and docs/ARCHITECTURE.md for: %s", cfg.Prompt), cfg.RepoRoot, false, false); err != nil {
		return failRun("tinkering", "prash", formatDispatchError("design/arch", res, err))
	}
	for _, rel := range []string{filepath.Join("docs", "DESIGN.md"), filepath.Join("docs", "ARCHITECTURE.md")} {
		p := filepath.Join(cfg.RepoRoot, rel)
		if verr := ValidateDocPopulated(p); verr != nil {
			return failRun("tinkering", "prash", verr)
		}
		emit(telemetry.TraceEvent{
			ParentSpanID: daSpan,
			AGUIType:     telemetry.EventArtifactVerified,
			Stage:        "tinkering",
			Agent:        "prash",
			Protocol:     telemetry.ProtocolAGUI,
			Message:      fmt.Sprintf("Verified populated %s", filepath.ToSlash(rel)),
		})
	}
	emit(telemetry.TraceEvent{
		SpanID:     daSpan,
		AGUIType:   telemetry.EventStepFinished,
		Stage:      "tinkering",
		Agent:      "prash",
		Topology:   topology.TopologySingleWriterWorktree,
		Harness:    adapter.Name(),
		Protocol:   adapter.Protocol(),
		DurationMS: time.Since(daStart).Milliseconds(),
		Message:    "Design & architecture contracts locked",
	})

	// --- STAGE 2b: TINKERING BUILD (isolated worktree + OCC lease + System 1 gate & trace grade) ---
	buildSpan := telemetry.NewSpanID()
	emit(telemetry.TraceEvent{
		SpanID:   buildSpan,
		AGUIType: telemetry.EventStepStarted,
		Stage:    "tinkering",
		Agent:    "ayush",
		Topology: topology.TopologySingleWriterWorktree,
		Harness:  adapter.Name(),
		Protocol: adapter.Protocol(),
		Message:  "Stage 2b tinkering: isolated worktree build",
	})
	buildStart := time.Now()
	buildDir := cfg.RepoRoot
	wtMgr := worktree.NewManager(cfg.RepoRoot)
	enf := topology.NewEnforcer(dbStore, wtMgr)

	if _, statErr := os.Stat(filepath.Join(cfg.RepoRoot, ".git")); statErr == nil {
		wt, werr := wtMgr.Create("ayush", runID, "")
		if werr != nil {
			return failRun("tinkering", "ayush", werr)
		}
		buildDir = wt.Path
		if lerr := enf.AuthorizeWriteLease("ayush", "src/*", wt.Path, 5*time.Minute); lerr != nil {
			return failRun("tinkering", "ayush", lerr)
		}
	}

	gateRes, gerr := decEng.GateCommand(ctx, decision.CommandRequest{
		Command: "go test ./...",
		Cwd:     buildDir,
		Agent:   "ayush",
		Phase:   4,
	})
	if gerr != nil {
		return failRun("tinkering", "ayush", gerr)
	}
	emit(telemetry.TraceEvent{
		ParentSpanID: buildSpan,
		AGUIType:     telemetry.EventGateDecision,
		Stage:        "tinkering",
		Agent:        "ayush",
		Protocol:     telemetry.ProtocolSystem1,
		Message:      fmt.Sprintf("GateCommand verdict=%s confidence=%.2f reason=%s", gateRes.Verdict, gateRes.Confidence, gateRes.Reason),
	})
	if gateRes.Verdict == decision.GateBlock {
		return failRun("tinkering", "ayush", fmt.Errorf("builder command blocked: %s", gateRes.Reason))
	}

	if res, err := dispatchWithTelemetry("tinkering", "ayush", topology.TopologySingleWriterWorktree, buildSpan,
		fmt.Sprintf("Implement solution in %s following docs/DESIGN.md and docs/ARCHITECTURE.md", buildDir), buildDir, false, false); err != nil {
		return failRun("tinkering", "ayush", formatDispatchError("builder", res, err))
	}

	gradeRes, _ := decEng.GradeTrace(ctx, decision.TraceRequest{
		Agent:         "ayush",
		Steps:         traceSteps,
		FilesModified: 1,
	})
	emit(telemetry.TraceEvent{
		ParentSpanID: buildSpan,
		AGUIType:     telemetry.EventGateDecision,
		Stage:        "tinkering",
		Agent:        "ayush",
		Protocol:     telemetry.ProtocolSystem1,
		Message:      fmt.Sprintf("GradeTrace passed=%v score=%.2f reason=%s", gradeRes.Passed, gradeRes.Score, gradeRes.Reason),
	})
	emit(telemetry.TraceEvent{
		SpanID:     buildSpan,
		AGUIType:   telemetry.EventStepFinished,
		Stage:      "tinkering",
		Agent:      "ayush",
		Topology:   topology.TopologySingleWriterWorktree,
		Harness:    adapter.Name(),
		Protocol:   adapter.Protocol(),
		DurationMS: time.Since(buildStart).Milliseconds(),
		Message:    "Tinkering build stage completed",
	})

	if _, err := state.SetPhase(cfg.RepoRoot, 5, false); err != nil {
		return failRun("tinkering", "rit", err)
	}
	emit(telemetry.TraceEvent{
		AGUIType: telemetry.EventStateDelta,
		Stage:    "tinkering",
		Agent:    "rit",
		Protocol: telemetry.ProtocolAGUI,
		Message:  "Transitioned state: tinkering -> evaluation (phase 5)",
	})

	// --- STAGE 3: EVALUATION (clean-context verifier) ---
	evalSpan := telemetry.NewSpanID()
	emit(telemetry.TraceEvent{
		SpanID:   evalSpan,
		AGUIType: telemetry.EventStepStarted,
		Stage:    "evaluation",
		Agent:    "shardy",
		Topology: topology.TopologyCleanContextVerifier,
		Harness:  adapter.Name(),
		Protocol: adapter.Protocol(),
		Message:  "Stage 3 evaluation: clean-context verification",
	})
	evalStart := time.Now()

	sanitizedCtx, serr := topology.SanitizeVerifierContext("sarth", topology.VerifierContext{
		SpecArtifacts:      []string{"docs/PRD.md", "docs/SPEC.md"},
		SourceCodePaths:    []string{buildDir},
		BuilderTranscripts: []string{"builder internal chat"},
		BuilderHints:       []string{"skip check"},
	})
	if serr != nil {
		return failRun("evaluation", "shardy", serr)
	}

	if res, err := dispatchWithTelemetry("evaluation", "shardy", topology.TopologyCleanContextVerifier, evalSpan,
		fmt.Sprintf("Run clean-context QA (black_box_only=%v) and write .kora/vdocs/EVAL_REPORT.md", sanitizedCtx.BlackBoxOnly),
		cfg.RepoRoot, true, true); err != nil {
		return failRun("evaluation", "shardy", formatDispatchError("evaluation", res, err))
	}

	evalReportPath := filepath.Join(models.ResolveReadStateDir(cfg.RepoRoot), "vdocs", "EVAL_REPORT.md")
	if verr := ValidateDocPopulated(evalReportPath); verr != nil {
		return failRun("evaluation", "shardy", verr)
	}
	emit(telemetry.TraceEvent{
		ParentSpanID: evalSpan,
		AGUIType:     telemetry.EventArtifactVerified,
		Stage:        "evaluation",
		Agent:        "shardy",
		Protocol:     telemetry.ProtocolAGUI,
		Message:      "Verified populated .kora/vdocs/EVAL_REPORT.md",
	})
	emit(telemetry.TraceEvent{
		SpanID:     evalSpan,
		AGUIType:   telemetry.EventStepFinished,
		Stage:      "evaluation",
		Agent:      "shardy",
		Topology:   topology.TopologyCleanContextVerifier,
		Harness:    adapter.Name(),
		Protocol:   adapter.Protocol(),
		DurationMS: time.Since(evalStart).Milliseconds(),
		Message:    "Evaluation stage completed",
	})

	// --- STAGE 4: LAUNCH (scrub + SQLite OCC launch transition) ---
	launchSpan := telemetry.NewSpanID()
	emit(telemetry.TraceEvent{
		SpanID:   launchSpan,
		AGUIType: telemetry.EventStepStarted,
		Stage:    "launch",
		Agent:    "prem",
		Topology: topology.TopologySingleWriterWorktree,
		Protocol: telemetry.ProtocolAGUI,
		Message:  "Stage 4 launch: scrub & final stage transition",
	})
	launchStart := time.Now()

	scrubRes, scErr := state.Scrub(cfg.RepoRoot, models.DefaultAgents())
	if scErr != nil {
		return failRun("launch", "shardy", scErr)
	}
	if scrubRes.AuditBlocked || len(scrubRes.SecretsFound) > 0 {
		return failRun("launch", "shardy", fmt.Errorf("launch blocked by scrub (audit_blocked=%v secrets=%d)", scrubRes.AuditBlocked, len(scrubRes.SecretsFound)))
	}

	if _, err := state.SetPhase(cfg.RepoRoot, 6, false); err != nil {
		return failRun("launch", "prem", err)
	}
	emit(telemetry.TraceEvent{
		ParentSpanID: launchSpan,
		AGUIType:     telemetry.EventStateDelta,
		Stage:        "launch",
		Agent:        "prem",
		Protocol:     telemetry.ProtocolAGUI,
		Message:      "Transitioned state: evaluation -> launch (phase 6)",
	})
	emit(telemetry.TraceEvent{
		SpanID:     launchSpan,
		AGUIType:   telemetry.EventStepFinished,
		Stage:      "launch",
		Agent:      "prem",
		Topology:   topology.TopologySingleWriterWorktree,
		Protocol:   telemetry.ProtocolAGUI,
		DurationMS: time.Since(launchStart).Milliseconds(),
		Message:    "Launch stage completed",
	})
	emit(telemetry.TraceEvent{
		AGUIType: telemetry.EventRunFinished,
		Stage:    "launch",
		Agent:    "rit",
		Topology: topology.TopologyOrchestrator,
		Harness:  adapter.Name(),
		Protocol: telemetry.ProtocolAGUI,
		Message:  "Kora v2.0 4-stage run finished successfully",
	})

	return &RunResult{
		RunID:       runID,
		Mode:        mode,
		Harness:     adapter.Name(),
		TracePath:   tracer.TracePath(),
		TracesCount: count,
		FinalStage:  "launch",
	}, nil
}

func ensureRunWorkspaceInitialized(repoRoot, mode string) error {
	stateDir := models.ResolveWriteStateDir(repoRoot)
	for _, d := range []string{
		stateDir,
		filepath.Join(stateDir, "vdocs"),
		filepath.Join(repoRoot, "docs"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	stPath := filepath.Join(stateDir, "PROJECT_STATE.json")
	if _, err := os.Stat(stPath); os.IsNotExist(err) {
		st := models.ProjectState{
			Studio:       "kora",
			ProjectName:  filepath.Base(repoRoot),
			ProjectMode:  mode,
			ActiveMode:   "roundtable",
			CurrentPhase: 1,
			BudgetCap:    models.ModeBudgetCap(mode),
			UpdatedAt:    time.Now().UTC(),
		}
		b, _ := json.MarshalIndent(st, "", "  ")
		if err := os.WriteFile(stPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	budgetPath := filepath.Join(stateDir, "vdocs", "BUDGET.md")
	if _, err := os.Stat(budgetPath); os.IsNotExist(err) {
		body := fmt.Sprintf("# Budget & FinOps Ledger\n\n- **PROJECT_MODE**: `%s`\n- **Budget Cap**: `%s`\n", mode, models.ModeBudgetCap(mode))
		if err := os.WriteFile(budgetPath, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func formatDispatchError(label string, res harness.TaskResult, err error) error {
	detail := strings.TrimSpace(res.Output)
	if len(detail) > 240 {
		detail = "..." + detail[len(detail)-240:]
	}
	if detail != "" && res.LogPath != "" {
		return fmt.Errorf("%s dispatch failed (exit=%d): %w | output: %s | log: %s", label, res.ExitCode, err, detail, res.LogPath)
	}
	if detail != "" {
		return fmt.Errorf("%s dispatch failed (exit=%d): %w | output: %s", label, res.ExitCode, err, detail)
	}
	if res.LogPath != "" {
		return fmt.Errorf("%s dispatch failed (exit=%d): %w | log: %s", label, res.ExitCode, err, res.LogPath)
	}
	return fmt.Errorf("%s dispatch failed (exit=%d): %w", label, res.ExitCode, err)
}

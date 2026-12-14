package harness

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"kora/internal/models"
	"kora/internal/telemetry"
)

type cliHarnessSpec struct {
	name       string
	protocol   string
	binaries   []string
	authEnv    []string
	configDirs []string
	argsFn     func(payload TaskPayload) []string
}

type cliAdapter struct {
	spec cliHarnessSpec
}

func (a *cliAdapter) Name() string     { return a.spec.name }
func (a *cliAdapter) Protocol() string { return a.spec.protocol }

func (a *cliAdapter) Detect() HarnessStatus {
	st := HarnessStatus{
		Name:     a.spec.name,
		Protocol: a.spec.protocol,
	}
	for _, bin := range a.spec.binaries {
		if p, err := exec.LookPath(bin); err == nil {
			st.Available = true
			st.Binary = p
			break
		}
	}
	authSource := ""
	for _, envKey := range a.spec.authEnv {
		if strings.TrimSpace(os.Getenv(envKey)) != "" {
			authSource = fmt.Sprintf("auth via %s", envKey)
			break
		}
	}
	if authSource == "" {
		if home, err := os.UserHomeDir(); err == nil {
			for _, rel := range a.spec.configDirs {
				if _, serr := os.Stat(filepath.Join(home, rel)); serr == nil {
					authSource = fmt.Sprintf("config dir ~/%s", filepath.ToSlash(rel))
					break
				}
			}
		}
	}
	if !st.Available {
		st.Authenticated = false
		if authSource != "" {
			st.Detail = fmt.Sprintf("binary not found (%s present)", authSource)
		} else {
			st.Detail = fmt.Sprintf("binary not found (%s)", strings.Join(a.spec.binaries, "|"))
		}
		return st
	}
	if authSource != "" {
		st.Authenticated = true
		st.Detail = authSource
	} else {
		st.Detail = "binary installed (auth unverified)"
	}
	return st
}

func resolveTeeLogPath(payload TaskPayload) string {
	if strings.TrimSpace(payload.LogPath) != "" {
		return payload.LogPath
	}
	if strings.TrimSpace(payload.RunID) == "" || strings.TrimSpace(payload.Workdir) == "" {
		return ""
	}
	stage := strings.TrimSpace(payload.Stage)
	if stage == "" {
		stage = "step"
	}
	agent := strings.TrimSpace(payload.AgentID)
	if agent == "" {
		agent = "agent"
	}
	return filepath.Join(models.ResolveWriteStateDir(payload.Workdir), "runs", payload.RunID, fmt.Sprintf("%s_%s.log", stage, agent))
}

func openTeeLog(logPath string) (*os.File, error) {
	if logPath == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

func parseStreamLine(scrubbed string) StreamEvent {
	trimmed := strings.TrimSpace(scrubbed)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		var frame map[string]any
		if json.Unmarshal([]byte(trimmed), &frame) == nil {
			ev := StreamEvent{
				Type:     telemetry.EventTextMessageContent,
				Metadata: frame,
			}
			if u, ok := frame["usage"].(map[string]any); ok {
				if v, ok := u["tokens_in"].(float64); ok {
					ev.TokensIn = int64(v)
				}
				if v, ok := u["tokens_out"].(float64); ok {
					ev.TokensOut = int64(v)
				}
				if v, ok := u["cost_usd"].(float64); ok {
					ev.CostUSD = v
				}
			}
			if v, ok := frame["tokens_in"].(float64); ok {
				ev.TokensIn = int64(v)
			}
			if v, ok := frame["tokens_out"].(float64); ok {
				ev.TokensOut = int64(v)
			}
			if v, ok := frame["cost_usd"].(float64); ok {
				ev.CostUSD = v
			}
			tStr, _ := frame["type"].(string)
			tUpper := strings.ToUpper(tStr)
			toolName, _ := frame["tool_name"].(string)
			if toolName == "" {
				toolName, _ = frame["tool"].(string)
			}
			if toolName == "" {
				toolName, _ = frame["method"].(string)
			}
			msg, _ := frame["message"].(string)
			if msg == "" {
				msg, _ = frame["content"].(string)
			}
			if msg == "" {
				msg, _ = frame["text"].(string)
			}
			switch {
			case strings.Contains(tUpper, "TOOL_CALL_START") || strings.Contains(tUpper, "TOOL_START") || strings.Contains(tUpper, "TOOL_EXECUTION_START") || (toolName != "" && strings.Contains(tUpper, "START")):
				ev.Type = telemetry.EventToolCallStart
				ev.ToolName = toolName
				ev.Message = msg
				if ev.Message == "" {
					ev.Message = "tool_call_start: " + toolName
				}
				return ev
			case strings.Contains(tUpper, "TOOL_CALL_END") || strings.Contains(tUpper, "TOOL_END") || strings.Contains(tUpper, "TOOL_EXECUTION_END") || (toolName != "" && strings.Contains(tUpper, "END")):
				ev.Type = telemetry.EventToolCallEnd
				ev.ToolName = toolName
				ev.Message = msg
				if ev.Message == "" {
					ev.Message = "tool_call_end: " + toolName
				}
				return ev
			case toolName != "":
				ev.Type = telemetry.EventToolCallStart
				ev.ToolName = toolName
				ev.Message = msg
				if ev.Message == "" {
					ev.Message = "tool: " + toolName
				}
				return ev
			case msg != "":
				ev.Type = telemetry.EventTextMessageContent
				ev.Message = msg
				return ev
			}
		}
	}
	return StreamEvent{
		Type:    telemetry.EventTextMessageContent,
		Message: scrubbed,
	}
}

func (a *cliAdapter) Dispatch(ctx context.Context, payload TaskPayload) (TaskResult, error) {
	start := time.Now()
	st := a.Detect()
	if !st.Available {
		return TaskResult{
			Harness:    a.spec.name,
			Success:    false,
			ExitCode:   127,
			DurationMS: time.Since(start).Milliseconds(),
			Error:      st.Detail,
		}, fmt.Errorf("harness %s not available: %s", a.spec.name, st.Detail)
	}
	var args []string
	if a.spec.argsFn != nil {
		args = a.spec.argsFn(payload)
	} else {
		args = []string{payload.Prompt}
	}
	cmd := exec.CommandContext(ctx, st.Binary, args...)
	if strings.TrimSpace(payload.Workdir) != "" {
		cmd.Dir = payload.Workdir
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return TaskResult{Harness: a.spec.name, ExitCode: 1, Error: err.Error()}, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return TaskResult{Harness: a.spec.name, ExitCode: 1, Error: err.Error()}, err
	}

	logPath := resolveTeeLogPath(payload)
	logFile, _ := openTeeLog(logPath)
	if logFile != nil {
		defer logFile.Close()
	}

	if err := cmd.Start(); err != nil {
		return TaskResult{
			Harness:    a.spec.name,
			ExitCode:   1,
			DurationMS: time.Since(start).Milliseconds(),
			LogPath:    logPath,
			Error:      err.Error(),
		}, err
	}

	var outMu sync.Mutex
	var outBuf strings.Builder
	consume := func(r io.Reader, streamName string) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			scrubbed := telemetry.ScrubSecrets(sc.Text())
			outMu.Lock()
			outBuf.WriteString(scrubbed)
			outBuf.WriteByte('\n')
			if logFile != nil {
				_, _ = fmt.Fprintf(logFile, "[%s] %s\n", streamName, scrubbed)
			}
			outMu.Unlock()

			if payload.OnEvent != nil && strings.TrimSpace(scrubbed) != "" {
				payload.OnEvent(parseStreamLine(scrubbed))
			}
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		consume(stdoutPipe, "stdout")
	}()
	go func() {
		defer wg.Done()
		consume(stderrPipe, "stderr")
	}()
	wg.Wait()

	waitErr := cmd.Wait()
	durMS := time.Since(start).Milliseconds()
	exitCode := 0
	errMsg := ""
	if waitErr != nil {
		errMsg = waitErr.Error()
		if ee, ok := waitErr.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			exitCode = 1
		}
	}
	return TaskResult{
		Harness:    a.spec.name,
		Success:    waitErr == nil,
		Output:     outBuf.String(),
		ExitCode:   exitCode,
		DurationMS: durMS,
		LogPath:    logPath,
		Error:      errMsg,
	}, waitErr
}

// MockAdapter is a deterministic in-memory HarnessAdapter for offline testing.
type MockAdapter struct {
	mu         sync.Mutex
	Dispatched []TaskPayload
	Handler    func(ctx context.Context, payload TaskPayload) (TaskResult, error)
}

func (m *MockAdapter) Name() string     { return "mock" }
func (m *MockAdapter) Protocol() string { return "mock" }

func (m *MockAdapter) Detect() HarnessStatus {
	return HarnessStatus{
		Name:          "mock",
		Protocol:      "mock",
		Binary:        "in-memory",
		Available:     true,
		Authenticated: true,
		Detail:        "deterministic test harness",
	}
}

func (m *MockAdapter) Dispatch(ctx context.Context, payload TaskPayload) (TaskResult, error) {
	start := time.Now()
	m.mu.Lock()
	m.Dispatched = append(m.Dispatched, payload)
	handler := m.Handler
	m.mu.Unlock()

	var res TaskResult
	var err error
	if handler != nil {
		res, err = handler(ctx, payload)
	} else {
		res = TaskResult{
			Harness:  "mock",
			Success:  true,
			Output:   fmt.Sprintf("mock executed %s for %s", payload.TaskID, payload.AgentID),
			ExitCode: 0,
		}
	}
	res.DurationMS = time.Since(start).Milliseconds()
	scrubbedOut := telemetry.ScrubSecrets(res.Output)
	res.Output = scrubbedOut

	logPath := resolveTeeLogPath(payload)
	if logFile, lerr := openTeeLog(logPath); lerr == nil && logFile != nil {
		for _, line := range strings.Split(strings.ReplaceAll(scrubbedOut, "\r\n", "\n"), "\n") {
			if strings.TrimSpace(line) != "" {
				_, _ = fmt.Fprintf(logFile, "[stdout] %s\n", line)
			}
		}
		_ = logFile.Close()
		res.LogPath = logPath
	}

	if payload.OnEvent != nil {
		for _, line := range strings.Split(strings.ReplaceAll(scrubbedOut, "\r\n", "\n"), "\n") {
			if strings.TrimSpace(line) != "" {
				payload.OnEvent(parseStreamLine(line))
			}
		}
	}
	return res, err
}

// Registry stores named HarnessAdapter implementations.
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]HarnessAdapter
}

// NewRegistry creates an empty harness registry.
func NewRegistry() *Registry {
	return &Registry{adapters: map[string]HarnessAdapter{}}
}

// DefaultRegistry returns a Registry populated with all 6 supported coding harnesses plus mock.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	specs := []cliHarnessSpec{
		{
			name:       "antigravity",
			protocol:   "acp",
			binaries:   []string{"agy", "antigravity"},
			authEnv:    []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
			configDirs: []string{".gemini"},
			argsFn: func(p TaskPayload) []string {
				return []string{"-p", p.Prompt, "--output-format", "stream-json"}
			},
		},
		{
			name:       "claude-code",
			protocol:   "acp",
			binaries:   []string{"claude"},
			authEnv:    []string{"ANTHROPIC_API_KEY"},
			configDirs: []string{".claude"},
			argsFn: func(p TaskPayload) []string {
				return []string{"-p", p.Prompt, "--output-format", "stream-json", "--verbose"}
			},
		},
		{
			name:       "codex",
			protocol:   "acp",
			binaries:   []string{"codex"},
			authEnv:    []string{"OPENAI_API_KEY"},
			configDirs: []string{".codex"},
			argsFn: func(p TaskPayload) []string {
				return []string{"exec", p.Prompt}
			},
		},
		{
			name:       "opencode",
			protocol:   "acp",
			binaries:   []string{"opencode"},
			authEnv:    []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY"},
			configDirs: []string{".opencode"},
			argsFn: func(p TaskPayload) []string {
				return []string{"run", p.Prompt}
			},
		},
		{
			name:       "hermes",
			protocol:   "cli-stdio",
			binaries:   []string{"hermes"},
			authEnv:    []string{"HERMES_API_KEY", "OPENAI_API_KEY"},
			configDirs: []string{".hermes"},
		},
		{
			name:       "pi",
			protocol:   "cli-stdio",
			binaries:   []string{"pi"},
			authEnv:    []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY"},
			configDirs: []string{".pi"},
			argsFn: func(p TaskPayload) []string {
				return []string{"-p", "--mode", "json", "--no-session", p.Prompt}
			},
		},
	}
	for _, sp := range specs {
		r.Register(&cliAdapter{spec: sp})
	}
	r.Register(&MockAdapter{})
	return r
}

// Register adds or replaces a HarnessAdapter in the registry.
func (r *Registry) Register(adapter HarnessAdapter) {
	if adapter == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[strings.ToLower(strings.TrimSpace(adapter.Name()))] = adapter
}

// Get retrieves a HarnessAdapter by name.
func (r *Registry) Get(name string) (HarnessAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[strings.ToLower(strings.TrimSpace(name))]
	return a, ok
}

// List returns sorted HarnessStatus entries for all registered adapters.
func (r *Registry) List() []HarnessStatus {
	r.mu.RLock()
	names := make([]string, 0, len(r.adapters))
	for name := range r.adapters {
		names = append(names, name)
	}
	r.mu.RUnlock()

	sort.Strings(names)
	out := make([]HarnessStatus, 0, len(names))
	for _, name := range names {
		if a, ok := r.Get(name); ok {
			out = append(out, a.Detect())
		}
	}
	return out
}

package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kora/internal/models"
)

const (
	protocolVersion = "2024-11-05"
	serverName      = "kora-mcp"
	serverVersion   = "2.0.0-dev"
	defaultPort     = 4173
)

// Config configures the kora MCP stdio server.
type Config struct {
	Workspace    string
	Port         int
	PollInterval time.Duration
	WaitTimeout  time.Duration
	HTTPClient   *http.Client
}

func (c Config) normalized() Config {
	if strings.TrimSpace(c.Workspace) == "" {
		if wd, err := os.Getwd(); err == nil {
			c.Workspace = wd
		} else {
			c.Workspace = "."
		}
	}
	if c.Port <= 0 {
		c.Port = resolvePortFromEnv(c.Workspace)
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 250 * time.Millisecond
	}
	if c.WaitTimeout <= 0 {
		c.WaitTimeout = 120 * time.Second
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 2 * time.Second}
	}
	return c
}

func resolvePortFromEnv(workspace string) int {
	raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(workspace), ".env"))
	if err != nil {
		return defaultPort
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "KORA_DASHBOARD_PORT" {
			continue
		}
		val := strings.Trim(strings.TrimSpace(v), `"'`)
		if p, err := strconv.Atoi(val); err == nil && p > 0 {
			return p
		}
	}
	return defaultPort
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// ServeStdio runs a newline-delimited JSON-RPC 2.0 MCP server over in/out.
// All diagnostic logging is written strictly to os.Stderr, never out.
func ServeStdio(ctx context.Context, cfg Config, in io.Reader, out io.Writer) error {
	cfg = cfg.normalized()
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}

	var writeMu sync.Mutex
	writeResp := func(resp rpcResponse) error {
		b, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = out.Write(append(b, '\n'))
		return err
	}

	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	lineCh := make(chan string)
	errCh := make(chan error, 1)
	go func() {
		defer close(lineCh)
		for scanner.Scan() {
			lineCh <- scanner.Text()
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-errCh:
			return err
		case line, ok := <-lineCh:
			if !ok {
				select {
				case err := <-errCh:
					return err
				default:
					return nil
				}
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			var req rpcRequest
			if err := json.Unmarshal([]byte(trimmed), &req); err != nil {
				fmt.Fprintf(os.Stderr, "[kora-mcp] invalid JSON-RPC frame: %v\n", err)
				_ = writeResp(rpcResponse{
					JSONRPC: "2.0",
					ID:      json.RawMessage("null"),
					Error:   &rpcError{Code: -32700, Message: "parse error"},
				})
				continue
			}

			isNotification := len(req.ID) == 0 || strings.TrimSpace(string(req.ID)) == "null"
			resp := handleRPC(ctx, cfg, req)
			if isNotification || strings.HasPrefix(req.Method, "notifications/") {
				continue
			}
			if err := writeResp(resp); err != nil {
				return err
			}
		}
	}
}

func handleRPC(ctx context.Context, cfg Config, req rpcRequest) rpcResponse {
	resp := rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
	}
	if len(resp.ID) == 0 {
		resp.ID = json.RawMessage("null")
	}

	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    serverName,
				"version": serverVersion,
			},
		}
	case "notifications/initialized":
		return resp
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{
			"tools": []map[string]any{askUserQuestionToolSchema()},
		}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: fmt.Sprintf("invalid params: %v", err)}
			return resp
		}
		if params.Name != "ask_user_question" {
			resp.Error = &rpcError{Code: -32601, Message: fmt.Sprintf("unknown tool %q", params.Name)}
			return resp
		}
		result, rpcErr := callAskUserQuestion(ctx, cfg, params.Arguments)
		if rpcErr != nil {
			resp.Error = rpcErr
			return resp
		}
		resp.Result = result
	default:
		resp.Error = &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
	return resp
}

func askUserQuestionToolSchema() map[string]any {
	return map[string]any{
		"name":        "ask_user_question",
		"description": "Ask the user an interactive multiple-choice question in the kora Virtual Agent Office dashboard, or automatically fall back to a formatted chat MCQ when the dashboard UI is offline or headless.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"question": map[string]any{
					"type":        "string",
					"description": "Clear question text to display to the user.",
				},
				"title": map[string]any{
					"type":        "string",
					"description": "Optional short heading for the decision card.",
				},
				"agent": map[string]any{
					"type":        "string",
					"description": "Name or role of the requesting agent (e.g., Susu, Isha, Rit).",
				},
				"context": map[string]any{
					"type":        "string",
					"description": "Brief rationale or context explaining the tradeoff.",
				},
				"options": map[string]any{
					"type":        "array",
					"description": "At least 2 selectable choices.",
					"minItems":    2,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id":          map[string]any{"type": "string"},
							"label":       map[string]any{"type": "string"},
							"description": map[string]any{"type": "string"},
							"recommended": map[string]any{"type": "boolean"},
						},
						"required": []string{"label"},
					},
				},
				"allow_other": map[string]any{
					"type":        "boolean",
					"description": "Allow custom free-text response (default true).",
					"default":     true,
				},
				"multi_select": map[string]any{
					"type":        "boolean",
					"description": "Allow selecting multiple options (default false).",
					"default":     false,
				},
				"wait_for_ui": map[string]any{
					"type":        "boolean",
					"description": "Wait for live dashboard answer if a UI client is connected (default true).",
					"default":     true,
				},
			},
			"required": []string{"question", "options"},
		},
	}
}

type askArgs struct {
	Question    string                  `json:"question"`
	Title       string                  `json:"title"`
	Agent       string                  `json:"agent"`
	Context     string                  `json:"context"`
	Options     []models.QuestionOption `json:"options"`
	AllowOther  *bool                   `json:"allow_other"`
	MultiSelect bool                    `json:"multi_select"`
	WaitForUI   *bool                   `json:"wait_for_ui"`
}

func callAskUserQuestion(ctx context.Context, cfg Config, rawArgs json.RawMessage) (map[string]any, *rpcError) {
	var args askArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("invalid ask_user_question arguments: %v", err)}
	}
	args.Question = strings.TrimSpace(args.Question)
	if args.Question == "" {
		return nil, &rpcError{Code: -32602, Message: "question must be non-empty"}
	}
	if len(args.Options) < 2 {
		return nil, &rpcError{Code: -32602, Message: "options must contain at least 2 items"}
	}

	opts := make([]models.QuestionOption, len(args.Options))
	for i, o := range args.Options {
		o.ID = strings.TrimSpace(o.ID)
		if o.ID == "" {
			o.ID = defaultOptionID(i)
		}
		o.Label = strings.TrimSpace(o.Label)
		if o.Label == "" {
			return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("option %s label must be non-empty", o.ID)}
		}
		o.Description = strings.TrimSpace(o.Description)
		opts[i] = o
	}

	allowOther := true
	if args.AllowOther != nil {
		allowOther = *args.AllowOther
	}
	waitForUI := true
	if args.WaitForUI != nil {
		waitForUI = *args.WaitForUI
	}

	q := models.QuestionRequest{
		ID:          fmt.Sprintf("q-%d", time.Now().UTC().UnixNano()),
		TS:          time.Now().UTC(),
		Title:       strings.TrimSpace(args.Title),
		Agent:       strings.TrimSpace(args.Agent),
		Question:    args.Question,
		Context:     strings.TrimSpace(args.Context),
		Options:     opts,
		AllowOther:  allowOther,
		MultiSelect: args.MultiSelect,
		Status:      "pending",
	}

	if err := appendQuestion(cfg.Workspace, q); err != nil {
		fmt.Fprintf(os.Stderr, "[kora-mcp] failed to append questions.jsonl: %v\n", err)
		return nil, &rpcError{Code: -32603, Message: fmt.Sprintf("persist question: %v", err)}
	}

	rendered := renderMCQText(q)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)

	wsClients, reachable := probeQuestionsEndpoint(ctx, cfg.HTTPClient, baseURL)
	if !waitForUI || !reachable || wsClients == 0 {
		reason := "dashboard unreachable"
		if !waitForUI {
			reason = "wait_for_ui=false"
		} else if reachable && wsClients == 0 {
			reason = "no active dashboard UI clients (ws_clients=0)"
		}
		emitToolBlockedEvent(cfg.Workspace, q, reason)
		return toolJSONResult(map[string]any{
			"status":       "pending_chat_fallback",
			"question_id":  q.ID,
			"rendered_mcq": rendered,
			"options":      q.Options,
		}), nil
	}

	if err := postQuestionSkipWrite(ctx, cfg.HTTPClient, baseURL, q); err != nil {
		fmt.Fprintf(os.Stderr, "[kora-mcp] POST /api/questions?skip_write=1 failed: %v\n", err)
		emitToolBlockedEvent(cfg.Workspace, q, fmt.Sprintf("dashboard post failed: %v", err))
		return toolJSONResult(map[string]any{
			"status":       "pending_chat_fallback",
			"question_id":  q.ID,
			"rendered_mcq": rendered,
			"options":      q.Options,
		}), nil
	}

	ans, ok := pollQuestionAnswer(ctx, cfg, baseURL, q.ID)
	if !ok {
		emitToolBlockedEvent(cfg.Workspace, q, "dashboard answer timed out or cancelled")
		return toolJSONResult(map[string]any{
			"status":       "pending_chat_fallback",
			"question_id":  q.ID,
			"rendered_mcq": rendered,
			"options":      q.Options,
		}), nil
	}

	var selectedIDs []string
	var customText, answeredBy string
	if ans.Answer != nil {
		selectedIDs = ans.Answer.SelectedIDs
		customText = ans.Answer.CustomText
		answeredBy = ans.Answer.AnsweredBy
	}
	return toolJSONResult(map[string]any{
		"status":       "answered",
		"question_id":  q.ID,
		"selected_ids": selectedIDs,
		"custom_text":  customText,
		"answered_by":  answeredBy,
	}), nil
}

func defaultOptionID(idx int) string {
	if idx < 26 {
		return string(rune('A' + idx))
	}
	return fmt.Sprintf("O%d", idx+1)
}

func renderMCQText(q models.QuestionRequest) string {
	var sb strings.Builder
	if q.Title != "" {
		sb.WriteString("### ")
		sb.WriteString(q.Title)
		sb.WriteString("\n")
	}
	if q.Agent != "" {
		sb.WriteString("**From:** ")
		sb.WriteString(q.Agent)
		sb.WriteString("\n")
	}
	if q.Context != "" {
		sb.WriteString(q.Context)
		sb.WriteString("\n\n")
	}
	sb.WriteString(q.Question)
	sb.WriteString("\n")
	for _, opt := range q.Options {
		sb.WriteString(fmt.Sprintf("- %s) %s", opt.ID, opt.Label))
		if opt.Recommended {
			sb.WriteString(" (Recommended)")
		}
		if opt.Description != "" {
			sb.WriteString(" — ")
			sb.WriteString(opt.Description)
		}
		sb.WriteString("\n")
	}
	if q.AllowOther {
		otherID := defaultOptionID(len(q.Options))
		sb.WriteString(fmt.Sprintf("- %s) Other: <type your own>\n", otherID))
	}
	return strings.TrimRight(sb.String(), "\n")
}

func probeQuestionsEndpoint(ctx context.Context, client *http.Client, baseURL string) (wsClients int, reachable bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/questions", nil)
	if err != nil {
		return 0, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, false
	}
	var payload struct {
		WSClients int `json:"ws_clients"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, true
	}
	return payload.WSClients, true
}

func postQuestionSkipWrite(ctx context.Context, client *http.Client, baseURL string, q models.QuestionRequest) error {
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/questions?skip_write=1", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	return nil
}

func pollQuestionAnswer(ctx context.Context, cfg Config, baseURL, questionID string) (models.QuestionRequest, bool) {
	deadline := time.NewTimer(cfg.WaitTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()

	targetURL := baseURL + "/api/questions?id=" + url.QueryEscape(questionID)
	check := func() (models.QuestionRequest, bool, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return models.QuestionRequest{}, false, false
		}
		resp, err := cfg.HTTPClient.Do(req)
		if err != nil {
			return models.QuestionRequest{}, false, false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return models.QuestionRequest{}, false, false
		}
		var q models.QuestionRequest
		if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
			return models.QuestionRequest{}, false, false
		}
		if q.Status == "answered" {
			return q, true, true
		}
		if q.Status == "cancelled" {
			return q, false, true
		}
		return q, false, false
	}

	if q, answered, done := check(); done {
		return q, answered
	}
	for {
		select {
		case <-ctx.Done():
			return models.QuestionRequest{}, false
		case <-deadline.C:
			return models.QuestionRequest{}, false
		case <-ticker.C:
			if q, answered, done := check(); done {
				return q, answered
			}
		}
	}
}

func appendQuestion(workspace string, q models.QuestionRequest) error {
	p := filepath.Join(models.ResolveWriteStateDir(workspace), "questions.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

func emitToolBlockedEvent(workspace string, q models.QuestionRequest, reason string) {
	agentName := q.Agent
	if agentName == "" {
		agentName = "Rit"
	}
	ev := models.Event{
		ID:       fmt.Sprintf("evt-%d", time.Now().UTC().UnixNano()),
		TS:       time.Now().UTC(),
		Agent:    agentName,
		Role:     agentName,
		Status:   "blocked",
		Kind:     "tool_blocked",
		Tool:     "ask_user_question",
		ToolType: "mcp",
		Msg:      fmt.Sprintf("ask_user_question (%s) fell back to chat MCQ: %s", q.ID, reason),
	}
	p := filepath.Join(models.ResolveWriteStateDir(workspace), "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "[kora-mcp] mkdir .kora failed: %v\n", err)
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[kora-mcp] open events.jsonl failed: %v\n", err)
		return
	}
	defer f.Close()
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
}

func toolJSONResult(v any) map[string]any {
	b, _ := json.Marshal(v)
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": string(b),
			},
		},
		"isError": false,
	}
}

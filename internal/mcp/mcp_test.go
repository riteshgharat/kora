package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"varena/internal/models"
)

type rpcFrame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func parseFrames(t *testing.T, raw string) []rpcFrame {
	t.Helper()
	var frames []rpcFrame
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var f rpcFrame
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("output line is not valid JSON-RPC: %q (%v)", line, err)
		}
		frames = append(frames, f)
	}
	return frames
}

func unwrapToolPayload(t *testing.T, result json.RawMessage) map[string]any {
	t.Helper()
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(result, &res); err != nil {
		t.Fatalf("unmarshal tool result: %v", err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("expected non-empty tool content")
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].Text), &payload); err != nil {
		t.Fatalf("unmarshal tool text JSON: %v (raw=%q)", err, res.Content[0].Text)
	}
	return payload
}

func TestServeStdioLifecycleAndOfflineFallback(t *testing.T) {
	ws := t.TempDir()
	// Pick an unreachable local port by opening and immediately closing a listener.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ask_user_question","arguments":{"title":"Scope Lock","agent":"Susu","context":"Choose auth strategy for MVP","question":"Which auth approach should we ship?","options":[{"label":"Email magic link","recommended":true,"description":"Zero password friction"},{"label":"OAuth2 Google only"}]}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = ServeStdio(ctx, Config{
		Workspace:    ws,
		Port:         deadPort,
		PollInterval: 20 * time.Millisecond,
		WaitTimeout:  500 * time.Millisecond,
	}, strings.NewReader(input), &out)
	if err != nil {
		t.Fatalf("ServeStdio returned error: %v", err)
	}

	frames := parseFrames(t, out.String())
	if len(frames) != 4 {
		t.Fatalf("expected 4 JSON-RPC responses (notification skipped), got %d:\n%s", len(frames), out.String())
	}

	// 1. initialize
	if frames[0].Error != nil {
		t.Fatalf("initialize error: %+v", frames[0].Error)
	}
	var initRes struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      map[string]any `json:"serverInfo"`
	}
	_ = json.Unmarshal(frames[0].Result, &initRes)
	if initRes.ProtocolVersion != "2024-11-05" {
		t.Errorf("unexpected protocolVersion %q", initRes.ProtocolVersion)
	}
	if initRes.ServerInfo["name"] != "varena-mcp" || initRes.ServerInfo["version"] != "3.1.0" {
		t.Errorf("unexpected serverInfo: %+v", initRes.ServerInfo)
	}

	// 2. ping
	if frames[1].Error != nil || string(frames[1].ID) != "2" {
		t.Fatalf("unexpected ping response: %+v", frames[1])
	}

	// 3. tools/list
	var listRes struct {
		Tools []struct {
			Name        string         `json:"name"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(frames[2].Result, &listRes)
	if len(listRes.Tools) != 1 || listRes.Tools[0].Name != "ask_user_question" {
		t.Fatalf("expected ask_user_question in tools/list, got %+v", listRes.Tools)
	}

	// 4. tools/call fallback
	if frames[3].Error != nil {
		t.Fatalf("tools/call error: %+v", frames[3].Error)
	}
	payload := unwrapToolPayload(t, frames[3].Result)
	if payload["status"] != "pending_chat_fallback" {
		t.Errorf("expected pending_chat_fallback, got %v", payload["status"])
	}
	qid, _ := payload["question_id"].(string)
	if qid == "" {
		t.Errorf("expected non-empty question_id")
	}
	rendered, _ := payload["rendered_mcq"].(string)
	if !strings.Contains(rendered, "A) Email magic link (Recommended)") || !strings.Contains(rendered, "C) Other:") {
		t.Errorf("unexpected rendered_mcq:\n%s", rendered)
	}

	// Verify questions.jsonl
	qRaw, err := os.ReadFile(filepath.Join(ws, ".varena", "questions.jsonl"))
	if err != nil {
		t.Fatalf("read questions.jsonl: %v", err)
	}
	var savedQ models.QuestionRequest
	if err := json.Unmarshal(bytes.TrimSpace(qRaw), &savedQ); err != nil {
		t.Fatalf("unmarshal questions.jsonl: %v", err)
	}
	if savedQ.ID != qid || savedQ.Status != "pending" || len(savedQ.Options) != 2 {
		t.Errorf("unexpected saved question: %+v", savedQ)
	}
	if savedQ.Options[0].ID != "A" || savedQ.Options[1].ID != "B" {
		t.Errorf("expected auto-assigned IDs A and B, got %+v", savedQ.Options)
	}

	// Verify events.jsonl has tool_blocked event
	evRaw, err := os.ReadFile(filepath.Join(ws, ".varena", "events.jsonl"))
	if err != nil {
		t.Fatalf("read events.jsonl: %v", err)
	}
	var savedEv models.Event
	if err := json.Unmarshal(bytes.TrimSpace(evRaw), &savedEv); err != nil {
		t.Fatalf("unmarshal events.jsonl: %v", err)
	}
	if savedEv.Status != "blocked" || savedEv.Kind != "tool_blocked" || savedEv.Tool != "ask_user_question" {
		t.Errorf("unexpected blocked event: %+v", savedEv)
	}
}

func TestServeStdioLiveDashboardAnswered(t *testing.T) {
	ws := t.TempDir()

	var mu sync.Mutex
	questions := map[string]models.QuestionRequest{}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/questions":
			id := r.URL.Query().Get("id")
			mu.Lock()
			defer mu.Unlock()
			if id != "" {
				q, ok := questions[id]
				if !ok {
					http.NotFound(w, r)
					return
				}
				_ = json.NewEncoder(w).Encode(q)
				return
			}
			var list []models.QuestionRequest
			for _, q := range questions {
				list = append(list, q)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ws_clients": 1,
				"questions":  list,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/questions":
			if r.URL.Query().Get("skip_write") != "1" {
				t.Errorf("expected skip_write=1 on POST /api/questions, got %q", r.URL.RawQuery)
			}
			var q models.QuestionRequest
			if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			questions[q.ID] = q
			mu.Unlock()

			// Simulate dashboard user answering asynchronously shortly after receiving question_asked.
			go func(id string) {
				time.Sleep(40 * time.Millisecond)
				mu.Lock()
				defer mu.Unlock()
				cur := questions[id]
				cur.Status = "answered"
				cur.Answer = &models.QuestionAnswer{
					SelectedIDs: []string{"B"},
					CustomText:  "Keep SQLite local",
					AnsweredBy:  "dashboard",
					AnsweredAt:  time.Now().UTC(),
				}
				questions[id] = cur
			}(q.ID)

			_ = json.NewEncoder(w).Encode(q)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	_, portStr, err := net.SplitHostPort(strings.TrimPrefix(ts.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	// Verify .varena/.env port resolution works when Port <= 0.
	if err := os.MkdirAll(filepath.Join(ws, ".varena"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".varena", ".env"), []byte("VARENA_DASHBOARD_PORT="+portStr+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if resolved := resolvePortFromEnv(ws); resolved != port {
		t.Fatalf("expected resolvePortFromEnv=%d, got %d", port, resolved)
	}

	reqLine := `{"jsonrpc":"2.0","id":"req-1","method":"tools/call","params":{"name":"ask_user_question","arguments":{"agent":"Prash","question":"Pick storage backend","options":[{"id":"A","label":"Postgres"},{"id":"B","label":"SQLite"}]}}}` + "\n"
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = ServeStdio(ctx, Config{
		Workspace:    ws,
		Port:         0, // resolved from .varena/.env
		PollInterval: 15 * time.Millisecond,
		WaitTimeout:  2 * time.Second,
	}, strings.NewReader(reqLine), &out)
	if err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	frames := parseFrames(t, out.String())
	if len(frames) != 1 || frames[0].Error != nil {
		t.Fatalf("unexpected frames: %+v (raw=%s)", frames, out.String())
	}
	payload := unwrapToolPayload(t, frames[0].Result)
	if payload["status"] != "answered" {
		t.Fatalf("expected status=answered, got %+v", payload)
	}
	if payload["answered_by"] != "dashboard" || payload["custom_text"] != "Keep SQLite local" {
		t.Errorf("unexpected answer payload: %+v", payload)
	}
	sel, ok := payload["selected_ids"].([]any)
	if !ok || len(sel) != 1 || sel[0] != "B" {
		t.Errorf("expected selected_ids=[B], got %+v", payload["selected_ids"])
	}
}

func TestServeStdioValidationErrors(t *testing.T) {
	ws := t.TempDir()
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"ask_user_question","arguments":{"question":"","options":[{"label":"A"},{"label":"B"}]}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"ask_user_question","arguments":{"question":"Valid?","options":[{"label":"Only one"}]}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := ServeStdio(ctx, Config{Workspace: ws, Port: 4173}, strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}
	frames := parseFrames(t, out.String())
	if len(frames) != 2 {
		t.Fatalf("expected 2 error responses, got %d", len(frames))
	}
	if frames[0].Error == nil || frames[0].Error.Code != -32602 {
		t.Errorf("expected -32602 for empty question, got %+v", frames[0].Error)
	}
	if frames[1].Error == nil || frames[1].Error.Code != -32602 {
		t.Errorf("expected -32602 for <2 options, got %+v", frames[1].Error)
	}
}

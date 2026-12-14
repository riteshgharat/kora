package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultRegistryAndMockAdapter(t *testing.T) {
	reg := DefaultRegistry()
	statuses := reg.List()
	expected := map[string]bool{
		"antigravity": false,
		"claude-code": false,
		"codex":       false,
		"hermes":      false,
		"mock":        false,
		"opencode":    false,
		"pi":          false,
	}
	for _, s := range statuses {
		if _, ok := expected[s.Name]; ok {
			expected[s.Name] = true
		}
	}
	for name, seen := range expected {
		if !seen {
			t.Errorf("expected harness %q in DefaultRegistry().List()", name)
		}
	}

	mockAdapter, ok := reg.Get("mock")
	if !ok {
		t.Fatalf("expected mock adapter in registry")
	}
	st := mockAdapter.Detect()
	if !st.Available || !st.Authenticated || st.Protocol != "mock" {
		t.Fatalf("unexpected mock status: %+v", st)
	}
	res, err := mockAdapter.Dispatch(context.Background(), TaskPayload{
		TaskID:  "t-1",
		AgentID: "ayush",
		Prompt:  "build component",
	})
	if err != nil || !res.Success {
		t.Fatalf("mock Dispatch failed: %+v err=%v", res, err)
	}
}

func TestDetectMissingBinaryNeverReportsAuthenticated(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir()) // ensure no binaries found
	t.Setenv("OPENAI_API_KEY", "test-openai-key")

	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}

	reg := DefaultRegistry()
	codexAdapter, ok := reg.Get("codex")
	if !ok {
		t.Fatalf("expected codex adapter")
	}
	st := codexAdapter.Detect()
	if st.Available {
		t.Fatalf("expected Available=false when PATH is empty, got %+v", st)
	}
	if st.Authenticated {
		t.Fatalf("expected Authenticated=false when binary is not found, got %+v", st)
	}
	if !strings.Contains(st.Detail, "binary not found") || !strings.Contains(st.Detail, "present") {
		t.Fatalf("expected detail to note binary not found with auth/config hint, got %q", st.Detail)
	}
}

func TestHarnessNonInteractiveArgsAndStreamParsing(t *testing.T) {
	reg := DefaultRegistry()

	piAdapter, ok := reg.Get("pi")
	if !ok {
		t.Fatalf("expected pi adapter")
	}
	piCLI := piAdapter.(*cliAdapter)
	piArgs := piCLI.spec.argsFn(TaskPayload{Prompt: "hello"})
	wantPi := []string{"-p", "--mode", "json", "--no-session", "hello"}
	if len(piArgs) != len(wantPi) {
		t.Fatalf("expected pi args %v, got %v", wantPi, piArgs)
	}
	for i := range wantPi {
		if piArgs[i] != wantPi[i] {
			t.Errorf("piArgs[%d] = %q, want %q", i, piArgs[i], wantPi[i])
		}
	}

	agyAdapter, ok := reg.Get("antigravity")
	if !ok {
		t.Fatalf("expected antigravity adapter")
	}
	agyArgs := agyAdapter.(*cliAdapter).spec.argsFn(TaskPayload{Prompt: "hello"})
	if len(agyArgs) < 4 || agyArgs[0] != "-p" || agyArgs[2] != "--output-format" {
		t.Fatalf("unexpected antigravity args: %v", agyArgs)
	}

	evStart := parseStreamLine(`{"type":"tool_execution_start","tool":"read_file","message":"reading"}`)
	if evStart.Type != "TOOL_CALL_START" || evStart.ToolName != "read_file" {
		t.Fatalf("unexpected tool_execution_start parse: %+v", evStart)
	}
	evEnd := parseStreamLine(`{"type":"tool_execution_end","tool":"read_file","message":"done"}`)
	if evEnd.Type != "TOOL_CALL_END" || evEnd.ToolName != "read_file" {
		t.Fatalf("unexpected tool_execution_end parse: %+v", evEnd)
	}
}

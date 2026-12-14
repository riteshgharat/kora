package telemetry

import (
	"os"
	"strings"
	"testing"

	"kora/internal/store"
)

func TestTracerSecretScrubbingAndDualPersistence(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "AIzaSuperSecretGeminiKey9999")
	repo := t.TempDir()
	dbStore, err := store.Open(repo)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	defer dbStore.Close()

	var sinkEvents []TraceEvent
	tr, err := NewTracer(repo, "run-test-1", dbStore, func(ev TraceEvent) {
		sinkEvents = append(sinkEvents, ev)
	})
	if err != nil {
		t.Fatalf("NewTracer failed: %v", err)
	}

	ev, err := tr.Emit(TraceEvent{
		AGUIType: EventTextMessageContent,
		Stage:    "tinkering",
		Agent:    "ayush",
		Protocol: ProtocolACP,
		Message:  "Authorization: Bearer top-secret-bearer-token GEMINI_API_KEY=AIzaSuperSecretGeminiKey9999 sk-abcdefghijklmnop1234",
		Metadata: map[string]any{
			"header": "Bearer another-secret-token",
		},
	})
	if err != nil {
		t.Fatalf("Emit failed: %v", err)
	}
	if ev.Seq == 0 {
		t.Fatalf("expected non-zero SQLite seq")
	}

	for _, leaked := range []string{"AIzaSuperSecretGeminiKey9999", "top-secret-bearer-token", "another-secret-token", "sk-abcdefghijklmnop1234"} {
		if strings.Contains(ev.Message, leaked) {
			t.Fatalf("Emit leaked secret %q in Message: %s", leaked, ev.Message)
		}
	}
	if len(sinkEvents) != 1 {
		t.Fatalf("expected 1 sink event, got %d", len(sinkEvents))
	}

	// Verify SQLite traces table.
	dbTraces, err := ListTracesByRun(dbStore, "run-test-1")
	if err != nil || len(dbTraces) != 1 {
		t.Fatalf("ListTracesByRun failed: len=%d err=%v", len(dbTraces), err)
	}

	// Verify trace.jsonl file.
	rawFile, err := os.ReadFile(tr.TracePath())
	if err != nil {
		t.Fatalf("read trace.jsonl failed: %v", err)
	}
	if strings.Contains(string(rawFile), "AIzaSuperSecretGeminiKey9999") {
		t.Fatalf("trace.jsonl leaked raw GEMINI_API_KEY")
	}

	latest, err := LatestRunID(repo, dbStore)
	if err != nil || latest != "run-test-1" {
		t.Fatalf("expected LatestRunID=run-test-1, got %q err=%v", latest, err)
	}
}

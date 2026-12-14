package models

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveStateDirFallbackWarning(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, LegacyStateDirName), 0o755); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	legacyWarnMu.Lock()
	origSink := legacyWarnSink
	legacyWarnSink = &buf
	legacyWarnMu.Unlock()
	t.Cleanup(func() {
		legacyWarnMu.Lock()
		legacyWarnSink = origSink
		legacyWarnMu.Unlock()
	})

	gotRead := ResolveReadStateDir(root)
	wantLegacy := filepath.Join(root, LegacyStateDirName)
	if gotRead != wantLegacy {
		t.Fatalf("expected legacy fallback %q, got %q", wantLegacy, gotRead)
	}
	if !strings.Contains(buf.String(), "[kora warning]") || !strings.Contains(buf.String(), ".varena/") {
		t.Fatalf("expected legacy .varena/ fallback warning, got %q", buf.String())
	}

	// Write path must always target .kora, never .varena.
	gotWrite := ResolveWriteStateDir(root)
	wantPrimary := filepath.Join(root, StateDirName)
	if gotWrite != wantPrimary {
		t.Fatalf("expected write dir %q, got %q", wantPrimary, gotWrite)
	}

	// Once .kora exists, ResolveReadStateDir returns .kora.
	if err := os.MkdirAll(wantPrimary, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ResolveReadStateDir(root); got != wantPrimary {
		t.Fatalf("expected primary dir %q once .kora exists, got %q", wantPrimary, got)
	}
}

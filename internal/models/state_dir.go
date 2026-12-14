package models

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	// StateDirName is the primary runtime state directory for kora.
	StateDirName = ".kora"
	// LegacyStateDirName is the deprecated varena runtime state directory.
	LegacyStateDirName = ".varena"
)

var (
	legacyWarnMu   sync.Mutex
	legacyWarned   = map[string]bool{}
	legacyWarnSink io.Writer = os.Stderr
)

// ResolveReadStateDir returns <root>/.kora if it exists, or falls back read-only
// to <root>/.varena if a legacy .varena/ directory exists (emitting a warning once per root).
// If neither exists, it returns <root>/.kora.
func ResolveReadStateDir(root string) string {
	primary := filepath.Join(root, StateDirName)
	if info, err := os.Stat(primary); err == nil && info.IsDir() {
		return primary
	}
	legacy := filepath.Join(root, LegacyStateDirName)
	if info, err := os.Stat(legacy); err == nil && info.IsDir() {
		warnLegacyStateDirOnce(root)
		return legacy
	}
	return primary
}

// ResolveWriteStateDir always returns <root>/.kora (never writes to legacy .varena/).
// If <root>/.kora does not exist yet and a legacy <root>/.varena directory exists,
// it emits a one-time warning.
func ResolveWriteStateDir(root string) string {
	primary := filepath.Join(root, StateDirName)
	if _, err := os.Stat(primary); os.IsNotExist(err) {
		legacy := filepath.Join(root, LegacyStateDirName)
		if info, err := os.Stat(legacy); err == nil && info.IsDir() {
			warnLegacyStateDirOnce(root)
		}
	}
	return primary
}

func warnLegacyStateDirOnce(root string) {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	legacyWarnMu.Lock()
	defer legacyWarnMu.Unlock()
	if legacyWarned[abs] {
		return
	}
	legacyWarned[abs] = true
	fmt.Fprintf(legacyWarnSink, "[kora warning] legacy .varena/ directory found in %s; using read-only fallback. Migrate to .kora/ or run `kora init`.\n", abs)
}

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigInteractiveToggleAndEnum(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// 1) Toggle #1 (KORA_AUTO_DASHBOARD: true -> false)
	// 2) Select #9 (KORA_CAVEMAN_MODE: full -> choose 4 = ultra)
	// 3) Quit with 'q'
	in := strings.NewReader("1\n9\n4\nq\n")
	var out bytes.Buffer
	if err := configWithIO([]string{}, in, &out); err != nil {
		t.Fatalf("interactive config failed: %v", err)
	}

	cfg := LoadEnvConfig(tmp)
	if cfg["KORA_AUTO_DASHBOARD"] != "false" {
		t.Errorf("expected KORA_AUTO_DASHBOARD=false, got %q", cfg["KORA_AUTO_DASHBOARD"])
	}
	if cfg["KORA_CAVEMAN_MODE"] != "ultra" {
		t.Errorf("expected KORA_CAVEMAN_MODE=ultra, got %q", cfg["KORA_CAVEMAN_MODE"])
	}
	if cfg["KORA_CAVEMAN_REVIEW_MODE"] != "lite" {
		t.Errorf("expected KORA_CAVEMAN_REVIEW_MODE=lite, got %q", cfg["KORA_CAVEMAN_REVIEW_MODE"])
	}
	if cfg["KORA_PONTAIL_QUALITY"] != "true" {
		t.Errorf("expected KORA_PONTAIL_QUALITY=true, got %q", cfg["KORA_PONTAIL_QUALITY"])
	}

	// Verify comments were preserved in .kora/.env
	raw, err := os.ReadFile(filepath.Join(tmp, ".kora", ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "# Default caveman level for chat") {
		t.Errorf("expected .kora/.env comments to be preserved")
	}
}

func TestConfigSetAndListFlags(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var out bytes.Buffer
	if err := configWithIO([]string{"--set", "KORA_CAVEMAN_MODE=ultra"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --set failed: %v", err)
	}

	out.Reset()
	if err := configWithIO([]string{"--list"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --list failed: %v", err)
	}
	if !strings.Contains(out.String(), "KORA_CAVEMAN_MODE") || !strings.Contains(out.String(), "ultra") {
		t.Errorf("expected KORA_CAVEMAN_MODE=ultra in list output, got:\n%s", out.String())
	}

	out.Reset()
	if err := configWithIO([]string{"--set", "KORA_HEAVY_MODEL=opus"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --set KORA_HEAVY_MODEL failed: %v", err)
	}
	if cfg := LoadEnvConfig(tmp); cfg["KORA_HEAVY_MODEL"] != "opus" {
		t.Errorf("expected KORA_HEAVY_MODEL=opus, got %q", cfg["KORA_HEAVY_MODEL"])
	}

	out.Reset()
	if err := configWithIO([]string{"--set", "KORA_UI_LIBRARY=base-ui"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --set KORA_UI_LIBRARY failed: %v", err)
	}
	if err := configWithIO([]string{"--set", "STITCH_API_KEY=AIzaSyExampleKey12345"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --set STITCH_API_KEY failed: %v", err)
	}
	out.Reset()
	if err := configWithIO([]string{"--list"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("config --list after secret failed: %v", err)
	}
	if strings.Contains(out.String(), "AIzaSyExampleKey12345") || !strings.Contains(out.String(), "AIza****") {
		t.Errorf("expected STITCH_API_KEY to be masked as AIza**** in --list output, got:\n%s", out.String())
	}
}

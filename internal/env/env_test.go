package env

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitParseAndNonOverwritePrecedence(t *testing.T) {
	home := t.TempDir()
	proj := t.TempDir()

	envPath, examplePath, created, err := Init(home)
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if !created {
		t.Fatalf("expected created=true on first Init")
	}
	if _, err := os.Stat(examplePath); err != nil {
		t.Fatalf("expected .env.example to exist: %v", err)
	}
	tplBytes, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tplBytes), "# [MANDATORY]") || !strings.Contains(string(tplBytes), "# [OPTIONAL]") {
		t.Fatalf("expected [MANDATORY] and [OPTIONAL] sections in template")
	}

	// Write root ~/.kora/.env with keys and verify second Init preserves it.
	rootContent := "GEMINI_API_KEY=\"root-gemini-12345\"\nSTITCH_API_KEY='root-stitch-99999'\n"
	if err := os.WriteFile(envPath, []byte(rootContent), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, created2, err := Init(home)
	if err != nil {
		t.Fatalf("second Init failed: %v", err)
	}
	if created2 {
		t.Fatalf("expected second Init not to overwrite existing .env")
	}

	// Project .kora/.env overrides root when OS env is unset.
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ".kora", ".env"), []byte("STITCH_API_KEY=proj-stitch-77777\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Pre-set OS GEMINI_API_KEY must NOT be overwritten by LoadStartupEnvFrom.
	t.Setenv("GEMINI_API_KEY", "os-gemini-override")
	t.Setenv("STITCH_API_KEY", "")

	LoadStartupEnvFrom(home, proj)

	if got := os.Getenv("GEMINI_API_KEY"); got != "os-gemini-override" {
		t.Fatalf("expected OS GEMINI_API_KEY preserved, got %q", got)
	}
	if got := os.Getenv("STITCH_API_KEY"); got != "proj-stitch-77777" {
		t.Fatalf("expected project STITCH_API_KEY loaded, got %q", got)
	}
}

func TestCheckAndExportMaskedVsRaw(t *testing.T) {
	home := t.TempDir()
	proj := t.TempDir()

	t.Setenv("GEMINI_API_KEY", "AIzaSecretGeminiKey1234")
	t.Setenv("STITCH_API_KEY", "")
	t.Setenv("HF_TOKEN", "hf_SecretToken5678")

	entries := Check(home, proj)
	table := FormatCheckTable(entries)
	if strings.Contains(table, "AIzaSecretGeminiKey1234") || strings.Contains(table, "hf_SecretToken5678") {
		t.Fatalf("Check output leaked raw secret:\n%s", table)
	}
	if !strings.Contains(table, "GEMINI_API_KEY") || !strings.Contains(table, "SET") || !strings.Contains(table, "MISSING") {
		t.Fatalf("unexpected Check table:\n%s", table)
	}

	// Masked PowerShell export
	psMasked, err := Export(home, proj, "ps", false)
	if err != nil {
		t.Fatalf("Export ps masked failed: %v", err)
	}
	if strings.Contains(psMasked, "AIzaSecretGeminiKey1234") || !strings.Contains(psMasked, `$env:GEMINI_API_KEY="AIza****"`) {
		t.Fatalf("expected masked PS export, got:\n%s", psMasked)
	}

	// Raw PowerShell export
	psRaw, err := Export(home, proj, "ps", true)
	if err != nil {
		t.Fatalf("Export ps raw failed: %v", err)
	}
	if !strings.Contains(psRaw, `$env:GEMINI_API_KEY="AIzaSecretGeminiKey1234"`) {
		t.Fatalf("expected raw PS export, got:\n%s", psRaw)
	}

	// Masked & Raw Bash export
	bashMasked, err := Export(home, proj, "bash", false)
	if err != nil {
		t.Fatalf("Export bash masked failed: %v", err)
	}
	if strings.Contains(bashMasked, "AIzaSecretGeminiKey1234") || !strings.Contains(bashMasked, `export GEMINI_API_KEY='AIza****'`) {
		t.Fatalf("expected masked bash export, got:\n%s", bashMasked)
	}

	bashRaw, err := Export(home, proj, "bash", true)
	if err != nil {
		t.Fatalf("Export bash raw failed: %v", err)
	}
	if !strings.Contains(bashRaw, `export GEMINI_API_KEY='AIzaSecretGeminiKey1234'`) {
		t.Fatalf("expected raw bash export, got:\n%s", bashRaw)
	}
}

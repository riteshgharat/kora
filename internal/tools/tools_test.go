package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kora/internal/models"
)

type mockProbe struct {
	bins map[string]string
	runs map[string]struct {
		out string
		err error
	}
}

func (m mockProbe) LookPath(cmd string) (string, error) {
	if p, ok := m.bins[cmd]; ok {
		return p, nil
	}
	return "", fmt.Errorf("%s not found", cmd)
}

func (m mockProbe) Run(cmd string, args ...string) (string, error) {
	key := cmd + " " + strings.Join(args, " ")
	if res, ok := m.runs[key]; ok {
		return res.out, res.err
	}
	return "", nil
}

func TestDoctorReturnsValidStatuses(t *testing.T) {
	proj := t.TempDir()
	entries, err := Doctor(proj)
	if err != nil {
		t.Fatalf("Doctor failed: %v", err)
	}
	if len(entries) < 10 {
		t.Fatalf("expected >= 10 CLI checks, got %d", len(entries))
	}
	for _, e := range entries {
		switch e.Status {
		case "OK (Native)", "UNCONFIGURED", "FALLBACK", "LOCKED_BY_MODE", "ON_DEMAND":
		default:
			t.Errorf("unexpected status %q for %s", e.Status, e.Name)
		}
		if strings.HasPrefix(e.Status, "OK (") && e.Status != "OK (Native)" {
			t.Errorf("must never return fallback inside OK status: got %q for %s", e.Status, e.Name)
		}
		if (e.Name == "huggingface-cli" || e.Name == "forge") && e.Status == "MISSING" {
			t.Errorf("expected on-demand CLI %s not to report MISSING when unhired, got %s", e.Name, e.Status)
		}
	}
}

func TestDoctorWithProbeStatusesAndSubDiagnostics(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	probe := mockProbe{
		bins: map[string]string{
			"git":    "/usr/bin/git",
			"node":   "/usr/bin/node",
			"optics": "/usr/bin/optics",
			"adb":    "/usr/bin/adb",
			"npx":    "/usr/bin/npx",
		},
		runs: map[string]struct {
			out string
			err error
		}{
			"optics doctor": {
				out: "Optics Doctor\n⚠️ playwright engine is not installed\n18 warnings found\n",
				err: nil,
			},
			"node -v": {
				out: "v20.11.0\n",
				err: nil,
			},
			"adb devices": {
				out: "List of devices attached\nemulator-5554\tunauthorized\n",
				err: nil,
			},
			"npx --no-install playwright --version": {
				out: "not installed",
				err: fmt.Errorf("exit status 1"),
			},
		},
	}

	entries, err := DoctorWithProbe(proj, 5, probe)
	if err != nil {
		t.Fatalf("DoctorWithProbe failed: %v", err)
	}

	byName := map[string]DoctorEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}

	if got := byName["git"]; got.Status != "OK (Native)" || got.Detail != "/usr/bin/git" {
		t.Errorf("expected git OK (Native), got %+v", got)
	}
	if got := byName["node"]; got.Status != "OK (Native)" || got.Detail != "node v20.11.0" {
		t.Errorf("expected node OK (Native) with version detail, got %+v", got)
	}
	if got := byName["optics"]; got.Status != "UNCONFIGURED" || !strings.Contains(got.InstallHint, "optics setup") {
		t.Errorf("expected optics UNCONFIGURED with setup hint, got %+v", got)
	}
	if got := byName["adb"]; got.Status != "UNCONFIGURED" || !strings.Contains(strings.ToLower(got.Detail), "unauthorized") {
		t.Errorf("expected adb UNCONFIGURED for unauthorized device, got %+v", got)
	}
	if got := byName["playwright"]; got.Status != "UNCONFIGURED" {
		t.Errorf("expected phase 5 missing playwright to be UNCONFIGURED, got %+v", got)
	}
	if got := byName["ffmpeg"]; got.Status != "FALLBACK" || got.Fallback == "" {
		t.Errorf("expected missing ffmpeg to be FALLBACK, got %+v", got)
	}
	if got := byName["forge"]; got.Status != "ON_DEMAND" {
		t.Errorf("expected unhired forge to be ON_DEMAND, got %+v", got)
	}

	// Verify optics becomes OK (Native) when optics doctor reports clean output
	probe.runs["optics doctor"] = struct {
		out string
		err error
	}{out: "All checks passed cleanly.\n", err: nil}
	cleanEntries, err := DoctorWithProbe(proj, 0, probe)
	if err != nil {
		t.Fatalf("DoctorWithProbe clean failed: %v", err)
	}
	for _, e := range cleanEntries {
		if e.Name == "optics" && e.Status != "OK (Native)" {
			t.Errorf("expected clean optics doctor to report OK (Native), got %+v", e)
		}
	}
}

func TestSyncInstalledToolsAndCLIPreservation(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	// Default agents: vicky, sarth, sumedh, deven, vish are NOT hired
	agents := models.DefaultAgents()
	ab, _ := json.MarshalIndent(agents, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "agents.config.json"), ab, 0o644)

	probe := mockProbe{
		bins: map[string]string{
			"optics": "/usr/local/bin/optics",
			"ffmpeg": "/usr/local/bin/ffmpeg",
			"gh":     "/usr/local/bin/gh",
		},
	}

	reg, err := SyncInstalledTools(proj, probe)
	if err != nil {
		t.Fatalf("SyncInstalledTools failed: %v", err)
	}
	enabledByName := map[string]bool{}
	for _, entry := range reg.Tools {
		enabledByName[entry.Name] = entry.Enabled
	}
	if !enabledByName["Optics CLI"] || !enabledByName["FFmpeg CLI"] {
		t.Errorf("expected SyncInstalledTools to enable installed Optics CLI and FFmpeg CLI, got %+v", enabledByName)
	}
	if !enabledByName["Kora Question MCP"] {
		t.Errorf("expected Kora Question MCP to be registered and enabled in DefaultRegistry")
	}

	// Now run SyncWithProbe: installed CLIs must stay enabled even though vicky/sarth/sumedh/deven are unhired!
	if _, err := SyncWithProbe(proj, "all", probe); err != nil {
		t.Fatalf("SyncWithProbe failed: %v", err)
	}
	after := loadOrDefaultRegistry(proj)
	afterByName := map[string]bool{}
	for _, entry := range after.Tools {
		afterByName[entry.Name] = entry.Enabled
	}
	if !afterByName["Optics CLI"] || !afterByName["FFmpeg CLI"] {
		t.Errorf("expected Sync not to disable installed CLI binaries, got optics=%v ffmpeg=%v", afterByName["Optics CLI"], afterByName["FFmpeg CLI"])
	}
	if afterByName["Foundry CLI"] {
		t.Errorf("expected uninstalled & unhired Foundry CLI to remain disabled")
	}
	if afterByName["PostHog / Mixpanel MCP"] {
		t.Errorf("expected PostHog / Mixpanel MCP to remain disabled in hackathon / unhired state")
	}
}

func TestSyncWritesKoraQuestionMCPWhenStitchDisabled(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	// Hire only rit (not isha/ayush/mohit/gurya), so Stitch MCP is disabled while Kora Question MCP is enabled
	agents := models.DefaultAgents()
	for i := range agents {
		agents[i].Hired = agents[i].ID == "rit"
	}
	ab, _ := json.MarshalIndent(agents, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "agents.config.json"), ab, 0o644)

	res, err := SyncWithProbe(proj, "all", mockProbe{})
	if err != nil {
		t.Fatalf("SyncWithProbe failed: %v", err)
	}

	hasKoraMCP := false
	for _, m := range res.EnabledMCPs {
		if m == "Kora Question MCP" {
			hasKoraMCP = true
		}
		if m == "Stitch MCP" {
			t.Fatalf("expected Stitch MCP to be disabled when isha/ayush/mohit/gurya are unhired")
		}
	}
	if !hasKoraMCP {
		t.Fatalf("expected Kora Question MCP to be enabled, got %v", res.EnabledMCPs)
	}
	if len(res.ConfigFiles) != 4 {
		t.Fatalf("expected 4 harness MCP config files even with Stitch disabled, got %v", res.ConfigFiles)
	}

	for _, rel := range []string{"antigravity.mcp.json", "claude.mcp.json", "cursor.mcp.json"} {
		raw, err := os.ReadFile(filepath.Join(proj, ".kora", "mcp", rel))
		if err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
		if !strings.Contains(string(raw), `"kora"`) || !strings.Contains(string(raw), `"--workspace"`) {
			t.Errorf("expected %s to define kora MCP server, got:\n%s", rel, string(raw))
		}
		if strings.Contains(string(raw), `"stitch"`) {
			t.Errorf("expected %s not to include stitch when Stitch MCP is disabled, got:\n%s", rel, string(raw))
		}
	}

	codexRaw, err := os.ReadFile(filepath.Join(proj, ".kora", "mcp", "codex.config.toml"))
	if err != nil {
		t.Fatalf("expected codex.config.toml to exist: %v", err)
	}
	if !strings.Contains(string(codexRaw), "[mcp_servers.kora]") || strings.Contains(string(codexRaw), "[mcp_servers.stitch]") {
		t.Errorf("expected codex.config.toml to contain only [mcp_servers.kora], got:\n%s", string(codexRaw))
	}
}

func TestSyncRespectsHiredAndProjectModeAndDisable(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon", ActiveMode: "roundtable"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	agents := models.DefaultAgents() // Only core 7 + Disha hired; Hritik (PostHog) not hired
	ab, _ := json.MarshalIndent(agents, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "agents.config.json"), ab, 0o644)

	_ = os.WriteFile(filepath.Join(proj, ".kora", ".env"), []byte("STITCH_API_KEY=test-stitch-env-key\n"), 0o644)

	res, err := Sync(proj, "all")
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	stitchFound := false
	for _, m := range res.EnabledMCPs {
		if m == "Stitch MCP" {
			stitchFound = true
		}
		if m == "Firecrawl MCP" || m == "PostHog / Mixpanel MCP" {
			t.Errorf("expected %s to be disabled in hackathon / unhired state", m)
		}
	}
	if !stitchFound {
		t.Errorf("expected Stitch MCP to be enabled in hackathon mode for Isha, got enabled=%v", res.EnabledMCPs)
	}
	if len(res.ConfigFiles) != 4 {
		t.Errorf("expected 4 harness Stitch MCP config files, got %v", res.ConfigFiles)
	}
	for _, rel := range []string{"antigravity.mcp.json", "claude.mcp.json", "cursor.mcp.json", "codex.config.toml"} {
		raw, err := os.ReadFile(filepath.Join(proj, ".kora", "mcp", rel))
		if err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
		if !strings.Contains(string(raw), stitchMCPURL) || !strings.Contains(string(raw), "test-stitch-env-key") {
			t.Errorf("expected %s to contain Stitch URL and STITCH_API_KEY from .env, got:\n%s", rel, string(raw))
		}
	}

	if err := Disable(proj, "Context7 MCP"); err != nil {
		t.Fatalf("Disable failed: %v", err)
	}
	reg := loadOrDefaultRegistry(proj)
	for _, entry := range reg.Tools {
		if entry.Name == "Context7 MCP" && entry.Enabled {
			t.Errorf("expected Context7 MCP to be disabled")
		}
	}
}

func TestSyncDryRunAllowlistedAndDoctorHealthFields(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "mvp"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	probe := mockProbe{
		bins: map[string]string{
			"uv": "/usr/local/bin/uv",
		},
	}

	res, err := SyncWithOptions(proj, "all", true, probe)
	if err != nil {
		t.Fatalf("SyncWithOptions(dryRun=true) failed: %v", err)
	}
	if !res.DryRun || len(res.PlannedInstalls) == 0 || len(res.Installed) != 0 {
		t.Fatalf("expected dry-run planned installs without executing, got %+v", res)
	}
	if len(res.DoctorSummary) == 0 {
		t.Fatalf("expected DoctorSummary populated after sync")
	}
	for _, d := range res.DoctorSummary {
		if d.Status == "FALLBACK" && (d.Installed || d.MissingReason == "") {
			t.Errorf("expected FALLBACK entry to report Installed=false and MissingReason, got %+v", d)
		}
	}
}

func TestDoctorOpticsZeroFailuresAndHFFallback(t *testing.T) {
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".kora"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := models.ProjectState{Studio: "kora", ProjectName: "demo", ProjectMode: "hackathon"}
	sb, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "PROJECT_STATE.json"), sb, 0o644)

	agents := models.DefaultAgents()
	for i := range agents {
		if agents[i].ID == "tejas" {
			agents[i].Hired = true
		}
	}
	ab, _ := json.MarshalIndent(agents, "", "  ")
	_ = os.WriteFile(filepath.Join(proj, ".kora", "agents.config.json"), ab, 0o644)

	probe := mockProbe{
		bins: map[string]string{
			"optics":          "/usr/bin/optics",
			"huggingface-cli": "/usr/bin/huggingface-cli",
		},
		runs: map[string]struct {
			out string
			err error
		}{
			"optics doctor": {
				out: "Core\n  ✅ playwright 1.66.0\nEngines\n  ⚠️ Appium not installed\nWeb\n  ✅ playwright browser Chromium download found\n5 ok, 18 warning(s), 0 failure(s)\n",
				err: fmt.Errorf("exit status 1"),
			},
		},
	}

	entries, err := DoctorWithProbe(proj, 0, probe)
	if err != nil {
		t.Fatalf("DoctorWithProbe failed: %v", err)
	}
	byName := map[string]DoctorEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	if got := byName["optics"]; got.Status != "OK (Native)" || !got.Installed {
		t.Errorf("expected optics OK (Native) when 0 failure(s) + Playwright/Chromium ready, got %+v", got)
	}
	if got := byName["hf"]; got.Status != "OK (Native)" || !got.Installed {
		t.Errorf("expected hf OK (Native) via huggingface-cli fallback for hired tejas, got %+v", got)
	}
}

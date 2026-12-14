package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"kora/internal/store"
	"kora/internal/telemetry"
)

// LogsCmd prints step-by-step AG-UI/OTel trace timelines (`kora logs [--run <id|latest>] [--stage <name>] [--json]`).
func LogsCmd(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	runFlag := fs.String("run", "latest", "Run ID or 'latest'")
	stageFlag := fs.String("stage", "", "Filter by SDLC stage (roundtable|tinkering|evaluation|launch)")
	jsonFlag := fs.Bool("json", false, "Output raw AG-UI JSONL lines")
	fs.Usage = func() {
		fmt.Println(`Usage: kora logs [--run <id|latest>] [--stage <name>] [--json]`)
		fs.PrintDefaults()
	}
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			fs.Usage()
			return nil
		}
	}
	if err := fs.Parse(normalizeBoolFlagArgs(args)); err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	dbStore, serr := store.Open(cwd)
	if serr == nil {
		defer dbStore.Close()
	}

	runID := strings.TrimSpace(*runFlag)
	if runID == "" || strings.EqualFold(runID, "latest") {
		resolved, lerr := telemetry.LatestRunID(cwd, dbStore)
		if lerr != nil {
			return lerr
		}
		runID = resolved
	}

	var traces []telemetry.TraceEvent
	if dbStore != nil {
		traces, _ = telemetry.ListTracesByRun(dbStore, runID)
	}
	if len(traces) == 0 {
		fileTraces, ferr := telemetry.ListTracesFromFile(cwd, runID)
		if ferr != nil {
			return fmt.Errorf("no traces found for run %q: %w", runID, ferr)
		}
		traces = fileTraces
	}

	stageFilter := strings.ToLower(strings.TrimSpace(*stageFlag))
	if !*jsonFlag {
		fmt.Printf("RUN: %s\n", runID)
		fmt.Println("TIMESTAMP            STAGE       AGENT    AG-UI EVENT            PROTOCOL    DURATION_MS  SUMMARY")
	}
	for _, ev := range traces {
		if stageFilter != "" && strings.ToLower(ev.Stage) != stageFilter {
			continue
		}
		if *jsonFlag {
			b, _ := json.Marshal(ev)
			fmt.Println(string(b))
			continue
		}
		ts := ev.Timestamp.UTC().Format(time.RFC3339)
		if len(ts) > 20 {
			ts = ts[:20]
		}
		fmt.Printf("%-20s %-11s %-8s %-22s %-11s %-12d %s\n",
			ts,
			nonEmptyDash(ev.Stage),
			nonEmptyDash(ev.Agent),
			ev.AGUIType,
			nonEmptyDash(ev.Protocol),
			ev.DurationMS,
			ev.Message,
		)
	}
	return nil
}

func nonEmptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

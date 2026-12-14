package store

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kora/internal/models"
)

func TestOpenPragmasAndOCCConcurrency(t *testing.T) {
	ws := t.TempDir()
	st, err := Open(ws)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	var journalMode string
	if err := st.db.QueryRow(`PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("expected journal_mode=wal, got %q", journalMode)
	}

	var fk int
	if err := st.db.QueryRow(`PRAGMA foreign_keys;`).Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Errorf("expected foreign_keys=1, got %d", fk)
	}

	// Initial insert with expectedVersion=0 -> version 1.
	initState := models.ProjectState{
		Studio:       "kora",
		ProjectName:  "demo",
		ProjectMode:  "mvp",
		ActiveMode:   "roundtable",
		CurrentPhase: 1,
	}
	ver, err := st.UpdateProjectStateOCC(0, initState)
	if err != nil {
		t.Fatalf("initial UpdateProjectStateOCC(0) failed: %v", err)
	}
	if ver != 1 {
		t.Fatalf("expected version=1, got %d", ver)
	}

	// Race 10 goroutines all trying to update from version 1.
	const workers = 10
	var successes int64
	var conflicts int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			next := initState
			next.CurrentPhase = idx + 2
			_, uerr := st.UpdateProjectStateOCC(1, next)
			if uerr == nil {
				atomic.AddInt64(&successes, 1)
			} else if errors.Is(uerr, ErrVersionConflict) {
				atomic.AddInt64(&conflicts, 1)
			} else {
				t.Errorf("worker %d unexpected error: %v", idx, uerr)
			}
		}(i)
	}
	wg.Wait()

	if successes != 1 || conflicts != workers-1 {
		t.Fatalf("expected 1 success and %d ErrVersionConflict, got successes=%d conflicts=%d", workers-1, successes, conflicts)
	}

	got, curVer, err := st.GetProjectState()
	if err != nil {
		t.Fatalf("GetProjectState failed: %v", err)
	}
	if curVer != 2 {
		t.Fatalf("expected version=2 after 1 winning update, got %d", curVer)
	}
	if got.CurrentPhase < 2 {
		t.Fatalf("expected updated CurrentPhase >= 2, got %d", got.CurrentPhase)
	}
}

func TestLeaseExclusionRenewReleaseAndReap(t *testing.T) {
	ws := t.TempDir()
	st, err := Open(ws)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	// Agent A acquires lease.
	if err := st.AcquireLease("file:internal/server/server.go", "ayush", "maker_lab", 5*time.Second); err != nil {
		t.Fatalf("AcquireLease(ayush) failed: %v", err)
	}

	// Agent B is excluded while lease is active.
	if err := st.AcquireLease("file:internal/server/server.go", "chetas", "maker_lab", 5*time.Second); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld for chetas, got %v", err)
	}

	// Agent B cannot renew or release A's lease.
	if err := st.RenewLease("file:internal/server/server.go", "chetas", 5*time.Second); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld on RenewLease(chetas), got %v", err)
	}
	if err := st.ReleaseLease("file:internal/server/server.go", "chetas"); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld on ReleaseLease(chetas), got %v", err)
	}

	// Agent A can renew and release.
	if err := st.RenewLease("file:internal/server/server.go", "ayush", 10*time.Second); err != nil {
		t.Fatalf("RenewLease(ayush) failed: %v", err)
	}
	if err := st.ReleaseLease("file:internal/server/server.go", "ayush"); err != nil {
		t.Fatalf("ReleaseLease(ayush) failed: %v", err)
	}

	// Now Agent B can acquire.
	if err := st.AcquireLease("file:internal/server/server.go", "chetas", "maker_lab", 20*time.Millisecond); err != nil {
		t.Fatalf("AcquireLease(chetas) after release failed: %v", err)
	}

	// ReapExpiredLeases at future timestamp removes expired lease.
	reaped, err := st.ReapExpiredLeases(time.Now().UTC().Add(1 * time.Hour))
	if err != nil {
		t.Fatalf("ReapExpiredLeases failed: %v", err)
	}
	if reaped != 1 {
		t.Fatalf("expected 1 reaped lease, got %d", reaped)
	}

	// After reaping, RenewLease returns ErrLeaseNotFound and another agent can acquire.
	if err := st.RenewLease("file:internal/server/server.go", "chetas", 5*time.Second); !errors.Is(err, ErrLeaseNotFound) {
		t.Fatalf("expected ErrLeaseNotFound after reap, got %v", err)
	}
	if err := st.AcquireLease("file:internal/server/server.go", "prash", "war_room", 5*time.Second); err != nil {
		t.Fatalf("AcquireLease(prash) after reap failed: %v", err)
	}
}

func TestEventOrderingAndListEventsSince(t *testing.T) {
	ws := t.TempDir()
	st, err := Open(ws)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	var seqs []int64
	for i := 1; i <= 5; i++ {
		seq, err := st.AppendEvent(models.Event{
			ID:     fmt.Sprintf("evt-%d", i),
			Agent:  "Rit",
			Role:   "CEO & Orchestrator",
			Status: "active",
			Kind:   "brief",
			Msg:    fmt.Sprintf("msg-%d", i),
		})
		if err != nil {
			t.Fatalf("AppendEvent %d failed: %v", i, err)
		}
		seqs = append(seqs, seq)
	}
	for i := 1; i < len(seqs); i++ {
		if seqs[i] <= seqs[i-1] {
			t.Fatalf("expected strictly increasing seqs, got %v", seqs)
		}
	}

	got, err := st.ListEventsSince(seqs[1], 2)
	if err != nil {
		t.Fatalf("ListEventsSince failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 events, got %d", len(got))
	}
	if got[0].Msg != "msg-3" || got[1].Msg != "msg-4" {
		t.Fatalf("unexpected event order: %+v", got)
	}
}

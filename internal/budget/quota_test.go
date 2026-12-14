package budget

import (
	"errors"
	"testing"

	"kora/internal/store"
)

func TestHackathonZeroSpendVetoAndGatewayURL(t *testing.T) {
	t.Setenv("KORA_GATEWAY_URL", "http://127.0.0.1:4000")
	ws := t.TempDir()
	st, err := store.Open(ws)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	defer st.Close()

	enf := NewEnforcer(st, "hackathon")
	if enf.Quota().GatewayURL != "http://127.0.0.1:4000" {
		t.Fatalf("expected KORA_GATEWAY_URL propagated, got %q", enf.Quota().GatewayURL)
	}

	// Free-tier usage within token cap succeeds.
	if err := enf.CheckAndRecordUsage("harsh", 0.0, 10000); err != nil {
		t.Fatalf("expected $0 usage to succeed in hackathon mode, got: %v", err)
	}

	// Any paid spend (> $0) triggers Raj's ErrBudgetVeto.
	if err := enf.CheckAndRecordUsage("tejas", 0.05, 1000); !errors.Is(err, ErrBudgetVeto) {
		t.Fatalf("expected ErrBudgetVeto for paid spend in hackathon mode, got: %v", err)
	}

	// Token cap exceeded triggers ErrBudgetVeto.
	if err := enf.CheckAndRecordUsage("ayush", 0.0, 500000); !errors.Is(err, ErrBudgetVeto) {
		t.Fatalf("expected ErrBudgetVeto when token cap exceeded, got: %v", err)
	}

	cost, tokens, err := enf.Totals()
	if err != nil {
		t.Fatal(err)
	}
	if cost != 0.0 || tokens != 10000 {
		t.Fatalf("expected rejected usage not recorded (cost=0, tokens=10000), got cost=%.2f tokens=%d", cost, tokens)
	}
}

func TestMVPTierCumulativeCeiling(t *testing.T) {
	ws := t.TempDir()
	st, err := store.Open(ws)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	defer st.Close()

	enf := NewEnforcer(st, "mvp")
	if err := enf.CheckAndRecordUsage("ayush", 12.50, 100000); err != nil {
		t.Fatalf("expected $12.50 to pass in mvp ($20 cap): %v", err)
	}
	if err := enf.CheckAndRecordUsage("chetas", 8.00, 100000); !errors.Is(err, ErrBudgetVeto) {
		t.Fatalf("expected ErrBudgetVeto at $20.50 in mvp mode, got: %v", err)
	}
}

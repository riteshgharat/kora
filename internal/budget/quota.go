package budget

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"kora/internal/store"
)

// ErrBudgetVeto is returned when Raj's FinOps ceiling is exceeded for the active PROJECT_MODE.
var ErrBudgetVeto = errors.New("budget cap exceeded (Raj FinOps veto)")

// TierQuota defines the hard spend and token limits for a PROJECT_MODE tier.
type TierQuota struct {
	Mode          string  `json:"mode"`
	MaxMonthlyUSD float64 `json:"max_monthly_usd"`
	MaxTokens     int64   `json:"max_tokens"`
	GatewayURL    string  `json:"gateway_url,omitempty"`
}

// QuotaForMode returns the canonical FinOps ceiling for hackathon|mvp|bootstrap|prod.
func QuotaForMode(mode string) TierQuota {
	m := strings.ToLower(strings.TrimSpace(mode))
	gw := strings.TrimSpace(os.Getenv("KORA_GATEWAY_URL"))
	switch m {
	case "hackathon":
		return TierQuota{Mode: "hackathon", MaxMonthlyUSD: 0.0, MaxTokens: 500_000, GatewayURL: gw}
	case "mvp":
		return TierQuota{Mode: "mvp", MaxMonthlyUSD: 20.0, MaxTokens: 5_000_000, GatewayURL: gw}
	case "bootstrap":
		return TierQuota{Mode: "bootstrap", MaxMonthlyUSD: 200.0, MaxTokens: 50_000_000, GatewayURL: gw}
	case "prod":
		return TierQuota{Mode: "prod", MaxMonthlyUSD: 2000.0, MaxTokens: 500_000_000, GatewayURL: gw}
	default:
		return TierQuota{Mode: "mvp", MaxMonthlyUSD: 20.0, MaxTokens: 5_000_000, GatewayURL: gw}
	}
}

// Enforcer enforces PROJECT_MODE spend and token ceilings backed by SQLite.
type Enforcer struct {
	store *store.Store
	quota TierQuota
}

// NewEnforcer creates a FinOps Enforcer for the given SQLite store and PROJECT_MODE.
func NewEnforcer(st *store.Store, mode string) *Enforcer {
	return &Enforcer{
		store: st,
		quota: QuotaForMode(mode),
	}
}

// Quota returns the active TierQuota.
func (e *Enforcer) Quota() TierQuota {
	return e.quota
}

// CheckAndRecordUsage atomically checks whether recording costUSD and tokens
// would exceed the active PROJECT_MODE ceiling. Returns ErrBudgetVeto if exceeded.
func (e *Enforcer) CheckAndRecordUsage(agentID string, costUSD float64, tokens int64) error {
	if e.store == nil {
		return fmt.Errorf("SQLite store is required for budget enforcement")
	}
	if costUSD < 0 || tokens < 0 {
		return fmt.Errorf("costUSD and tokens must be non-negative")
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return fmt.Errorf("agentID is required")
	}

	_, _, exceeded, err := e.store.RecordBudgetUsageWithinCap(
		agentID, costUSD, tokens, e.quota.MaxMonthlyUSD, e.quota.MaxTokens,
	)
	if err != nil {
		return err
	}
	if exceeded {
		return fmt.Errorf("%w: mode=%s max_usd=%.2f max_tokens=%d",
			ErrBudgetVeto, e.quota.Mode, e.quota.MaxMonthlyUSD, e.quota.MaxTokens)
	}
	return nil
}

// Totals returns the cumulative spend (USD) and token count recorded in SQLite.
func (e *Enforcer) Totals() (float64, int64, error) {
	if e.store == nil {
		return 0, 0, fmt.Errorf("SQLite store is required")
	}
	return e.store.GetBudgetTotals()
}

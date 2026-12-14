package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"kora/internal/models"
)

const timeLayout = "2006-01-02T15:04:05.000000000Z"

var (
	// ErrVersionConflict is returned when an OCC update fails due to a stale version.
	ErrVersionConflict = errors.New("version conflict")
	// ErrLeaseHeld is returned when a lease is currently held by another agent.
	ErrLeaseHeld = errors.New("lease held by another agent")
	// ErrLeaseNotFound is returned when a lease does not exist or has expired.
	ErrLeaseNotFound = errors.New("lease not found")
)

// Store wraps a pure-Go SQLite connection for OCC state, events, and TTL leases.
type Store struct {
	db   *sql.DB
	root string
}

// Open opens (or creates) <workspaceRoot>/.kora/kora.db with WAL mode,
// busy_timeout=5000, and foreign_keys=ON, and ensures the schema exists.
func Open(workspaceRoot string) (*Store, error) {
	stateDir := models.ResolveWriteStateDir(workspaceRoot)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	dbPath := filepath.Join(stateDir, "kora.db")
	st, err := OpenPath(dbPath)
	if err != nil {
		return nil, err
	}
	st.root = workspaceRoot
	return st, nil
}

// OpenPath opens a SQLite store at an explicit file path.
func OpenPath(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	// Serialize in-process writes through a single pooled connection while WAL +
	// busy_timeout handle multi-process concurrency.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %s: %w", p, err)
		}
	}

	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) initSchema() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS project_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	version INTEGER NOT NULL,
	payload_json TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	id TEXT,
	ts TEXT NOT NULL,
	agent TEXT NOT NULL,
	role TEXT,
	region TEXT,
	status TEXT,
	kind TEXT,
	payload_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS leases (
	resource_key TEXT PRIMARY KEY,
	owner_agent TEXT NOT NULL,
	topology TEXT NOT NULL,
	version INTEGER NOT NULL,
	expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS budget_usage (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts TEXT NOT NULL,
	agent_id TEXT NOT NULL,
	cost_usd REAL NOT NULL,
	tokens INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS traces (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id TEXT NOT NULL,
	span_id TEXT NOT NULL,
	parent_span_id TEXT,
	agui_type TEXT NOT NULL,
	stage TEXT,
	agent TEXT,
	protocol TEXT,
	duration_ms INTEGER,
	payload_json TEXT NOT NULL,
	ts TEXT NOT NULL
);
`
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}
	return nil
}

// GetProjectState returns the current ProjectState and its OCC version.
// If no row exists yet and a workspace root has PROJECT_STATE.json, it seeds version 1.
// If neither exists, it returns (ProjectState{}, 0, nil).
func (s *Store) GetProjectState() (models.ProjectState, int64, error) {
	var ver int64
	var payload string
	err := s.db.QueryRow(`SELECT version, payload_json FROM project_state WHERE id = 1`).Scan(&ver, &payload)
	if err == nil {
		var st models.ProjectState
		if uerr := json.Unmarshal([]byte(payload), &st); uerr != nil {
			return models.ProjectState{}, 0, fmt.Errorf("unmarshal project_state: %w", uerr)
		}
		return st, ver, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return models.ProjectState{}, 0, fmt.Errorf("query project_state: %w", err)
	}

	// Seed from legacy/initial PROJECT_STATE.json if present on disk.
	if s.root != "" {
		jsonPath := filepath.Join(models.ResolveReadStateDir(s.root), "PROJECT_STATE.json")
		if raw, rerr := os.ReadFile(jsonPath); rerr == nil {
			var st models.ProjectState
			if uerr := json.Unmarshal(raw, &st); uerr == nil {
				updatedAt := st.UpdatedAt
				if updatedAt.IsZero() {
					updatedAt = time.Now().UTC()
				}
				_, _ = s.db.Exec(
					`INSERT OR IGNORE INTO project_state (id, version, payload_json, updated_at) VALUES (1, 1, ?, ?)`,
					string(raw), updatedAt.UTC().Format(timeLayout),
				)
				if err2 := s.db.QueryRow(`SELECT version, payload_json FROM project_state WHERE id = 1`).Scan(&ver, &payload); err2 == nil {
					var seeded models.ProjectState
					if uerr2 := json.Unmarshal([]byte(payload), &seeded); uerr2 == nil {
						return seeded, ver, nil
					}
				}
			}
		}
	}

	return models.ProjectState{}, 0, nil
}

// UpdateProjectStateOCC atomically updates project_state when the stored version matches expectedVersion.
// Pass expectedVersion == 0 to insert the initial state (version 1).
// Returns ErrVersionConflict if rowsAffected == 0.
func (s *Store) UpdateProjectStateOCC(expectedVersion int64, next models.ProjectState) (int64, error) {
	if expectedVersion < 0 {
		return 0, ErrVersionConflict
	}
	if next.UpdatedAt.IsZero() {
		next.UpdatedAt = time.Now().UTC()
	}
	b, err := json.Marshal(next)
	if err != nil {
		return 0, fmt.Errorf("marshal project_state: %w", err)
	}
	updatedStr := next.UpdatedAt.UTC().Format(timeLayout)

	if expectedVersion == 0 {
		res, err := s.db.Exec(
			`INSERT INTO project_state (id, version, payload_json, updated_at) VALUES (1, 1, ?, ?) ON CONFLICT(id) DO NOTHING`,
			string(b), updatedStr,
		)
		if err != nil {
			return 0, fmt.Errorf("insert project_state: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected == 0 {
			return 0, ErrVersionConflict
		}
		return 1, nil
	}

	res, err := s.db.Exec(
		`UPDATE project_state SET version = version + 1, payload_json = ?, updated_at = ? WHERE id = 1 AND version = ?`,
		string(b), updatedStr, expectedVersion,
	)
	if err != nil {
		return 0, fmt.Errorf("update project_state: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, ErrVersionConflict
	}
	return expectedVersion + 1, nil
}

// AppendEvent inserts an event into the ordered events table and returns its assigned seq.
func (s *Store) AppendEvent(ev models.Event) (int64, error) {
	if ev.TS.IsZero() {
		ev.TS = time.Now().UTC()
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("evt-%d", time.Now().UnixNano())
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return 0, fmt.Errorf("marshal event: %w", err)
	}
	res, err := s.db.Exec(
		`INSERT INTO events (id, ts, agent, role, region, status, kind, payload_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.ID,
		ev.TS.UTC().Format(timeLayout),
		ev.Agent,
		ev.Role,
		ev.Region,
		ev.Status,
		ev.Kind,
		string(b),
	)
	if err != nil {
		return 0, fmt.Errorf("insert event: %w", err)
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return seq, nil
}

// ListEventsSince returns events with seq > sinceSeq ordered by seq ASC.
// If limit > 0, at most limit events are returned.
func (s *Store) ListEventsSince(seq int64, limit int) ([]models.Event, error) {
	query := `SELECT payload_json FROM events WHERE seq > ? ORDER BY seq ASC`
	args := []any{seq}
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()

	events := []models.Event{}
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var ev models.Event
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return nil, fmt.Errorf("unmarshal event: %w", err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

// AcquireLease acquires or re-acquires (if expired or already owned by agent) a TTL lease on resourceKey.
func (s *Store) AcquireLease(resourceKey, agent, topology string, ttl time.Duration) error {
	resourceKey = strings.TrimSpace(resourceKey)
	agent = strings.TrimSpace(agent)
	if resourceKey == "" || agent == "" {
		return fmt.Errorf("resourceKey and agent are required")
	}
	if ttl <= 0 {
		return fmt.Errorf("ttl must be > 0")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	expStr := now.Add(ttl).Format(timeLayout)

	var curOwner, curExpStr string
	err = tx.QueryRow(`SELECT owner_agent, expires_at FROM leases WHERE resource_key = ?`, resourceKey).Scan(&curOwner, &curExpStr)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.Exec(
			`INSERT INTO leases (resource_key, owner_agent, topology, version, expires_at) VALUES (?, ?, ?, 1, ?)`,
			resourceKey, agent, topology, expStr,
		); err != nil {
			return fmt.Errorf("insert lease: %w", err)
		}
		return tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("query lease: %w", err)
	}

	curExp, perr := parseTimestamp(curExpStr)
	if perr == nil && curExp.After(now) && curOwner != agent {
		return ErrLeaseHeld
	}

	if _, err := tx.Exec(
		`UPDATE leases SET owner_agent = ?, topology = ?, version = version + 1, expires_at = ? WHERE resource_key = ?`,
		agent, topology, expStr, resourceKey,
	); err != nil {
		return fmt.Errorf("update lease: %w", err)
	}
	return tx.Commit()
}

// RenewLease extends the TTL of an active lease owned by agent.
func (s *Store) RenewLease(resourceKey, agent string, ttl time.Duration) error {
	resourceKey = strings.TrimSpace(resourceKey)
	agent = strings.TrimSpace(agent)
	if resourceKey == "" || agent == "" {
		return fmt.Errorf("resourceKey and agent are required")
	}
	if ttl <= 0 {
		return fmt.Errorf("ttl must be > 0")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	var curOwner, curExpStr string
	err = tx.QueryRow(`SELECT owner_agent, expires_at FROM leases WHERE resource_key = ?`, resourceKey).Scan(&curOwner, &curExpStr)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLeaseNotFound
	}
	if err != nil {
		return fmt.Errorf("query lease: %w", err)
	}
	if curOwner != agent {
		return ErrLeaseHeld
	}
	curExp, perr := parseTimestamp(curExpStr)
	if perr != nil || !curExp.After(now) {
		return ErrLeaseNotFound
	}

	expStr := now.Add(ttl).Format(timeLayout)
	if _, err := tx.Exec(
		`UPDATE leases SET version = version + 1, expires_at = ? WHERE resource_key = ? AND owner_agent = ?`,
		expStr, resourceKey, agent,
	); err != nil {
		return fmt.Errorf("renew lease: %w", err)
	}
	return tx.Commit()
}

// ReleaseLease removes a lease held by agent.
func (s *Store) ReleaseLease(resourceKey, agent string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var curOwner string
	err = tx.QueryRow(`SELECT owner_agent FROM leases WHERE resource_key = ?`, resourceKey).Scan(&curOwner)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLeaseNotFound
	}
	if err != nil {
		return fmt.Errorf("query lease: %w", err)
	}
	if curOwner != agent {
		return ErrLeaseHeld
	}
	if _, err := tx.Exec(`DELETE FROM leases WHERE resource_key = ? AND owner_agent = ?`, resourceKey, agent); err != nil {
		return fmt.Errorf("delete lease: %w", err)
	}
	return tx.Commit()
}

// ReapExpiredLeases deletes all leases whose expires_at <= now and returns the number removed.
func (s *Store) ReapExpiredLeases(now time.Time) (int64, error) {
	nowUTC := now.UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT resource_key, expires_at FROM leases`)
	if err != nil {
		return 0, fmt.Errorf("list leases: %w", err)
	}
	var expired []string
	for rows.Next() {
		var key, expStr string
		if err := rows.Scan(&key, &expStr); err != nil {
			_ = rows.Close()
			return 0, err
		}
		exp, perr := parseTimestamp(expStr)
		if perr != nil || !exp.After(nowUTC) {
			expired = append(expired, key)
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var reaped int64
	for _, key := range expired {
		res, err := tx.Exec(`DELETE FROM leases WHERE resource_key = ?`, key)
		if err != nil {
			return reaped, fmt.Errorf("reap lease %s: %w", key, err)
		}
		n, _ := res.RowsAffected()
		reaped += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return reaped, nil
}

func parseTimestamp(s string) (time.Time, error) {
	if t, err := time.Parse(timeLayout, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

// GetBudgetTotals returns the cumulative recorded spend (USD) and token count.
func (s *Store) GetBudgetTotals() (float64, int64, error) {
	var totalCost float64
	var totalTokens int64
	err := s.db.QueryRow(`SELECT COALESCE(SUM(cost_usd), 0), COALESCE(SUM(tokens), 0) FROM budget_usage`).Scan(&totalCost, &totalTokens)
	if err != nil {
		return 0, 0, fmt.Errorf("query budget_usage: %w", err)
	}
	return totalCost, totalTokens, nil
}

// RecordBudgetUsageWithinCap atomically checks caps and inserts a budget_usage row if within limits.
// Returns (newCost, newTokens, exceeded, error).
func (s *Store) RecordBudgetUsageWithinCap(agentID string, costUSD float64, tokens int64, maxCostUSD float64, maxTokens int64) (float64, int64, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var curCost float64
	var curTokens int64
	if err := tx.QueryRow(`SELECT COALESCE(SUM(cost_usd), 0), COALESCE(SUM(tokens), 0) FROM budget_usage`).Scan(&curCost, &curTokens); err != nil {
		return 0, 0, false, fmt.Errorf("query budget_usage: %w", err)
	}

	nextCost := curCost + costUSD
	nextTokens := curTokens + tokens
	if nextCost > maxCostUSD+1e-9 || (maxTokens > 0 && nextTokens > maxTokens) {
		return curCost, curTokens, true, nil
	}

	if _, err := tx.Exec(
		`INSERT INTO budget_usage (ts, agent_id, cost_usd, tokens) VALUES (?, ?, ?, ?)`,
		time.Now().UTC().Format(timeLayout), agentID, costUSD, tokens,
	); err != nil {
		return 0, 0, false, fmt.Errorf("insert budget_usage: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, false, err
	}
	return nextCost, nextTokens, false, nil
}

// AppendTrace inserts a telemetry trace record into the traces table and returns its seq.
func (s *Store) AppendTrace(runID, spanID, parentSpanID, aguiType, stage, agent, protocol string, durationMS int64, payloadJSON string, ts time.Time) (int64, error) {
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	res, err := s.db.Exec(
		`INSERT INTO traces (run_id, span_id, parent_span_id, agui_type, stage, agent, protocol, duration_ms, payload_json, ts)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		runID, spanID, parentSpanID, aguiType, stage, agent, protocol, durationMS, payloadJSON, ts.UTC().Format(timeLayout),
	)
	if err != nil {
		return 0, fmt.Errorf("insert trace: %w", err)
	}
	return res.LastInsertId()
}

// ListTracesByRun returns ordered payload_json entries for a given run_id.
func (s *Store) ListTracesByRun(runID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT payload_json FROM traces WHERE run_id = ? ORDER BY seq ASC`, runID)
	if err != nil {
		return nil, fmt.Errorf("query traces: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		out = append(out, payload)
	}
	return out, rows.Err()
}

// ListRecentRuns returns the most recent run_ids ordered by latest trace seq descending.
func (s *Store) ListRecentRuns(limit int) ([]string, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT run_id FROM traces GROUP BY run_id ORDER BY MAX(seq) DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent runs: %w", err)
	}
	defer rows.Close()

	var runs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		runs = append(runs, id)
	}
	return runs, rows.Err()
}
